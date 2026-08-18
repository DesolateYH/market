package reportgen

import (
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func costedReportData(costs map[string]HoldingCost) ReportData {
	return ReportData{
		GeneratedAt: time.Unix(1700000000, 0).UTC(),
		Title:       "月报",
		Portfolios: []PortfolioSection{{
			Name: "主组合",
			Holdings: []domain.AnalyzedHolding{
				{Code: "110022", Amount: 12000, Allocation: 0.6},
				{Code: "159915", Amount: 8000, Allocation: 0.4},
			},
			Costs: costs,
		}},
	}
}

// The holdings table showed amount, weight and price — nothing about whether the
// position is up or down. The reader of an archived spreadsheet could not tell a
// winner from a loser, and the numbers were already in the book.
func TestReportHoldingsCarryCostAndGain(t *testing.T) {
	data := costedReportData(map[string]HoldingCost{
		"110022": {CostAmount: 10000, HoldingGain: 2000},
		"159915": {CostAmount: 9000, HoldingGain: -1000},
	})
	sections := []string{string(domain.SectionPortfolioOverview)}

	for _, tc := range []struct {
		name     string
		renderer Renderer
		ext      string
	}{
		{"markdown", MarkdownRenderer{}, "md"},
		{"html", HTMLRenderer{}, "html"},
	} {
		body := renderSections(t, tc.renderer, data, sections, tc.ext)
		for _, want := range []string{"成本", "持有收益", "10000", "2000", "-1000"} {
			if !strings.Contains(body, want) {
				t.Fatalf("%s report is missing %q:\n%s", tc.name, want, body)
			}
		}
	}
}

// Cost is optional per holding, so a partly-costed book is normal. The row with
// no cost gets an em dash: a 0 there would make the position look like pure
// profit, which is the same trap the app guards everywhere else.
func TestReportLeavesAnUncostedHoldingBlank(t *testing.T) {
	data := costedReportData(map[string]HoldingCost{"110022": {CostAmount: 10000, HoldingGain: 2000}})

	body := renderSections(t, MarkdownRenderer{}, data, []string{string(domain.SectionPortfolioOverview)}, "md")
	if !strings.Contains(body, "—") {
		t.Fatalf("the uncosted holding should read as unknown, not 0:\n%s", body)
	}
}

// A book where nobody recorded a cost gets no extra columns at all, rather than
// two columns of dashes.
func TestReportOmitsTheCostColumnsForABookWithNoCosts(t *testing.T) {
	body := renderSections(t, MarkdownRenderer{}, costedReportData(nil), []string{string(domain.SectionPortfolioOverview)}, "md")
	if strings.Contains(body, "持有收益") {
		t.Fatalf("expected no cost columns:\n%s", body)
	}
}

func TestXLSXHoldingsCarryCostAndGain(t *testing.T) {
	data := costedReportData(map[string]HoldingCost{"110022": {CostAmount: 10000, HoldingGain: 2000}})
	f := renderWorkbook(t, data, []string{string(domain.SectionPortfolioOverview)})

	body := sheetText(t, f, "Holdings")
	for _, want := range []string{"成本", "持有收益", "10000", "2000"} {
		if !strings.Contains(body, want) {
			t.Fatalf("Holdings sheet is missing %q:\n%s", want, body)
		}
	}
	// The uncosted row leaves the cells empty: a spreadsheet will average a 0 in.
	if strings.Contains(body, "159915|8000|40|") && strings.Contains(body, "159915|8000|40|0|") {
		t.Fatalf("an uncosted holding was written as 0:\n%s", body)
	}
}
