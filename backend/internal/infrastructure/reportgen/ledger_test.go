package reportgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func ledgerReportData(ledger *LedgerSummary) ReportData {
	return ReportData{
		GeneratedAt: time.Unix(1700000000, 0).UTC(),
		Title:       "月报",
		Portfolios:  []PortfolioSection{{Name: "主组合", CumulativeReturnPct: 8.2, Ledger: ledger}},
	}
}

func renderToString(t *testing.T, r Renderer, data ReportData, ext string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "report."+ext)
	if err := r.Render(data, []string{string(domain.SectionPerformance)}, out); err != nil {
		t.Fatalf("render: %v", err)
	}
	body, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return string(body)
}

// A mailed report is read away from the app, where the ledger tab is not one
// click away. Cumulative return alone says nothing about what was actually
// banked, which is the number a report reader is usually after.
func TestReportIncludesRealizedPnLFromTheLedger(t *testing.T) {
	realized, invested := 1234.5, 20000.0
	data := ledgerReportData(&LedgerSummary{RealizedPnL: realized, NetInvested: invested, TradeCount: 12})

	md := renderToString(t, NewMarkdownRenderer(), data, "md")
	if !strings.Contains(md, "已实现盈亏") || !strings.Contains(md, "1234.50") {
		t.Fatalf("markdown missing the realized figure:\n%s", md)
	}
	if !strings.Contains(md, "净投入") || !strings.Contains(md, "20000.00") {
		t.Fatalf("markdown missing net invested:\n%s", md)
	}

	htmlOut := renderToString(t, NewHTMLRenderer(), data, "html")
	if !strings.Contains(htmlOut, "已实现盈亏") || !strings.Contains(htmlOut, "1234.50") {
		t.Fatalf("html missing the realized figure:\n%s", htmlOut)
	}
}

// No ledger is not a realized P&L of 0. A report that prints 0 tells the reader
// their selling made them nothing, which is a claim the data does not support.
func TestReportOmitsTheLedgerLinesWhenThereAreNoTrades(t *testing.T) {
	data := ledgerReportData(nil)

	md := renderToString(t, NewMarkdownRenderer(), data, "md")
	if strings.Contains(md, "已实现盈亏") {
		t.Fatalf("expected no realized line without a ledger:\n%s", md)
	}
	htmlOut := renderToString(t, NewHTMLRenderer(), data, "html")
	if strings.Contains(htmlOut, "已实现盈亏") {
		t.Fatalf("expected no realized line without a ledger:\n%s", htmlOut)
	}
}

// The same denominator rule as everywhere else: a total that quietly drops the
// codes it could not amortize reads as complete.
func TestReportNamesTheCodesLeftOutOfRealizedPnL(t *testing.T) {
	data := ledgerReportData(&LedgerSummary{RealizedPnL: 100, NetInvested: 5000, TradeCount: 4, SkippedCodes: []string{"110022"}})

	md := renderToString(t, NewMarkdownRenderer(), data, "md")
	if !strings.Contains(md, "110022") {
		t.Fatalf("expected the skipped code named:\n%s", md)
	}
	htmlOut := renderToString(t, NewHTMLRenderer(), data, "html")
	if !strings.Contains(htmlOut, "110022") {
		t.Fatalf("expected the skipped code named:\n%s", htmlOut)
	}
}
