package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

// eveningRunAt is 2026-07-02 20:00 in Shanghai — a scheduled run that finishes
// after the market has closed and after the day's net value is fixed.
func eveningRunAt() time.Time { return time.Date(2026, 7, 2, 12, 0, 0, 0, time.UTC) }

/*
Advice written after the subscription cutoff is settled from the next day's bar.

Anchoring it to the run's own day credits the advice with a net value that was
already fixed when it was written — and that the model had seen the close behind
— so every evening run collected a free day of return. The number that comes out
of here is what the rebalance prompt is calibrated against, so the inflation does
not stay on the page.
*/
func TestRebalanceScorecardEntersAfterTheSubscriptionCutoff(t *testing.T) {
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110011": verdictNavSeries("2026-07-02", 1.0, 1.10, 1.11, 1.12, 1.13),
	}}
	row := rebalanceRow("110011", 0, 0.20, nil)
	row.RunAt = eveningRunAt()
	service := newRebalanceScoreServiceForTest([]repository.RebalanceTargetRow{row}, nav)

	result, err := service.Scorecard(context.Background(), "u1", RebalanceScorecardArgs{HorizonDays: 2})
	if err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if len(result.Outcomes) != 1 {
		t.Fatalf("应结算出一条：%+v", result.Skipped)
	}
	outcome := result.Outcomes[0]
	if outcome.EntryTradeDate != "2026-07-03" {
		t.Fatalf("盘后生成的建议应从次日 bar 入场，得到 %s", outcome.EntryTradeDate)
	}
	// 1.10 → 1.12, not 1.00 → 1.12: the 10% jump on the run's own day belongs to
	// the day the advice was written about, not to the advice.
	if outcome.EntryNav != 1.10 {
		t.Fatalf("入场净值应为 1.10，得到 %v", outcome.EntryNav)
	}
}

// Before the cutoff nothing changes: the order still goes in at the run's own
// day. This is the case the settlement was originally written for and it must
// keep working.
func TestRebalanceScorecardStillEntersSameDayBeforeTheCutoff(t *testing.T) {
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110011": verdictNavSeries("2026-07-02", 1.0, 1.10, 1.11, 1.12),
	}}
	row := rebalanceRow("110011", 0, 0.20, nil)
	// 2026-07-02 02:00 UTC is 10:00 in Shanghai, with the market open.
	row.RunAt = time.Date(2026, 7, 2, 2, 0, 0, 0, time.UTC)
	service := newRebalanceScoreServiceForTest([]repository.RebalanceTargetRow{row}, nav)

	result, err := service.Scorecard(context.Background(), "u1", RebalanceScorecardArgs{HorizonDays: 2})
	if err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if len(result.Outcomes) != 1 {
		t.Fatalf("应结算出一条：%+v", result.Skipped)
	}
	if got := result.Outcomes[0].EntryTradeDate; got != "2026-07-02" {
		t.Fatalf("盘中生成的建议应从当日 bar 入场，得到 %s", got)
	}
}

/*
A judgement made after the cutoff is settled from the next day's bar too.

verdict_date stays the day the call was made — that is what the page says and it
is true — while the entry bar comes from the timestamp, which is the only field
that knows whether the market was still open. The two scorecards are read side by
side, so a rule applied to one of them and not the other would make them look
like they disagree about the same week.
*/
func TestVerdictScorecardEntersAfterTheSubscriptionCutoff(t *testing.T) {
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110011": verdictNavSeries("2026-07-02", 1.0, 1.10, 1.11, 1.12, 1.13),
	}}
	store := &stubVerdictStore{since: []domain.Verdict{{
		ID: "v1", RunID: "r1", Code: "110011", Name: "Fund", Action: domain.VerdictActionAdd,
		Confidence: 80, HorizonDays: 2, VerdictDate: "2026-07-02", CreatedAt: eveningRunAt(),
	}}}
	service := NewVerdictService(VerdictServiceArgs{Store: store, Nav: nav, Now: fixedNow})

	result, err := service.Scorecard(context.Background(), "u1", 180)
	if err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if len(result.Outcomes) != 1 {
		t.Fatalf("应结算出一条：%+v", result.Skipped)
	}
	if got := result.Outcomes[0].EntryTradeDate; got != "2026-07-03" {
		t.Fatalf("盘后做出的判断应从次日 bar 入场，得到 %s", got)
	}
}

// Rows written before the timestamp was consulted still settle: verdict_date is
// the fallback, and it is exactly the behaviour those rows were scored under. A
// missing timestamp must not turn an old judgement into an unscorable one and
// quietly shrink the denominator.
func TestVerdictScorecardFallsBackToTheVerdictDateWithoutATimestamp(t *testing.T) {
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110011": verdictNavSeries("2026-07-02", 1.0, 1.10, 1.11, 1.12),
	}}
	store := &stubVerdictStore{since: []domain.Verdict{{
		ID: "v1", RunID: "r1", Code: "110011", Name: "Fund", Action: domain.VerdictActionAdd,
		Confidence: 80, HorizonDays: 2, VerdictDate: "2026-07-02",
	}}}
	service := NewVerdictService(VerdictServiceArgs{Store: store, Nav: nav, Now: fixedNow})

	result, err := service.Scorecard(context.Background(), "u1", 180)
	if err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if len(result.Outcomes) != 1 {
		t.Fatalf("没有时间戳的旧判断仍应结算：%+v", result.Skipped)
	}
	if got := result.Outcomes[0].EntryTradeDate; got != "2026-07-02" {
		t.Fatalf("回退到判断日应从 2026-07-02 入场，得到 %s", got)
	}
}
