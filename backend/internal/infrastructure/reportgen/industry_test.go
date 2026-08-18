package reportgen

import (
	"os"
	"path"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

// renderSections renders with an explicit section list and returns the file body,
// which renderToString cannot do — it always asks for the performance section.
func renderSections(t *testing.T, r Renderer, data ReportData, sections []string, ext string) string {
	t.Helper()
	out := path.Join(t.TempDir(), "report."+ext)
	if err := r.Render(data, sections, out); err != nil {
		t.Fatalf("render: %v", err)
	}
	body, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return string(body)
}

func industryReportData(mix *domain.IndustryMix) ReportData {
	return ReportData{
		GeneratedAt: time.Unix(1700000000, 0).UTC(),
		Title:       "月报",
		Portfolios:  []PortfolioSection{{Name: "主组合", IndustryMix: mix}},
	}
}

func sampleMix() *domain.IndustryMix {
	return &domain.IndustryMix{
		TotalAmount:      10000,
		ClassifiedAmount: 7000,
		Slices: []domain.IndustrySlice{
			{Industry: "白酒Ⅱ", Amount: 4000, WeightPct: 40, ViaCodes: []string{"600519", "110022"}},
			{Industry: "银行Ⅱ", Amount: 3000, WeightPct: 30, ViaCodes: []string{"000001"}},
		},
		Uncategorized: []domain.UncategorizedAmount{
			{Code: "005827", Name: "易方达蓝筹", Amount: 2500, Reason: "基金未披露的仓位"},
			{Code: "159915", Amount: 500, Reason: "该代码没有所属行业板块"},
		},
		Findings: []domain.XRayFinding{{
			Rule: "industry_concentration", Severity: domain.XRaySeverityWarning,
			Title: "白酒Ⅱ 占 40.0%", Detail: "这是穿透后才看得见的集中",
		}},
		Caveats: []string{"基金按季度披露，这之后的调仓看不到"},
	}
}

// The mix is the one thing about a portfolio that cannot be read off the
// holdings table — it takes a look-through plus a classification. A report read
// away from the app carried the concentration figures but never the industries
// they were concentrated in.
func TestReportCarriesTheIndustryMix(t *testing.T) {
	data := industryReportData(sampleMix())
	section := []string{string(domain.SectionIndustryMix)}

	for _, tc := range []struct {
		name     string
		renderer Renderer
		ext      string
	}{
		{"markdown", MarkdownRenderer{}, "md"},
		{"html", HTMLRenderer{}, "html"},
	} {
		body := renderSections(t, tc.renderer, data, section, tc.ext)
		for _, want := range []string{"白酒Ⅱ", "40.0", "银行Ⅱ", "600519"} {
			if !strings.Contains(body, want) {
				t.Fatalf("%s report is missing %q:\n%s", tc.name, want, body)
			}
		}
		// Every yuan is either in a slice or in this list with a reason. A mix
		// that prints only its slices reads as covering the whole book.
		for _, want := range []string{"005827", "基金未披露的仓位", "159915"} {
			if !strings.Contains(body, want) {
				t.Fatalf("%s report drops the unclassified money (%q):\n%s", tc.name, want, body)
			}
		}
		// The denominator, stated: 40% of what.
		if !strings.Contains(body, "10000") && !strings.Contains(body, "10,000") {
			t.Fatalf("%s report does not state the denominator:\n%s", tc.name, body)
		}
		if !strings.Contains(body, "穿透后才看得见的集中") {
			t.Fatalf("%s report drops the finding:\n%s", tc.name, body)
		}
	}
}

// A book whose mix could not be computed — the classifier was down, or nothing
// was held — gets no section rather than an empty table implying 0% everywhere.
func TestReportOmitsTheIndustrySectionWithoutAMix(t *testing.T) {
	data := industryReportData(nil)
	body := renderToString(t, MarkdownRenderer{}, data, "md")
	if strings.Contains(body, "行业分布") {
		t.Fatalf("expected no industry section:\n%s", body)
	}
}

// Sections are opt-in per template. A template written before the mix existed
// must not suddenly grow a section its author never chose.
func TestReportSkipsTheIndustryMixWhenTheSectionIsNotSelected(t *testing.T) {
	data := industryReportData(sampleMix())
	body := renderSections(t, MarkdownRenderer{}, data, []string{string(domain.SectionPortfolioOverview)}, "md")
	if strings.Contains(body, "白酒Ⅱ") {
		t.Fatalf("industry section rendered without being selected:\n%s", body)
	}
}

func TestXLSXCarriesTheIndustryMix(t *testing.T) {
	f := renderWorkbook(t, industryReportData(sampleMix()), []string{string(domain.SectionIndustryMix)})
	if !hasSheet(f, "IndustryMix") {
		t.Fatalf("no IndustryMix sheet; got %v", f.GetSheetList())
	}
	body := sheetText(t, f, "IndustryMix")
	for _, want := range []string{"主组合", "白酒Ⅱ", "40", "600519"} {
		if !strings.Contains(body, want) {
			t.Fatalf("IndustryMix sheet is missing %q:\n%s", want, body)
		}
	}
	if !hasSheet(f, "IndustryUncategorized") {
		t.Fatalf("no IndustryUncategorized sheet; got %v", f.GetSheetList())
	}
	unclassified := sheetText(t, f, "IndustryUncategorized")
	for _, want := range []string{"005827", "基金未披露的仓位"} {
		if !strings.Contains(unclassified, want) {
			t.Fatalf("IndustryUncategorized sheet is missing %q:\n%s", want, unclassified)
		}
	}
}

func TestXLSXOmitsTheIndustrySheetsWithoutAMix(t *testing.T) {
	f := renderWorkbook(t, industryReportData(nil), []string{string(domain.SectionIndustryMix)})
	for _, sheet := range []string{"IndustryMix", "IndustryUncategorized"} {
		if hasSheet(f, sheet) {
			t.Fatalf("expected no %s sheet; got %v", sheet, f.GetSheetList())
		}
	}
}
