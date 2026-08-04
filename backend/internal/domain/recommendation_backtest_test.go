package domain

import (
	"errors"
	"strings"
	"testing"
)

// A net-value series with a deliberate gap: 2026-01-03/04 are a weekend, and
// 2026-01-09 is missing as a holiday would be. Anything that reaches "30 trading
// days later" by adding days to a date lands on one of these.
func gappySeries() []FundNetValuePoint {
	return []FundNetValuePoint{
		{Date: "2026-01-01", NetValue: 1.00},
		{Date: "2026-01-02", NetValue: 1.10},
		{Date: "2026-01-05", NetValue: 1.20},
		{Date: "2026-01-06", NetValue: 1.30},
		{Date: "2026-01-07", NetValue: 1.40},
		{Date: "2026-01-08", NetValue: 1.50},
		{Date: "2026-01-12", NetValue: 1.60},
	}
}

func TestEvalBarAfterCountsBarsNotCalendarDays(t *testing.T) {
	entry, eval, err := EvalBarAfter(gappySeries(), "2026-01-02", 3)
	if err != nil {
		t.Fatalf("EvalBarAfter: %v", err)
	}
	if entry.Date != "2026-01-02" || entry.NetValue != 1.10 {
		t.Fatalf("entry bar = %+v, want 2026-01-02 @ 1.10", entry)
	}
	// 3 bars after 01-02 is 01-07. Date arithmetic would have said 01-05, which
	// is only 1 trading day later — a third of the window, reported as the whole.
	if eval.Date != "2026-01-07" || eval.NetValue != 1.40 {
		t.Fatalf("eval bar = %+v, want 2026-01-07 @ 1.40", eval)
	}
}

// A pick made on a day the fund published no net value (the quote can lag a day,
// and a run can be generated over a weekend) still has to anchor somewhere
// defensible: the first bar the money could actually have gone in at.
func TestEvalBarAfterAnchorsOnTheFirstBarAtOrAfterTheEntryDay(t *testing.T) {
	entry, eval, err := EvalBarAfter(gappySeries(), "2026-01-03", 2)
	if err != nil {
		t.Fatalf("EvalBarAfter: %v", err)
	}
	if entry.Date != "2026-01-05" {
		t.Fatalf("entry bar = %+v, want the 01-05 bar", entry)
	}
	if eval.Date != "2026-01-07" {
		t.Fatalf("eval bar = %+v, want 2026-01-07", eval)
	}
}

// The single most important negative case: a pick made three days ago has no
// 30-day result. Reporting the three-day move as one is how a backtest lies.
func TestEvalBarAfterRefusesAPartialWindow(t *testing.T) {
	// 01-07 is the 5th of 7 bars, so only 2 bars follow it.
	for _, horizon := range []int{3, 4, 30} {
		_, _, err := EvalBarAfter(gappySeries(), "2026-01-07", horizon)
		if !errors.Is(err, ErrBacktestNotDue) {
			t.Fatalf("horizon %d: err = %v, want ErrBacktestNotDue", horizon, err)
		}
	}
	// Exactly enough bars is due; one bar short is not.
	if _, eval, err := EvalBarAfter(gappySeries(), "2026-01-07", 2); err != nil {
		t.Fatalf("exactly-aged pick must be due, got %v", err)
	} else if eval.Date != "2026-01-12" {
		t.Fatalf("eval bar = %+v, want the last bar 2026-01-12", eval)
	}
}

func TestEvalBarAfterReportsAnUnlocatableEntryDay(t *testing.T) {
	// After the whole series: a pick made today, before any bar exists for it.
	if _, _, err := EvalBarAfter(gappySeries(), "2026-02-01", 1); !errors.Is(err, ErrBacktestNoEntryBar) {
		t.Fatalf("err = %v, want ErrBacktestNoEntryBar", err)
	}
	if _, _, err := EvalBarAfter(nil, "2026-01-02", 1); !errors.Is(err, ErrBacktestNoEntryBar) {
		t.Fatalf("empty series: err = %v, want ErrBacktestNoEntryBar", err)
	}
}

func TestEvalBarAfterRejectsANonPositiveHorizon(t *testing.T) {
	for _, horizon := range []int{0, -1} {
		if _, _, err := EvalBarAfter(gappySeries(), "2026-01-02", horizon); !errors.Is(err, ErrInvalidBacktest) {
			t.Fatalf("horizon %d: err = %v, want ErrInvalidBacktest", horizon, err)
		}
	}
}

func TestEvalBarAfterToleratesAnUnsortedSeries(t *testing.T) {
	scrambled := []FundNetValuePoint{
		{Date: "2026-01-07", NetValue: 1.40},
		{Date: "2026-01-02", NetValue: 1.10},
		{Date: "2026-01-05", NetValue: 1.20},
	}
	_, eval, err := EvalBarAfter(scrambled, "2026-01-02", 2)
	if err != nil {
		t.Fatalf("EvalBarAfter: %v", err)
	}
	if eval.Date != "2026-01-07" {
		t.Fatalf("eval bar = %+v, want 2026-01-07", eval)
	}
	// The caller's slice must come back in the order they handed it over.
	if scrambled[0].Date != "2026-01-07" {
		t.Fatalf("the caller's slice was sorted in place: %+v", scrambled)
	}
}

func TestReturnPctBetween(t *testing.T) {
	got, ok := ReturnPctBetween(1.0, 1.125)
	if !ok || got != 12.5 {
		t.Fatalf("ReturnPctBetween(1.0, 1.125) = %v, %v; want 12.5, true", got, ok)
	}
	// A non-positive entry is missing data, not a price. Dividing by it is how a
	// pick nobody can judge becomes the best call ever made.
	for _, entry := range []float64{0, -1} {
		if _, ok := ReturnPctBetween(entry, 1.5); ok {
			t.Fatalf("entry %v must not produce a return", entry)
		}
	}
	if _, ok := ReturnPctBetween(1.0, 0); ok {
		t.Fatal("a non-positive evaluation net value must not produce a return")
	}
}

func outcome(code string, ret float64) RecommendationOutcome {
	return RecommendationOutcome{Code: code, ReturnPct: ret}
}

func TestSummarizeBacktestStatesItsDenominator(t *testing.T) {
	outcomes := []RecommendationOutcome{outcome("a", 10), outcome("b", -4), outcome("c", 2)}
	skipped := []RecommendationSkip{
		{Code: "d", Kind: BacktestSkipNotDue, Reason: "还不到评估时点"},
		{Code: "e", Kind: BacktestSkipNoEntryNav, Reason: "推荐时未记录净值"},
		{Code: "f", Kind: BacktestSkipNavUnavailable, Reason: "净值历史获取失败"},
	}

	s := SummarizeBacktest(30, 6, outcomes, skipped)

	if s.PicksTotal != 6 || s.EvaluatedCount != 3 {
		t.Fatalf("counts = %d evaluated of %d picks, want 3 of 6", s.EvaluatedCount, s.PicksTotal)
	}
	// Pending and excluded are different things: one will become an answer, the
	// other never will. Lumping them together hides which.
	if s.PendingCount != 1 || s.ExcludedCount != 2 {
		t.Fatalf("pending=%d excluded=%d, want 1 and 2", s.PendingCount, s.ExcludedCount)
	}
	if s.AvgReturnPct == nil || *s.AvgReturnPct != 2.67 {
		t.Fatalf("avg = %+v, want 2.67", s.AvgReturnPct)
	}
	if s.MedianReturnPct == nil || *s.MedianReturnPct != 2 {
		t.Fatalf("median = %+v, want 2", s.MedianReturnPct)
	}
	if s.RisingCount != 2 || s.RisingRatePct == nil || *s.RisingRatePct != 66.67 {
		t.Fatalf("rising = %d / %+v, want 2 and 66.67", s.RisingCount, s.RisingRatePct)
	}
	// The number is meaningless without the denominator next to it.
	if s.DenominatorNote == "" || s.MetricNote == "" {
		t.Fatalf("both notes must be filled: %+v", s)
	}
	// 上涨比例, never 胜率: there is no market baseline here to have beaten.
	if !strings.Contains(s.MetricNote, "上涨比例") {
		t.Fatalf("metric note must name the metric 上涨比例: %q", s.MetricNote)
	}
	if strings.Contains(s.MetricNote, "胜率") && !strings.Contains(s.MetricNote, "不称胜率") {
		t.Fatalf("metric note must not claim a 胜率: %q", s.MetricNote)
	}
}

func TestSummarizeBacktestLeavesStatsUnknownWithNothingEvaluated(t *testing.T) {
	s := SummarizeBacktest(30, 2, nil, []RecommendationSkip{
		{Code: "a", Kind: BacktestSkipNotDue}, {Code: "b", Kind: BacktestSkipNoEntryNav},
	})

	// 0% average return is a claim about performance. nil is the truth.
	if s.AvgReturnPct != nil || s.MedianReturnPct != nil || s.RisingRatePct != nil {
		t.Fatalf("stats over an empty sample must be unknown, got %+v", s)
	}
	if s.EvaluatedCount != 0 || s.PicksTotal != 2 {
		t.Fatalf("counts = %+v", s)
	}
}

func TestSummarizeBacktestMedianOfAnEvenSample(t *testing.T) {
	s := SummarizeBacktest(30, 4, []RecommendationOutcome{
		outcome("a", 1), outcome("b", 4), outcome("c", -2), outcome("d", 3),
	}, nil)
	if s.MedianReturnPct == nil || *s.MedianReturnPct != 2 {
		t.Fatalf("median = %+v, want 2 (mean of 1 and 3)", s.MedianReturnPct)
	}
}
