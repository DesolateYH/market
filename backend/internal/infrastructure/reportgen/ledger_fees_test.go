package reportgen

import (
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func feeReportData(fees float64) ReportData {
	return ReportData{
		GeneratedAt: time.Unix(1700000000, 0).UTC(),
		Title:       "月报",
		Portfolios: []PortfolioSection{{
			Name: "主组合",
			Ledger: &LedgerSummary{
				RealizedPnL: 1500, NetInvested: 20000, FeeTotal: fees, TradeCount: 8,
			},
		}},
	}
}

// An archived report is read months later with nothing beside it to work anything out
// from, so a fee total the app shows has to be in the file too.
func TestReportCarriesTheFeeTotal(t *testing.T) {
	section := []string{string(domain.SectionPerformance)}
	for _, tc := range []struct {
		name     string
		renderer Renderer
		ext      string
	}{
		{"markdown", MarkdownRenderer{}, "md"},
		{"html", HTMLRenderer{}, "html"},
	} {
		body := renderSections(t, tc.renderer, feeReportData(123.45), section, tc.ext)
		if !strings.Contains(body, "123.45") {
			t.Fatalf("%s report is missing the fee total:\n%s", tc.name, body)
		}
		// Without this the figure reads as something to subtract from the two above it.
		if !strings.Contains(body, "已包含在上面两个数里") {
			t.Fatalf("%s report does not say the fees are already counted:\n%s", tc.name, body)
		}
	}
}

// A book that paid nothing does not need a line saying so.
func TestReportOmitsAZeroFeeTotal(t *testing.T) {
	body := renderSections(t, MarkdownRenderer{}, feeReportData(0),
		[]string{string(domain.SectionPerformance)}, "md")
	if strings.Contains(body, "累计费用") {
		t.Fatalf("a zero fee total was printed:\n%s", body)
	}
}

func TestXLSXCarriesTheFeeTotal(t *testing.T) {
	f := renderWorkbook(t, feeReportData(123.45), []string{string(domain.SectionPerformance)})
	found := false
	for _, sheet := range f.GetSheetList() {
		if strings.Contains(sheetText(t, f, sheet), "累计费用") {
			found = true
			if !strings.Contains(sheetText(t, f, sheet), "123.45") {
				t.Fatalf("the column is there but the number is not:\n%s", sheetText(t, f, sheet))
			}
		}
	}
	if !found {
		t.Fatalf("no sheet carries the fee column; got %v", f.GetSheetList())
	}
}
