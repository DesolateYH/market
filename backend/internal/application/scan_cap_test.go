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

// codeVerdicts builds n settleable judgements about one code.
func codeVerdicts(n int) []domain.Verdict {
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
"我在它上面判对过几次" is asked against a capped read too.

Fifty judgements about one code is a lot, but the count printed beside the answer
is presented as this code's whole history, and past the cap it is not.
*/
func TestCodeScoreSaysWhenItFilledTheScan(t *testing.T) {
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110011": verdictNavSeries("2026-07-02", 1.0, 1.10, 1.11, 1.12),
	}}
	store := &stubVerdictStore{byRun: codeVerdicts(maxCodeVerdicts)}
	service := NewVerdictService(VerdictServiceArgs{Store: store, Nav: nav, Now: fixedNow})

	score, err := service.ScoreByCode(context.Background(), "u1", "110011")
	if err != nil {
		t.Fatalf("ScoreByCode: %v", err)
	}
	if !score.ScanTruncated || score.ScanLimit != maxCodeVerdicts {
		t.Fatalf("取满上限时必须说出来：truncated=%v limit=%d", score.ScanTruncated, score.ScanLimit)
	}
}

/*
And the per-code average gets the market taken out of it.

A run of adds through a rising quarter answers "有没有判对" and "平均赚了多少"
without answering the question underneath both: whether any of it beat simply
holding the market.
*/
func TestCodeScoreMeasuresTheCallsAgainstTheMarket(t *testing.T) {
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110011": verdictNavSeries("2026-07-02", 1.00, 1.01, 1.02),
	}}
	store := &stubVerdictStore{byRun: codeVerdicts(codeScoreSampleFloor)}
	service := NewVerdictService(VerdictServiceArgs{
		Store: store, Nav: nav,
		Index: &fakeIndexCloses{closes: marketCloses("2026-07-02", 100, 103, 106)},
		Now:   fixedNow,
	})

	score, err := service.ScoreByCode(context.Background(), "u1", "110011")
	if err != nil {
		t.Fatalf("ScoreByCode: %v", err)
	}
	if score.ExcessComparedCount != codeScoreSampleFloor {
		t.Fatalf("超额分母 = %d, want %d", score.ExcessComparedCount, codeScoreSampleFloor)
	}
	if score.AvgExcessReturnPct == nil || *score.AvgExcessReturnPct != -4 {
		t.Fatalf("平均超额 = %v, want -4", score.AvgExcessReturnPct)
	}
}

// Without an index the excess is absent and has no denominator. Zero would say
// these calls exactly matched the market.
func TestCodeScoreLeavesTheExcessAbsentWithoutAnIndex(t *testing.T) {
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110011": verdictNavSeries("2026-07-02", 1.00, 1.01, 1.02),
	}}
	store := &stubVerdictStore{byRun: codeVerdicts(codeScoreSampleFloor)}
	service := NewVerdictService(VerdictServiceArgs{Store: store, Nav: nav, Now: fixedNow})

	score, err := service.ScoreByCode(context.Background(), "u1", "110011")
	if err != nil {
		t.Fatalf("ScoreByCode: %v", err)
	}
	if score.AvgExcessReturnPct != nil || score.ExcessComparedCount != 0 {
		t.Fatalf("没有指数时应完全缺失：%v / %d", score.AvgExcessReturnPct, score.ExcessComparedCount)
	}
	if score.AvgReturnPct == nil {
		t.Fatal("原来的平均收益不该受影响")
	}
}
