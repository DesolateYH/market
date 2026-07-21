package domain

import "testing"

func TestReportFormatValid(t *testing.T) {
	for _, f := range []ReportFormat{ReportFormatMarkdown, ReportFormatHTML, ReportFormatXLSX} {
		if !f.Valid() {
			t.Fatalf("expected %q valid", f)
		}
	}
	if ReportFormat("pdf").Valid() {
		t.Fatal("pdf not supported in Phase 5")
	}
}

func TestReportSectionValid(t *testing.T) {
	for _, s := range []ReportSection{SectionPortfolioOverview, SectionAISummary, SectionPerformance, SectionAlerts} {
		if !s.Valid() {
			t.Fatalf("expected %q valid", s)
		}
	}
	if ReportSection("bogus").Valid() {
		t.Fatal("bogus section invalid")
	}
}

func TestValidateReportTemplate(t *testing.T) {
	ok := ReportTemplate{Name: "Weekly", OutputFormat: ReportFormatXLSX, Sections: []string{"portfolio_overview"}, PortfolioIDs: []string{"p1"}}
	if err := ValidateReportTemplate(ok); err != nil {
		t.Fatalf("expected valid, got %v", err)
	}
	if err := ValidateReportTemplate(ReportTemplate{Name: "", OutputFormat: ReportFormatXLSX, PortfolioIDs: []string{"p1"}}); err == nil {
		t.Fatal("blank name should fail")
	}
	if err := ValidateReportTemplate(ReportTemplate{Name: "x", OutputFormat: "pdf", PortfolioIDs: []string{"p1"}}); err == nil {
		t.Fatal("bad format should fail")
	}
	if err := ValidateReportTemplate(ReportTemplate{Name: "x", OutputFormat: ReportFormatXLSX, PortfolioIDs: nil}); err == nil {
		t.Fatal("no portfolios should fail")
	}
	if err := ValidateReportTemplate(ReportTemplate{Name: "x", OutputFormat: ReportFormatXLSX, PortfolioIDs: []string{"p1"}, Sections: []string{"nope"}}); err == nil {
		t.Fatal("bad section should fail")
	}
	if err := ValidateReportTemplate(ReportTemplate{Name: "x", OutputFormat: ReportFormatXLSX, PortfolioIDs: []string{"p1"}, Sections: nil}); err == nil {
		t.Fatal("empty sections should fail")
	}
}
