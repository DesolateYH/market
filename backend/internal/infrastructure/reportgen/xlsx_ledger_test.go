package reportgen

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"market-backend/internal/domain"
)

// renderWorkbook renders and reopens the file, so a sheet assertion is about
// what a spreadsheet reader would actually see rather than about file size.
func renderWorkbook(t *testing.T, data ReportData, sections []string) *excelize.File {
	t.Helper()
	out := filepath.Join(t.TempDir(), "report.xlsx")
	if err := (XLSXRenderer{}).Render(data, sections, out); err != nil {
		t.Fatalf("render: %v", err)
	}
	f, err := excelize.OpenFile(out)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func sheetText(t *testing.T, f *excelize.File, sheet string) string {
	t.Helper()
	rows, err := f.GetRows(sheet)
	if err != nil {
		t.Fatalf("rows of %s: %v", sheet, err)
	}
	var out string
	for _, row := range rows {
		for _, cell := range row {
			out += cell + "|"
		}
		out += "\n"
	}
	return out
}

func hasSheet(f *excelize.File, name string) bool {
	for _, s := range f.GetSheetList() {
		if s == name {
			return true
		}
	}
	return false
}

// The Markdown and HTML reports have carried the banked P&L since the ledger
// existed; the spreadsheet — the format someone picks precisely to do their own
// arithmetic on the numbers — never did. Whoever opens the workbook sees returns
// on what is still held and nothing about what was sold.
func TestXLSXCarriesTheLedger(t *testing.T) {
	data := ledgerReportData(&LedgerSummary{
		RealizedPnL: 1234.5, NetInvested: 20000, TradeCount: 12,
		SkippedCodes: []string{"110022"},
		ByYear: []YearlyLine{
			{Year: "2026", RealizedPnL: 1500, RealizingCount: 3},
			{Year: "2025", RealizedPnL: -265.5, RealizingCount: 2, SkippedCodes: []string{"005827"}},
		},
	})

	f := renderWorkbook(t, data, []string{string(domain.SectionPerformance)})
	if !hasSheet(f, "Ledger") {
		t.Fatalf("no Ledger sheet; got %v", f.GetSheetList())
	}
	body := sheetText(t, f, "Ledger")
	for _, want := range []string{"主组合", "1234.5", "20000", "12", "110022"} {
		if !strings.Contains(body, want) {
			t.Fatalf("Ledger sheet is missing %q:\n%s", want, body)
		}
	}

	if !hasSheet(f, "LedgerByYear") {
		t.Fatalf("no LedgerByYear sheet; got %v", f.GetSheetList())
	}
	yearly := sheetText(t, f, "LedgerByYear")
	for _, want := range []string{"2026", "1500", "2025", "-265.5", "005827"} {
		if !strings.Contains(yearly, want) {
			t.Fatalf("LedgerByYear sheet is missing %q:\n%s", want, yearly)
		}
	}
}

// Same rule as the text formats: no ledger is not a realized P&L of 0. An empty
// sheet with a header row invites the reader to conclude nothing was banked.
func TestXLSXOmitsTheLedgerSheetsWithoutTrades(t *testing.T) {
	f := renderWorkbook(t, ledgerReportData(nil), []string{string(domain.SectionPerformance)})
	for _, sheet := range []string{"Ledger", "LedgerByYear"} {
		if hasSheet(f, sheet) {
			t.Fatalf("expected no %s sheet without a ledger; got %v", sheet, f.GetSheetList())
		}
	}
}

// A book with trades but nothing sold gets the totals but no year table, for the
// same reason the Markdown report skips it.
func TestXLSXOmitsTheYearlySheetWhenNothingWasSold(t *testing.T) {
	data := ledgerReportData(&LedgerSummary{RealizedPnL: 0, NetInvested: 20000, TradeCount: 3})
	f := renderWorkbook(t, data, []string{string(domain.SectionPerformance)})
	if !hasSheet(f, "Ledger") {
		t.Fatalf("expected the Ledger sheet; got %v", f.GetSheetList())
	}
	if hasSheet(f, "LedgerByYear") {
		t.Fatalf("expected no LedgerByYear sheet; got %v", f.GetSheetList())
	}
}
