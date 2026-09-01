package application

import (
	"context"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

// manyVerdicts builds n identical settleable judgements, enough to reach a scan
// cap without caring what any single one says.
func manyVerdicts(n int) []domain.Verdict {
	out := make([]domain.Verdict, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, domain.Verdict{
			ID: "v", RunID: "r", Code: "110011", Name: "Fund", Action: domain.VerdictActionAdd,
			Confidence: 80, HorizonDays: 2, VerdictDate: "2026-07-02",
			CreatedAt: time.Date(2026, 7, 2, 1, 0, 0, 0, time.UTC),
		})
	}
	return out
}

/*
Filling the scan is reported, because the counts then describe less than asked.

The read is capped and ordered newest first, while the window runs to two years.
An account running a scheduled analysis over a few books passes the cap well
inside that, and the page went on saying 共 N 条，统计窗口最近 730 天 about the
last few months.
*/
func TestVerdictScorecardSaysWhenItFilledTheScan(t *testing.T) {
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110011": verdictNavSeries("2026-07-02", 1.0, 1.10, 1.11, 1.12),
	}}
	store := &stubVerdictStore{since: manyVerdicts(maxScorecardVerdicts)}
	service := NewVerdictService(VerdictServiceArgs{Store: store, Nav: nav, Now: fixedNow})

	result, err := service.Scorecard(context.Background(), "u1", 730)
	if err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if !result.Scorecard.ScanTruncated {
		t.Fatal("取满上限时必须标记截断")
	}
	if !strings.Contains(result.Scorecard.DenominatorNote, "500") {
		t.Fatalf("分母说明没有点名上限：%q", result.Scorecard.DenominatorNote)
	}
}

// Below the cap nothing is said: a scorecard that warns about truncation on
// every load teaches the reader to ignore the line that matters.
func TestVerdictScorecardStaysQuietBelowTheScanCap(t *testing.T) {
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110011": verdictNavSeries("2026-07-02", 1.0, 1.10, 1.11, 1.12),
	}}
	store := &stubVerdictStore{since: manyVerdicts(3)}
	service := NewVerdictService(VerdictServiceArgs{Store: store, Nav: nav, Now: fixedNow})

	result, err := service.Scorecard(context.Background(), "u1", 730)
	if err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if result.Scorecard.ScanTruncated {
		t.Fatal("没取满不该报截断")
	}
}

func TestRebalanceScorecardSaysWhenItFilledTheScan(t *testing.T) {
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110011": verdictNavSeries("2026-07-02", 1.0, 1.10, 1.11, 1.12),
	}}
	rows := make([]repository.RebalanceTargetRow, 0, maxRebalanceTargets)
	for i := 0; i < maxRebalanceTargets; i++ {
		row := rebalanceRow("110011", 0, 0.20, nil)
		row.RunAt = time.Date(2026, 7, 2, 1, 0, 0, 0, time.UTC)
		rows = append(rows, row)
	}
	service := newRebalanceScoreServiceForTest(rows, nav)

	result, err := service.Scorecard(context.Background(), "u1", RebalanceScorecardArgs{HorizonDays: 2, WindowDays: 730})
	if err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if !result.Scorecard.ScanTruncated {
		t.Fatal("取满上限时必须标记截断")
	}
	if !strings.Contains(result.Scorecard.DenominatorNote, "500") {
		t.Fatalf("分母说明没有点名上限：%q", result.Scorecard.DenominatorNote)
	}
}
