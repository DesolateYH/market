package reportgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func sampleData() ReportData {
	return ReportData{
		GeneratedAt: time.Unix(1717200000, 0).UTC(),
		Title:       "Test Report",
		Portfolios: []PortfolioSection{{
			Name:     "Growth",
			Holdings: []domain.AnalyzedHolding{{Code: "AAPL", Amount: 1000, Allocation: 0.6, Quote: domain.AssetQuote{Code: "AAPL", Price: 190}}, {Code: "MSFT", Amount: 500, Allocation: 0.4, Quote: domain.AssetQuote{Code: "MSFT", Price: 400}}},
			AISummaryMD: "## 分析\n看多科技股。",
			CumulativeReturnPct: 12.5,
			MaxDrawdownPct:      4.2,
			ValuePoints:        []ValuePoint{{T: time.Unix(1717000000, 0).UTC(), Value: 1500}, {T: time.Unix(1717100000, 0).UTC(), Value: 1600}},
			RecentEvents:       []domain.AlertEvent{{Message: "AAPL 跌破 180", Severity: domain.SeverityWarning}},
		}},
	}
}

var allSections = []string{"portfolio_overview", "ai_summary", "performance", "alerts"}

func TestMarkdownRenderer(t *testing.T) {
	r := NewMarkdownRenderer()
	if r.Format() != "markdown" {
		t.Fatalf("format: %q", r.Format())
	}
	out := filepath.Join(t.TempDir(), "r.md")
	if err := r.Render(sampleData(), allSections, out); err != nil {
		t.Fatalf("Render: %v", err)
	}
	b, _ := os.ReadFile(out)
	s := string(b)
	for _, want := range []string{"Growth", "AAPL", "看多科技股", "12.5", "AAPL 跌破 180"} {
		if !strings.Contains(s, want) {
			t.Fatalf("markdown missing %q in:\n%s", want, s)
		}
	}
}

func TestMarkdownRenderer_SectionToggle(t *testing.T) {
	r := NewMarkdownRenderer()
	out := filepath.Join(t.TempDir(), "r.md")
	// only portfolio_overview -> no AI summary text
	if err := r.Render(sampleData(), []string{"portfolio_overview"}, out); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(out)
	if strings.Contains(string(b), "看多科技股") {
		t.Fatal("ai_summary should be omitted when not selected")
	}
}

func TestHTMLRenderer(t *testing.T) {
	r := NewHTMLRenderer()
	if r.Format() != "html" {
		t.Fatalf("format: %q", r.Format())
	}
	out := filepath.Join(t.TempDir(), "r.html")
	if err := r.Render(sampleData(), allSections, out); err != nil {
		t.Fatalf("Render: %v", err)
	}
	b, _ := os.ReadFile(out)
	s := string(b)
	if !strings.Contains(s, "<html") || !strings.Contains(s, "Growth") || !strings.Contains(s, "AAPL") {
		t.Fatalf("html missing expected content:\n%s", s[:min(400, len(s))])
	}
}

func TestXLSXRenderer(t *testing.T) {
	r := NewXLSXRenderer()
	if r.Format() != "xlsx" {
		t.Fatalf("format: %q", r.Format())
	}
	out := filepath.Join(t.TempDir(), "r.xlsx")
	if err := r.Render(sampleData(), allSections, out); err != nil {
		t.Fatalf("Render: %v", err)
	}
	info, err := os.Stat(out)
	if err != nil || info.Size() == 0 {
		t.Fatalf("expected non-empty xlsx file, err=%v", err)
	}
}

func min(a, b int) int { if a < b { return a }; return b }
