package reportgen

import (
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func sharesDelta(v float64) *float64 { return &v }

func changesReportData(changes *domain.PositionChanges) ReportData {
	return ReportData{
		GeneratedAt: time.Unix(1700000000, 0).UTC(),
		Title:       "月报",
		Portfolios:  []PortfolioSection{{Name: "主组合", PositionChanges: changes}},
	}
}

func sampleChanges() *domain.PositionChanges {
	return &domain.PositionChanges{
		FromDate: "2026-07-01", ToDate: "2026-08-01", Unchanged: 7, Unattributed: 1,
		Changes: []domain.PositionChange{
			{Code: "110022", Name: "易方达消费", Kind: domain.PositionReduced,
				BeforeAmount: 10000, AfterAmount: 6000, SharesDelta: sharesDelta(-2000), Attributed: true},
			{Code: "159915", Kind: domain.PositionAdded, AfterAmount: 3000, Attributed: true},
			{Code: "005827", Kind: domain.PositionIncreased, BeforeAmount: 4000, AfterAmount: 6000},
		},
	}
}

// A monthly report that cannot say what changed during the month is a snapshot,
// not a report — and for a book with no trade ledger this is the only record that
// anything moved at all.
func TestReportCarriesThePositionChanges(t *testing.T) {
	data := changesReportData(sampleChanges())
	section := []string{string(domain.SectionPositionChanges)}

	for _, tc := range []struct {
		name     string
		renderer Renderer
		ext      string
	}{
		{"markdown", MarkdownRenderer{}, "md"},
		{"html", HTMLRenderer{}, "html"},
	} {
		body := renderSections(t, tc.renderer, data, section, tc.ext)
		for _, want := range []string{"110022", "易方达消费", "减仓", "159915", "新增"} {
			if !strings.Contains(body, want) {
				t.Fatalf("%s report is missing %q:\n%s", tc.name, want, body)
			}
		}
		// The window compared, and the denominator: three changes out of ten
		// positions is a nudge, three out of four is a rebuild.
		if !strings.Contains(body, "2026-07-01") || !strings.Contains(body, "7 个持仓") {
			t.Fatalf("%s report does not state the window and the unchanged count:\n%s", tc.name, body)
		}
	}
}

// The distinction the whole feature turns on: an amount move with no share count
// behind it is not a trade, and an archived report is read months later with
// nothing beside it to correct the claim.
func TestReportDoesNotCallAnUnattributedMoveATrade(t *testing.T) {
	body := renderSections(t, MarkdownRenderer{}, changesReportData(sampleChanges()),
		[]string{string(domain.SectionPositionChanges)}, "md")

	// 005827 is the unattributed row.
	line := ""
	for _, l := range strings.Split(body, "\n") {
		if strings.Contains(l, "005827") {
			line = l
		}
	}
	if line == "" {
		t.Fatalf("the unattributed row is missing entirely:\n%s", body)
	}
	if strings.Contains(line, "加仓") {
		t.Fatalf("an unpriced amount move was called a trade: %q", line)
	}
	if !strings.Contains(body, "取不到价格") {
		t.Fatalf("the report does not explain what unattributed means:\n%s", body)
	}
}

// Fewer than two observations is not "nothing moved", and a report is exactly
// where that difference disappears if the section just renders empty.
func TestReportSaysWhenThereWasNothingToCompare(t *testing.T) {
	body := renderSections(t, MarkdownRenderer{},
		changesReportData(&domain.PositionChanges{}),
		[]string{string(domain.SectionPositionChanges)}, "md")

	if !strings.Contains(body, "没有足够的市值记录") {
		t.Fatalf("an uncomparable window must say so:\n%s", body)
	}
}

func TestReportOmitsTheChangesSectionWithoutData(t *testing.T) {
	body := renderSections(t, MarkdownRenderer{}, changesReportData(nil),
		[]string{string(domain.SectionPositionChanges)}, "md")
	if strings.Contains(body, "持仓变动") {
		t.Fatalf("expected no section:\n%s", body)
	}
}

func TestXLSXCarriesThePositionChanges(t *testing.T) {
	f := renderWorkbook(t, changesReportData(sampleChanges()), []string{string(domain.SectionPositionChanges)})
	if !hasSheet(f, "PositionChanges") {
		t.Fatalf("no PositionChanges sheet; got %v", f.GetSheetList())
	}
	body := sheetText(t, f, "PositionChanges")
	for _, want := range []string{"主组合", "110022", "减仓", "-2000"} {
		if !strings.Contains(body, want) {
			t.Fatalf("PositionChanges sheet is missing %q:\n%s", want, body)
		}
	}
	// The unattributed row must not be labelled a trade here either.
	if strings.Contains(body, "005827|加仓") {
		t.Fatalf("an unattributed row was labelled a trade:\n%s", body)
	}
}
