package domain

import (
	"strings"
	"testing"
	"time"
)

func findingsByRule(findings []XRayFinding, rule string) []XRayFinding {
	out := []XRayFinding{}
	for _, finding := range findings {
		if finding.Rule == rule {
			out = append(out, finding)
		}
	}
	return out
}

// Every threshold below is exclusive: a portfolio sitting exactly on the line is
// not yet the thing the rule warns about. Pinning it here means the boundary
// cannot drift the next time a threshold is tuned.
func TestXRayStockConcentrationTriggersOnlyAboveTheThreshold(t *testing.T) {
	atThreshold := LookThrough(
		[]Holding{{Code: "A", Amount: 10000}},
		map[string]FundPortfolio{"A": fundPortfolio("A", "2026-06-30", line("600519", "贵州茅台", XRayStockConcentrationPct))},
		nil, time.Date(2026, 8, 12, 0, 0, 0, 0, time.UTC))
	if got := findingsByRule(atThreshold.Findings, "stock_concentration"); len(got) != 0 {
		t.Fatalf("恰好等于阈值不应告警，得到 %+v", got)
	}

	above := LookThrough(
		[]Holding{{Code: "A", Amount: 10000}},
		map[string]FundPortfolio{"A": fundPortfolio("A", "2026-06-30", line("600519", "贵州茅台", XRayStockConcentrationPct+0.1))},
		nil, time.Date(2026, 8, 12, 0, 0, 0, 0, time.UTC))
	got := findingsByRule(above.Findings, "stock_concentration")
	if len(got) != 1 {
		t.Fatalf("超过阈值应告警一条，得到 %+v", got)
	}
	if !strings.Contains(got[0].Title, "贵州茅台") {
		t.Fatalf("标题应说清是哪只股票，得到 %q", got[0].Title)
	}
}

func TestXRayFundOverlapTriggersOnlyAboveTheThreshold(t *testing.T) {
	// Overlap is Σ min(weight in A, weight in B). One shared name at exactly the
	// threshold in both funds puts the pair exactly on the line.
	holdings := []Holding{{Code: "A", Amount: 10000}, {Code: "B", Amount: 10000}}
	at := LookThrough(holdings, map[string]FundPortfolio{
		"A": fundPortfolio("A", "2026-06-30", line("600519", "贵州茅台", XRayFundOverlapPct), line("000858", "五粮液", 20)),
		"B": fundPortfolio("B", "2026-06-30", line("600519", "贵州茅台", XRayFundOverlapPct), line("300750", "宁德时代", 20)),
	}, nil, time.Now())
	if got := findingsByRule(at.Findings, "fund_overlap"); len(got) != 0 {
		t.Fatalf("恰好等于 %.0f%% 不应告警，得到 %+v", XRayFundOverlapPct, got)
	}

	above := LookThrough(holdings, map[string]FundPortfolio{
		"A": fundPortfolio("A", "2026-06-30", line("600519", "贵州茅台", XRayFundOverlapPct+1), line("000858", "五粮液", 20)),
		"B": fundPortfolio("B", "2026-06-30", line("600519", "贵州茅台", XRayFundOverlapPct+1), line("300750", "宁德时代", 20)),
	}, nil, time.Now())
	if got := findingsByRule(above.Findings, "fund_overlap"); len(got) != 1 {
		t.Fatalf("超过阈值应告警一条，得到 %+v", got)
	}
}

func TestXRayStaleReportTriggersOnlyPastTheWindow(t *testing.T) {
	now := time.Date(2026, 8, 12, 0, 0, 0, 0, time.UTC)
	fresh := now.AddDate(0, 0, -XRayStaleReportDays).Format("2006-01-02")
	stale := now.AddDate(0, 0, -XRayStaleReportDays-1).Format("2006-01-02")

	atWindow := LookThrough([]Holding{{Code: "A", Amount: 10000}},
		map[string]FundPortfolio{"A": fundPortfolio("A", fresh, line("600519", "贵州茅台", 50))}, nil, now)
	if got := findingsByRule(atWindow.Findings, "stale_report"); len(got) != 0 {
		t.Fatalf("恰好 %d 天不应算陈旧，得到 %+v", XRayStaleReportDays, got)
	}

	past := LookThrough([]Holding{{Code: "A", Amount: 10000}},
		map[string]FundPortfolio{"A": fundPortfolio("A", stale, line("600519", "贵州茅台", 50))}, nil, now)
	if got := findingsByRule(past.Findings, "stale_report"); len(got) != 1 {
		t.Fatalf("超过 %d 天应告警，得到 %+v", XRayStaleReportDays, got)
	}
}

// Low coverage has to come first: a concentration number computed from a fifth
// of the portfolio is a different claim than the same number computed from
// nearly all of it, and the reader has to see which one this is before the
// number.
func TestXRayReportsLowCoverageBeforeAnythingItQualifies(t *testing.T) {
	result := LookThrough([]Holding{{Code: "A", Amount: 10000}},
		map[string]FundPortfolio{
			"A": fundPortfolio("A", "2026-06-30", line("600519", "贵州茅台", 20), line("000858", "五粮液", 15)),
		}, nil, time.Date(2026, 8, 12, 0, 0, 0, 0, time.UTC))

	if len(result.Findings) == 0 {
		t.Fatal("35% 的覆盖率应产出低覆盖告警")
	}
	if result.Findings[0].Rule != "low_coverage" {
		t.Fatalf("低覆盖率应排在第一条，得到 %q", result.Findings[0].Rule)
	}
	if len(findingsByRule(result.Findings, "stock_concentration")) == 0 {
		t.Fatal("低覆盖不应吞掉集中度告警，两者都要出现")
	}
}

func TestXRayLowCoverageTriggersOnlyBelowTheThreshold(t *testing.T) {
	now := time.Date(2026, 8, 12, 0, 0, 0, 0, time.UTC)
	at := LookThrough([]Holding{{Code: "A", Amount: 10000}},
		map[string]FundPortfolio{"A": fundPortfolio("A", "2026-06-30", line("600519", "贵州茅台", XRayLowCoveragePct))},
		nil, now)
	if got := findingsByRule(at.Findings, "low_coverage"); len(got) != 0 {
		t.Fatalf("恰好等于 %.0f%% 不应算低覆盖，得到 %+v", XRayLowCoveragePct, got)
	}

	below := LookThrough([]Holding{{Code: "A", Amount: 10000}},
		map[string]FundPortfolio{"A": fundPortfolio("A", "2026-06-30", line("600519", "贵州茅台", XRayLowCoveragePct-0.1))},
		nil, now)
	if got := findingsByRule(below.Findings, "low_coverage"); len(got) != 1 {
		t.Fatalf("低于阈值应告警，得到 %+v", got)
	}
}
