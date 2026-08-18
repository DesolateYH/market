package reportgen

import (
	"strings"
	"testing"
)

func codeLinesData() ReportData {
	banked, cost := 1500.0, 4000.0
	return ledgerReportData(&LedgerSummary{
		RealizedPnL: 1500, NetInvested: 20000, TradeCount: 8,
		ByCode: []CodeLine{
			{Code: "110022", Name: "易方达消费", BuyAmount: 12000, SellAmount: 9500, RealizedPnL: &banked, RemainingCost: &cost, TradeCount: 5},
			// Sold without a share count: unknown, never 0.
			{Code: "005827", BuyAmount: 8000, SellAmount: 3000, Unknown: "有卖出记录但缺少份额，无法摊销成本", TradeCount: 3},
		},
	})
}

// The report gave one banked figure for the whole book and a year table. Neither
// answers the question a reader actually has — which holding made the money — and
// the per-code breakdown was already computed to produce that total.
func TestReportBreaksTheLedgerDownByCode(t *testing.T) {
	for _, tc := range []struct {
		name     string
		renderer Renderer
		ext      string
	}{
		{"markdown", MarkdownRenderer{}, "md"},
		{"html", HTMLRenderer{}, "html"},
	} {
		body := renderToString(t, tc.renderer, codeLinesData(), tc.ext)
		for _, want := range []string{"110022", "易方达消费", "1500.00", "12000.00"} {
			if !strings.Contains(body, want) {
				t.Fatalf("%s report is missing %q:\n%s", tc.name, want, body)
			}
		}
		// The unamortizable code shows its reason rather than a 0 that would read
		// as break-even on a position that was actually sold.
		if !strings.Contains(body, "005827") || !strings.Contains(body, "无法摊销成本") {
			t.Fatalf("%s report hides why a code has no figure:\n%s", tc.name, body)
		}
	}
}

func TestXLSXBreaksTheLedgerDownByCode(t *testing.T) {
	f := renderWorkbook(t, codeLinesData(), []string{"performance"})
	if !hasSheet(f, "LedgerByCode") {
		t.Fatalf("no LedgerByCode sheet; got %v", f.GetSheetList())
	}
	body := sheetText(t, f, "LedgerByCode")
	for _, want := range []string{"110022", "易方达消费", "1500", "005827", "无法摊销成本"} {
		if !strings.Contains(body, want) {
			t.Fatalf("LedgerByCode sheet is missing %q:\n%s", want, body)
		}
	}
	// The unamortizable row leaves the figure empty; a spreadsheet averages a 0 in.
	if strings.Contains(body, "005827|8000|3000|0|") {
		t.Fatalf("an unknown realized figure was written as 0:\n%s", body)
	}
}

// A ledger the service did not break down (an older persisted shape, or a book
// with nothing to say) gets no table rather than an empty one.
func TestReportOmitsTheCodeTableWhenThereAreNoLines(t *testing.T) {
	data := ledgerReportData(&LedgerSummary{RealizedPnL: 100, NetInvested: 500, TradeCount: 2})
	body := renderToString(t, MarkdownRenderer{}, data, "md")
	if strings.Contains(body, "按标的") {
		t.Fatalf("expected no per-code table:\n%s", body)
	}
}
