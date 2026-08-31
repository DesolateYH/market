package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type stubRebalanceTargets struct {
	rows  []repository.RebalanceTargetRow
	err   error
	since time.Time
	limit int
}

func (s *stubRebalanceTargets) ListTargetsSince(_ context.Context, _ string, since time.Time, limit int) ([]repository.RebalanceTargetRow, error) {
	s.since, s.limit = since, limit
	return s.rows, s.err
}

func floatPtr(v float64) *float64 { return &v }

func newRebalanceScoreServiceForTest(rows []repository.RebalanceTargetRow, nav *stubVerdictNav) *RebalanceScoreService {
	return NewRebalanceScoreService(RebalanceScoreServiceArgs{
		Targets: &stubRebalanceTargets{rows: rows}, Nav: nav, Now: fixedNow,
	})
}

// 2026-07-01 16:00 UTC is already 2026-07-02 in Shanghai. Anchoring the entry bar
// to the UTC day would shift every settlement by one bar for any run that lands
// after 16:00 UTC.
func rebalanceRunAt() time.Time { return time.Date(2026, 7, 1, 16, 0, 0, 0, time.UTC) }

func rebalanceRow(code string, current, target float64, confidence *int) repository.RebalanceTargetRow {
	return repository.RebalanceTargetRow{
		RunID: "run-1", PortfolioID: "p1", Code: code, Name: "Fund " + code,
		TargetWeight: target, CurrentWeight: floatPtr(current), Validated: true,
		Confidence: confidence, RunAt: rebalanceRunAt(),
	}
}

func TestRebalanceScorecardSettlesAnIncreaseAgainstTheLaterPrice(t *testing.T) {
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110011": verdictNavSeries("2026-07-02", 1.0, 1.01, 1.02, 1.10),
	}}
	confidence := 85
	service := newRebalanceScoreServiceForTest([]repository.RebalanceTargetRow{
		rebalanceRow("110011", 0.05, 0.20, &confidence),
	}, nav)

	result, err := service.Scorecard(context.Background(), "u1", RebalanceScorecardArgs{HorizonDays: 3})
	if err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if len(result.Outcomes) != 1 {
		t.Fatalf("应结算出一条：%+v", result)
	}
	outcome := result.Outcomes[0]
	if outcome.Direction != domain.RebalanceDirectionIncrease {
		t.Fatalf("方向应为加仓，得到 %s", outcome.Direction)
	}
	if outcome.Correct == nil || !*outcome.Correct {
		t.Fatalf("涨了就该判对，得到 %v", outcome.Correct)
	}
	if outcome.ReturnPct != 10 {
		t.Fatalf("区间收益应为 10%%，得到 %v", outcome.ReturnPct)
	}
	if result.Scorecard.AccuracyPct == nil || *result.Scorecard.AccuracyPct != 100 {
		t.Fatalf("准确率应为 100%%，得到 %v", result.Scorecard.AccuracyPct)
	}
}

// The advice was written on the run's own trading day, and that is the first day
// the money could have gone in. Starting from the quote's date instead would buy
// at a net value nobody could transact at and hand every target a free day of
// return.
func TestRebalanceScorecardEntersOnTheRunsOwnTradingDay(t *testing.T) {
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110011": verdictNavSeries("2026-06-30", 9.0, 9.5, 1.0, 1.01, 1.02, 1.10),
	}}
	service := newRebalanceScoreServiceForTest([]repository.RebalanceTargetRow{
		rebalanceRow("110011", 0, 0.20, nil),
	}, nav)

	result, err := service.Scorecard(context.Background(), "u1", RebalanceScorecardArgs{HorizonDays: 3})
	if err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if len(result.Outcomes) != 1 {
		t.Fatalf("应结算出一条：%+v", result.Skipped)
	}
	if got := result.Outcomes[0].EntryTradeDate; got != "2026-07-02" {
		t.Fatalf("入场 bar 应是 run 当天的上海日期 2026-07-02，得到 %s", got)
	}
}

// A target that failed validation was turned into a watch item, so no rebalance
// happened. It still comes back with a reason rather than vanishing.
func TestRebalanceScorecardExcludesTargetsThatFailedValidation(t *testing.T) {
	row := rebalanceRow("110011", 0, 0.20, nil)
	row.Validated = false
	service := newRebalanceScoreServiceForTest([]repository.RebalanceTargetRow{row},
		&stubVerdictNav{series: map[string][]domain.FundNetValuePoint{}})

	result, err := service.Scorecard(context.Background(), "u1", RebalanceScorecardArgs{HorizonDays: 3})
	if err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if len(result.Skipped) != 1 || result.Skipped[0].Kind != domain.RebalanceSkipNotValidated {
		t.Fatalf("未通过校验的目标应带原因跳过：%+v", result.Skipped)
	}
	if result.Scorecard.ExcludedCount != 1 || result.Scorecard.TargetsTotal != 1 {
		t.Fatalf("跳过项仍要进总数：%+v", result.Scorecard)
	}
}

// No action row means nobody recorded what the book held, and reading that as 0
// would turn a 维持 into a brand new position.
func TestRebalanceScorecardExcludesATargetWithNoRecordedHeldWeight(t *testing.T) {
	row := rebalanceRow("110011", 0, 0.20, nil)
	row.CurrentWeight = nil
	service := newRebalanceScoreServiceForTest([]repository.RebalanceTargetRow{row},
		&stubVerdictNav{series: map[string][]domain.FundNetValuePoint{}})

	result, err := service.Scorecard(context.Background(), "u1", RebalanceScorecardArgs{HorizonDays: 3})
	if err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if len(result.Skipped) != 1 || result.Skipped[0].Kind != domain.RebalanceSkipNoCurrentWeight {
		t.Fatalf("缺少当时持仓权重应带原因跳过：%+v", result.Skipped)
	}
}

func TestRebalanceScorecardNeverScoresAKeptWeight(t *testing.T) {
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110011": verdictNavSeries("2026-07-02", 1.0, 1.1, 1.2, 1.3),
	}}
	service := newRebalanceScoreServiceForTest([]repository.RebalanceTargetRow{
		rebalanceRow("110011", 0.20, 0.20, nil),
	}, nav)

	result, err := service.Scorecard(context.Background(), "u1", RebalanceScorecardArgs{HorizonDays: 3})
	if err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if len(result.Outcomes) != 0 {
		t.Fatalf("维持原仓位不应被判对错：%+v", result.Outcomes)
	}
	if result.Scorecard.NotDirectionalCount != 1 {
		t.Fatalf("应计入无方向那一档，得到 %+v", result.Scorecard)
	}
	// Never scored means never worth an upstream request.
	if nav.calls["110011"] != 0 {
		t.Fatalf("无方向的目标不该去取净值历史，取了 %d 次", nav.calls["110011"])
	}
}

func TestRebalanceScorecardReportsATargetThatHasNotAgedYet(t *testing.T) {
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110011": verdictNavSeries("2026-07-02", 1.0, 1.01),
	}}
	service := newRebalanceScoreServiceForTest([]repository.RebalanceTargetRow{
		rebalanceRow("110011", 0, 0.20, nil),
	}, nav)

	result, err := service.Scorecard(context.Background(), "u1", RebalanceScorecardArgs{HorizonDays: 20})
	if err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if len(result.Skipped) != 1 || result.Skipped[0].Kind != domain.RebalanceSkipNotDue {
		t.Fatalf("还不到评估时点应单独成类：%+v", result.Skipped)
	}
	if result.Scorecard.PendingCount != 1 || result.Scorecard.ExcludedCount != 0 {
		t.Fatalf("待评估不等于无法评估：%+v", result.Scorecard)
	}
}

func TestRebalanceScorecardSaysWhenTheNavHistoryCouldNotBeRead(t *testing.T) {
	nav := &stubVerdictNav{err: map[string]error{"110011": errors.New("上游超时")}}
	service := newRebalanceScoreServiceForTest([]repository.RebalanceTargetRow{
		rebalanceRow("110011", 0, 0.20, nil),
		rebalanceRow("110011", 0, 0.30, nil),
	}, nav)

	result, err := service.Scorecard(context.Background(), "u1", RebalanceScorecardArgs{HorizonDays: 3})
	if err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if len(result.Skipped) != 2 {
		t.Fatalf("两个目标都该带原因跳过：%+v", result.Skipped)
	}
	for _, skip := range result.Skipped {
		if skip.Kind != domain.RebalanceSkipNavUnavailable {
			t.Fatalf("取不到净值应归为无法评估：%+v", skip)
		}
	}
	// One failure per code, not per target: the same fund is advised in every run.
	if nav.calls["110011"] != 1 {
		t.Fatalf("同一个代码只该取一次净值历史，取了 %d 次", nav.calls["110011"])
	}
}

func TestRebalanceScorecardFetchesEachCodeOnce(t *testing.T) {
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110011": verdictNavSeries("2026-07-02", 1.0, 1.01, 1.02, 1.10),
	}}
	rows := []repository.RebalanceTargetRow{
		rebalanceRow("110011", 0.05, 0.20, nil),
		rebalanceRow("110011", 0.10, 0.30, nil),
		rebalanceRow("110011", 0.30, 0.10, nil),
	}
	service := newRebalanceScoreServiceForTest(rows, nav)

	if _, err := service.Scorecard(context.Background(), "u1", RebalanceScorecardArgs{HorizonDays: 3}); err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if nav.calls["110011"] != 1 {
		t.Fatalf("同一个代码只该取一次净值历史，取了 %d 次", nav.calls["110011"])
	}
}

func TestRebalanceScorecardRejectsAnImpossibleWindowOrHorizon(t *testing.T) {
	service := newRebalanceScoreServiceForTest(nil, &stubVerdictNav{})
	for _, args := range []RebalanceScorecardArgs{
		{WindowDays: -1},
		{WindowDays: 10_000},
		{HorizonDays: -1},
		{HorizonDays: 10_000},
	} {
		if _, err := service.Scorecard(context.Background(), "u1", args); err == nil {
			t.Fatalf("%+v 应被拒绝", args)
		}
	}
}

func TestRebalanceScorecardDefaultsItsWindowAndHorizon(t *testing.T) {
	targets := &stubRebalanceTargets{}
	service := NewRebalanceScoreService(RebalanceScoreServiceArgs{
		Targets: targets, Nav: &stubVerdictNav{}, Now: fixedNow,
	})
	result, err := service.Scorecard(context.Background(), "u1", RebalanceScorecardArgs{})
	if err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if result.WindowDays != DefaultRebalanceWindowDays || result.HorizonDays != DefaultRebalanceHorizonDays {
		t.Fatalf("默认窗口/周期错了：%+v", result)
	}
	wantSince := fixedNow().AddDate(0, 0, -DefaultRebalanceWindowDays)
	if !targets.since.Equal(wantSince) {
		t.Fatalf("查询起点应为 %v，得到 %v", wantSince, targets.since)
	}
	// An empty account gets the caveats too: they are what stops an empty card
	// from being read as "nothing has worked".
	if len(result.Scorecard.Caveats) == 0 {
		t.Fatal("空样本也要带口径说明")
	}
	if !strings.Contains(result.Scorecard.DenominatorNote, "共 0 个目标") {
		t.Fatalf("分母说明应如实说零：%s", result.Scorecard.DenominatorNote)
	}
}
