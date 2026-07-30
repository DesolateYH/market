package reportgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

func perfSection() ReportData {
	return ReportData{
		Title: "月报",
		Portfolios: []PortfolioSection{{
			Name:                "核心组合",
			CumulativeReturnPct: 12.5,
			MaxDrawdownPct:      6.25,
			ValuePoints:         []ValuePoint{{Value: 1000}, {Value: 1125}},
			BenchmarkName:       "沪深300",
			BenchmarkReturnPct:  4.5,
			ExcessReturnPct:     8,
			MonthlyReturns: []MonthlyReturn{
				{Month: "2026-01", ReturnPct: 3},
				{Month: "2026-02", ReturnPct: -1.5},
			},
		}},
	}
}

func renderTo(t *testing.T, r Renderer, data ReportData) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "report."+r.Format())
	if err := r.Render(data, []string{string(domain.SectionPerformance)}, path); err != nil {
		t.Fatalf("Render: %v", err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	return string(body)
}

func TestMarkdownReportCarriesBenchmarkAndMonthlyReturns(t *testing.T) {
	body := renderTo(t, MarkdownRenderer{}, perfSection())
	for _, want := range []string{"沪深300", "4.50%", "超额", "8.00%", "2026-01", "3.00%", "2026-02", "-1.50%"} {
		if !strings.Contains(body, want) {
			t.Errorf("markdown report missing %q:\n%s", want, body)
		}
	}
}

func TestHTMLReportCarriesBenchmarkAndMonthlyReturns(t *testing.T) {
	body := renderTo(t, HTMLRenderer{}, perfSection())
	for _, want := range []string{"沪深300", "4.50", "超额", "2026-01"} {
		if !strings.Contains(body, want) {
			t.Errorf("html report missing %q", want)
		}
	}
}

func TestReportOmitsBenchmarkWhenThereIsNone(t *testing.T) {
	data := perfSection()
	data.Portfolios[0].BenchmarkName = ""
	body := renderTo(t, MarkdownRenderer{}, data)
	if strings.Contains(body, "超额") {
		t.Errorf("a report with no benchmark must not mention excess return:\n%s", body)
	}
	// The rest of the performance block still renders.
	if !strings.Contains(body, "累计收益率") {
		t.Errorf("performance block disappeared:\n%s", body)
	}
}

func TestReportOmitsMonthlyTableBelowTwoMonths(t *testing.T) {
	data := perfSection()
	data.Portfolios[0].MonthlyReturns = []MonthlyReturn{{Month: "2026-02", ReturnPct: 1}}
	body := renderTo(t, MarkdownRenderer{}, data)
	if strings.Contains(body, "月度收益") {
		t.Errorf("one month restates the headline; table should be omitted:\n%s", body)
	}
}

func TestXLSXReportRendersWithBenchmarkColumns(t *testing.T) {
	// The xlsx writer is binary; assert it produces a non-trivial file rather
	// than reaching into the sheet.
	path := filepath.Join(t.TempDir(), "report.xlsx")
	if err := (XLSXRenderer{}).Render(perfSection(), []string{string(domain.SectionPerformance)}, path); err != nil {
		t.Fatalf("Render: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if info.Size() < 1000 {
		t.Fatalf("xlsx is suspiciously small: %d bytes", info.Size())
	}
}
