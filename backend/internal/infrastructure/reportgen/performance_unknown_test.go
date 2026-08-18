package reportgen

import (
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func perfReportData(points []ValuePoint) ReportData {
	return ReportData{
		GeneratedAt: time.Unix(1700000000, 0).UTC(),
		Title:       "月报",
		Portfolios:  []PortfolioSection{{Name: "主组合", ValuePoints: points}},
	}
}

// A book with no market-value snapshots has an unknown return, not a zero one.
// The section printed "累计收益率: 0.00% / 最大回撤: 0.00% / 观测点: 0", which reads
// as a flat book that never drew down — and this is the archived copy, where
// there is nothing else to check it against.
func TestReportSaysTheReturnIsUnknownWithoutObservations(t *testing.T) {
	sections := []string{string(domain.SectionPerformance)}

	for _, tc := range []struct {
		name     string
		renderer Renderer
		ext      string
	}{
		{"markdown", MarkdownRenderer{}, "md"},
		{"html", HTMLRenderer{}, "html"},
	} {
		body := renderSections(t, tc.renderer, perfReportData(nil), sections, tc.ext)
		if strings.Contains(body, "0.00%") {
			t.Fatalf("%s report printed a 0%% return off no observations:\n%s", tc.name, body)
		}
		if !strings.Contains(body, "还没有市值观测点") {
			t.Fatalf("%s report does not explain the gap:\n%s", tc.name, body)
		}
	}
}

// One observation is a starting point, not a return: the curve needs two to have
// moved at all.
func TestReportSaysTheReturnIsUnknownWithASingleObservation(t *testing.T) {
	body := renderSections(t, MarkdownRenderer{},
		perfReportData([]ValuePoint{{T: time.Unix(1700000000, 0).UTC(), Value: 1000}}),
		[]string{string(domain.SectionPerformance)}, "md")

	if strings.Contains(body, "0.00%") {
		t.Fatalf("printed a 0%% return off one observation:\n%s", body)
	}
}

// With a real curve the figures render exactly as before.
func TestReportStillPrintsTheReturnWithACurve(t *testing.T) {
	data := perfReportData([]ValuePoint{
		{T: time.Unix(1700000000, 0).UTC(), Value: 1000},
		{T: time.Unix(1700086400, 0).UTC(), Value: 1100},
	})
	data.Portfolios[0].CumulativeReturnPct = 10
	data.Portfolios[0].MaxDrawdownPct = 2

	body := renderSections(t, MarkdownRenderer{}, data, []string{string(domain.SectionPerformance)}, "md")
	if !strings.Contains(body, "10.00%") || !strings.Contains(body, "2.00%") {
		t.Fatalf("the real figures went missing:\n%s", body)
	}
}

// A spreadsheet averages an unexplained 0 into a nonsense number, so the cells
// are left empty rather than zeroed — the same rule the missing benchmark uses.
func TestXLSXLeavesTheReturnCellsEmptyWithoutObservations(t *testing.T) {
	f := renderWorkbook(t, perfReportData(nil), []string{string(domain.SectionPerformance)})
	body := sheetText(t, f, "Performance")

	if strings.Contains(body, "主组合|0|0|0|") {
		t.Fatalf("Performance sheet zeroed an unknown return:\n%s", body)
	}
	if !strings.Contains(body, "主组合|||") {
		t.Fatalf("expected empty return cells:\n%s", body)
	}
}
