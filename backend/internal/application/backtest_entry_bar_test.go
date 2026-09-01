package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

// runAt builds a completed run whose picks were written at a given instant.
func runAt(at time.Time, picks ...domain.IndustryFundPick) domain.IndustryFundRun {
	run := completedRun(picks...)
	run.CreatedAt = at
	return run
}

/*
The entry bar belongs to the run, not to the quote the pick happened to carry.

entry_nav_date is the day of the last net value published when the run went out
— for a run on Monday that is Friday's number, already fixed and already known.
Anchoring there bought at a price that was history by the time anyone read the
recommendation, and handed every pick the weekend's move for free.
*/
func TestBacktestRunEntersOnTheRunsOwnDayNotTheQuotesDay(t *testing.T) {
	nav := &fakeNavHistory{byCode: map[string][]domain.FundNetValuePoint{"161725": sixBars("161725")}}
	// 2026-06-02 09:00 Shanghai, carrying the previous session's net value.
	at := time.Date(2026, 6, 2, 1, 0, 0, 0, time.UTC)
	svc := newBacktestService(runAt(at, pick("161725", "白酒A", 2.0, "2026-06-01")), nav, &fakeOutcomeStore{})

	got, err := svc.BacktestRun(context.Background(), "u1", "ir1", 3)
	if err != nil {
		t.Fatalf("BacktestRun: %v", err)
	}
	if len(got.Outcomes) != 1 {
		t.Fatalf("outcomes=%+v skipped=%+v", got.Outcomes, got.Skipped)
	}
	if entry := got.Outcomes[0].EntryTradeDate; entry != "2026-06-02" {
		t.Fatalf("入场 bar 应是 run 当天 2026-06-02，得到 %s（回到行情日等于白送一天）", entry)
	}
}

// And past the subscription cutoff it is the next bar, exactly as the two
// scorecards settle. One rule, three places that measure the same kind of claim.
func TestBacktestRunEntersAfterTheSubscriptionCutoff(t *testing.T) {
	nav := &fakeNavHistory{byCode: map[string][]domain.FundNetValuePoint{"161725": sixBars("161725")}}
	// 2026-06-02 20:00 Shanghai: the day's net value is already fixed.
	at := time.Date(2026, 6, 2, 12, 0, 0, 0, time.UTC)
	svc := newBacktestService(runAt(at, pick("161725", "白酒A", 2.0, "2026-06-01")), nav, &fakeOutcomeStore{})

	got, err := svc.BacktestRun(context.Background(), "u1", "ir1", 2)
	if err != nil {
		t.Fatalf("BacktestRun: %v", err)
	}
	if len(got.Outcomes) != 1 {
		t.Fatalf("outcomes=%+v skipped=%+v", got.Outcomes, got.Skipped)
	}
	if entry := got.Outcomes[0].EntryTradeDate; entry != "2026-06-03" {
		t.Fatalf("盘后生成的推荐应从次日 bar 入场，得到 %s", entry)
	}
}

/*
Runs from before net values were captured can be scored after all.

They were excluded on the grounds that the entry price was unrecoverable, and
that was true only while the entry price had to come from the pick. It comes
from the fund's own history now, located by the day the run went out — which
every run has always recorded. The whole early history of this feature was
sitting in the excluded column for no reason, shrinking the sample the average
is computed over.
*/
func TestBacktestRunScoresAPickThatPredatesEntryPriceCapture(t *testing.T) {
	nav := &fakeNavHistory{byCode: map[string][]domain.FundNetValuePoint{"161725": sixBars("161725")}}
	store := &fakeOutcomeStore{}
	historical := domain.IndustryFundPick{Code: "161725", Name: "白酒A"}
	svc := newBacktestService(runAt(time.Date(2026, 6, 1, 1, 0, 0, 0, time.UTC), historical), nav, store)

	got, err := svc.BacktestRun(context.Background(), "u1", "ir1", 5)
	if err != nil {
		t.Fatalf("BacktestRun: %v", err)
	}
	if len(got.Outcomes) != 1 || len(got.Skipped) != 0 {
		t.Fatalf("outcomes=%+v skipped=%+v", got.Outcomes, got.Skipped)
	}
	if got.Outcomes[0].EntryTradeDate != "2026-06-01" || got.Outcomes[0].EntryNav != 2.0 {
		t.Fatalf("入场应取净值序列里 run 当天那根 bar，得到 %+v", got.Outcomes[0])
	}
	if got.Summary.ExcludedCount != 0 || got.Summary.EvaluatedCount != 1 {
		t.Fatalf("summary = %+v", got.Summary)
	}
}

// Without a run timestamp there is still no anchor, and that stays an explained
// exclusion rather than a zero.
func TestBacktestRunExcludesARunWithNoTimestamp(t *testing.T) {
	nav := &fakeNavHistory{byCode: map[string][]domain.FundNetValuePoint{"161725": sixBars("161725")}}
	svc := newBacktestService(runAt(time.Time{}, pick("161725", "白酒A", 2.0, "2026-06-01")), nav, &fakeOutcomeStore{})

	got, err := svc.BacktestRun(context.Background(), "u1", "ir1", 5)
	if err != nil {
		t.Fatalf("BacktestRun: %v", err)
	}
	if len(got.Outcomes) != 0 || len(got.Skipped) != 1 {
		t.Fatalf("outcomes=%+v skipped=%+v", got.Outcomes, got.Skipped)
	}
	if got.Skipped[0].Kind != domain.BacktestSkipNoEntryNav || got.Skipped[0].Reason == "" {
		t.Fatalf("skip = %+v", got.Skipped[0])
	}
	// And no upstream call for a pick that cannot be anchored.
	if nav.calls != 0 {
		t.Fatalf("fetched net value history %d times for an unanchorable pick", nav.calls)
	}
}
