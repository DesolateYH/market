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

// 「读不到」和「没有」会导出相反的结论。Omitting the ledger lines for a failed read
// tells the reader their book banked nothing and paid no fees, and an archived
// file has nothing beside it to correct that.
func TestReportSaysWhenTheLedgerCouldNotBeRead(t *testing.T) {
	data := ledgerReportData(nil)
	data.Portfolios[0].LedgerError = "交易流水这次没读出来，已实现盈亏与累计费用暂不显示"

	for _, renderer := range []Renderer{MarkdownRenderer{}, HTMLRenderer{}} {
		body := renderToString(t, renderer, data, "out")
		if !strings.Contains(body, "没读出来") {
			t.Fatalf("%s: the failed read was not stated:\n%s", renderer.Format(), body)
		}
		// Still no figures: the note explains the gap, it does not fill it.
		if strings.Contains(body, "已实现盈亏: ") || strings.Contains(body, "已实现盈亏:</") {
			t.Fatalf("%s: a figure was rendered for a ledger that was never read:\n%s", renderer.Format(), body)
		}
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

// A yearly line is what turns "已实现 1234.50" into something a reader can place
// in time. The report is archived and mailed, so this is the only place the
// breakdown is available at all once the reader is away from the app.
func TestReportBreaksTheBankedTotalDownByYear(t *testing.T) {
	data := ledgerReportData(&LedgerSummary{
		RealizedPnL: 1234.5, NetInvested: 20000, TradeCount: 12,
		ByYear: []YearlyLine{
			{Year: "2026", RealizedPnL: 1500, RealizingCount: 3},
			{Year: "2025", RealizedPnL: -265.5, RealizingCount: 2, SkippedCodes: []string{"005827"}},
		},
	})

	for _, tc := range []struct {
		name     string
		renderer Renderer
		ext      string
	}{
		{"markdown", MarkdownRenderer{}, "md"},
		{"html", HTMLRenderer{}, "html"},
	} {
		body := renderToString(t, tc.renderer, data, tc.ext)
		for _, want := range []string{"2026", "1500", "2025", "-265.5"} {
			if !strings.Contains(body, want) {
				t.Fatalf("%s report is missing %q:\n%s", tc.name, want, body)
			}
		}
		// The year that left a code out has to say so, exactly as the total does.
		if !strings.Contains(body, "005827") {
			t.Fatalf("%s report does not name the code 2025 could not amortize:\n%s", tc.name, body)
		}
	}
}

// No sales, no year table — not a table of one row reading 0.00, which answers
// "did I bank anything" with a number instead of "nothing was sold".
func TestReportOmitsTheYearlyBreakdownWhenNothingWasSold(t *testing.T) {
	data := ledgerReportData(&LedgerSummary{RealizedPnL: 0, NetInvested: 20000, TradeCount: 3})
	body := renderToString(t, MarkdownRenderer{}, data, "md")
	if strings.Contains(body, "按年份") {
		t.Fatalf("expected no yearly section:\n%s", body)
	}
}

// A mailed report is the copy someone keeps. It carried the cumulative return
// and the drawdown but not the yearly rate, so the archived figure could not be
// compared against anything — which is the whole point of keeping it.
func TestReportCarriesTheAnnualizedFigures(t *testing.T) {
	rate, vol := 12.5, 16.2
	data := ReportData{
		GeneratedAt: time.Unix(1700000000, 0).UTC(),
		Title:       "月报",
		Portfolios: []PortfolioSection{{
			Name: "主组合", CumulativeReturnPct: 8.2,
			AnnualizedReturnPct: &rate, AnnualizedVolatilityPct: &vol,
		}},
	}

	for _, tc := range []struct {
		name     string
		renderer Renderer
		ext      string
	}{
		{"markdown", MarkdownRenderer{}, "md"},
		{"html", HTMLRenderer{}, "html"},
	} {
		body := renderToString(t, tc.renderer, data, tc.ext)
		if !strings.Contains(body, "年化收益") || !strings.Contains(body, "12.50") {
			t.Fatalf("%s report is missing the yearly rate:\n%s", tc.name, body)
		}
		if !strings.Contains(body, "年化波动") || !strings.Contains(body, "16.20") {
			t.Fatalf("%s report is missing the volatility:\n%s", tc.name, body)
		}
	}
}

// The server withholds either figure when the window cannot support it, and the
// report has to withhold it too. A 0.00% annualized return in an archived file
// is a claim nobody can go back and check.
func TestReportOmitsTheAnnualizedFiguresWhenTheyWereWithheld(t *testing.T) {
	data := ReportData{
		GeneratedAt: time.Unix(1700000000, 0).UTC(),
		Title:       "月报",
		Portfolios: []PortfolioSection{{
			Name: "主组合", CumulativeReturnPct: 2.0,
			AnnualizedNote: "区间只有 3 天，年化会把几天的波动放大成一整年的收益，暂不给出",
		}},
	}

	for _, renderer := range []Renderer{MarkdownRenderer{}, HTMLRenderer{}} {
		body := renderToString(t, renderer, data, "out")
		if strings.Contains(body, "年化收益:") || strings.Contains(body, "年化收益</") {
			t.Fatalf("a withheld figure was rendered anyway:\n%s", body)
		}
		// The reason travels instead, so the gap is not read as an outage.
		if !strings.Contains(body, "区间只有 3 天") {
			t.Fatalf("the reason did not travel:\n%s", body)
		}
	}
}
