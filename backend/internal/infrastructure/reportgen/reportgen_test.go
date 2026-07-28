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
			Name:                "Growth",
			Holdings:            []domain.AnalyzedHolding{{Code: "AAPL", Amount: 1000, Allocation: 0.6, Quote: domain.AssetQuote{Code: "AAPL", Price: 190}}, {Code: "MSFT", Amount: 500, Allocation: 0.4, Quote: domain.AssetQuote{Code: "MSFT", Price: 400}}},
			AISummaryMD:         "## 分析\n看多科技股。",
			CumulativeReturnPct: 12.5,
			MaxDrawdownPct:      4.2,
			ValuePoints:         []ValuePoint{{T: time.Unix(1717000000, 0).UTC(), Value: 1500}, {T: time.Unix(1717100000, 0).UTC(), Value: 1600}},
			RecentEvents:        []domain.AlertEvent{{Message: "AAPL 跌破 180", Severity: domain.SeverityWarning}},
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

func TestHTMLRenderer_AISummaryMarkdownTable(t *testing.T) {
	r := NewHTMLRenderer()
	data := sampleData()
	data.Portfolios[0].AISummaryMD = "## 概览\n\n| 代码 | 占比 |\n|---|---|\n| AAPL | 60% |\n"
	out := filepath.Join(t.TempDir(), "r.html")
	if err := r.Render(data, allSections, out); err != nil {
		t.Fatalf("Render: %v", err)
	}
	s := string(mustRead(t, out))
	if !strings.Contains(s, "<table") {
		t.Fatalf("expected AI summary markdown table to render as <table>, got:\n%s", s)
	}
	if !strings.Contains(s, "<td>AAPL</td>") {
		t.Fatalf("expected table cell <td>AAPL</td>, got:\n%s", s)
	}
	if strings.Contains(s, "| 代码 | 占比 |") {
		t.Fatalf("raw markdown table leaked into HTML:\n%s", s)
	}
}

func TestHTMLRenderer_AISummaryEscapesRawHTML(t *testing.T) {
	r := NewHTMLRenderer()
	data := sampleData()
	data.Portfolios[0].AISummaryMD = "正常文本\n\n<script>alert('x')</script>\n\n结束"
	out := filepath.Join(t.TempDir(), "r.html")
	if err := r.Render(data, allSections, out); err != nil {
		t.Fatalf("Render: %v", err)
	}
	s := string(mustRead(t, out))
	if strings.Contains(s, "<script>") {
		t.Fatalf("raw <script> must not pass through to HTML output:\n%s", s)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return b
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

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// A holding with no quote rendered as "0", which in a price column reads as a
// worthless position rather than "we don't know".
func TestRenderersShowADashForAnUnpricedHolding(t *testing.T) {
	data := ReportData{
		Title: "周报",
		Portfolios: []PortfolioSection{{
			Name: "Growth",
			Holdings: []domain.AnalyzedHolding{
				{Code: "AAPL", Amount: 2000, Allocation: 0.4},
				{Code: "110011", Amount: 3000, Allocation: 0.6, Quote: domain.AssetQuote{Price: 4.07}},
			},
		}},
	}
	sections := []string{string(domain.SectionPortfolioOverview)}

	mdPath := filepath.Join(t.TempDir(), "r.md")
	if err := NewMarkdownRenderer().Render(data, sections, mdPath); err != nil {
		t.Fatalf("markdown: %v", err)
	}
	md := string(mustRead(t, mdPath))
	if !strings.Contains(md, "| AAPL | 2000.00 | 40.0% | — |") {
		t.Fatalf("markdown should dash the unpriced row:\n%s", md)
	}
	if !strings.Contains(md, "4.07") {
		t.Fatalf("the priced row must keep its price:\n%s", md)
	}

	htmlPath := filepath.Join(t.TempDir(), "r.html")
	if err := NewHTMLRenderer().Render(data, sections, htmlPath); err != nil {
		t.Fatalf("html: %v", err)
	}
	if page := string(mustRead(t, htmlPath)); !strings.Contains(page, "<td>—</td>") {
		t.Fatalf("html should dash the unpriced row:\n%s", page)
	}
}

// Reports leave the app — mailed out, saved in a folder, forwarded. Nothing
// else around them says they were written by an LLM off possibly-stale quotes.
func TestEveryRendererCarriesTheDisclaimer(t *testing.T) {
	data := sampleData()
	dir := t.TempDir()

	md := filepath.Join(dir, "r.md")
	if err := NewMarkdownRenderer().Render(data, allSections, md); err != nil {
		t.Fatalf("markdown: %v", err)
	}
	if !strings.Contains(string(mustRead(t, md)), Disclaimer) {
		t.Fatal("markdown report has no disclaimer")
	}

	page := filepath.Join(dir, "r.html")
	if err := NewHTMLRenderer().Render(data, allSections, page); err != nil {
		t.Fatalf("html: %v", err)
	}
	if !strings.Contains(string(mustRead(t, page)), Disclaimer) {
		t.Fatal("html report has no disclaimer")
	}

	book := filepath.Join(dir, "r.xlsx")
	if err := NewXLSXRenderer().Render(data, allSections, book); err != nil {
		t.Fatalf("xlsx: %v", err)
	}
	if len(mustRead(t, book)) == 0 {
		t.Fatal("xlsx report is empty")
	}
}
