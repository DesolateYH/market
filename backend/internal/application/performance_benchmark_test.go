package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeBenchSource struct {
	closes []domain.IndexClose
	err    error
	calls  int
	symbol string
	bars   int
}

func (f *fakeBenchSource) DailyCloses(_ context.Context, symbol string, bars int) ([]domain.IndexClose, error) {
	f.calls++
	f.symbol = symbol
	f.bars = bars
	return f.closes, f.err
}

func day(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func daySnap(t time.Time, amount, price float64) repository.HoldingsSnapshot {
	return repository.HoldingsSnapshot{
		StartedAt: t,
		Holdings:  []domain.AnalyzedHolding{{Code: "AAPL", Amount: amount, Quote: domain.AssetQuote{Code: "AAPL", Price: price}}},
	}
}

func TestPerformance_BenchmarkAlignedToSnapshots(t *testing.T) {
	src := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		daySnap(day(2026, 3, 2).Add(15*time.Hour), 100, 100),
		daySnap(day(2026, 3, 3).Add(15*time.Hour), 110, 110),
		daySnap(day(2026, 3, 4).Add(15*time.Hour), 121, 121),
	}}
	bench := &fakeBenchSource{closes: []domain.IndexClose{
		{Date: day(2026, 2, 27), Close: 3000},
		{Date: day(2026, 3, 2), Close: 4000},
		{Date: day(2026, 3, 3), Close: 4200},
		{Date: day(2026, 3, 4), Close: 4100},
	}}
	svc := NewPerformanceService(src, bench)

	perf, err := svc.Series(context.Background(), testUserID, "p1", "all", "sh000300")
	if err != nil {
		t.Fatalf("Series: %v", err)
	}
	if perf.Benchmark == nil {
		t.Fatalf("expected a benchmark series, got benchmark_error=%q", perf.BenchmarkError)
	}
	if bench.symbol != "sh000300" {
		t.Fatalf("fetched symbol %q, want sh000300", bench.symbol)
	}
	if perf.Benchmark.Name != "沪深300" {
		t.Fatalf("benchmark name %q", perf.Benchmark.Name)
	}
	if len(perf.Benchmark.Points) != 3 {
		t.Fatalf("expected 3 benchmark points (one per snapshot), got %d", len(perf.Benchmark.Points))
	}
	// Normalized on the close aligned to the first snapshot: 4000 -> 0%, 4200 ->
	// +5%, 4100 -> +2.5%.
	want := []float64{0, 5, 2.5}
	for i, w := range want {
		got := perf.Benchmark.Points[i].ReturnPct
		if got == nil {
			t.Fatalf("point %d has no benchmark return", i)
		}
		if !approxEq(*got, w) {
			t.Fatalf("point %d return = %v, want %v", i, *got, w)
		}
	}
	if !approxEq(perf.Benchmark.CumulativeReturnPct, 2.5) {
		t.Fatalf("benchmark cumulative = %v, want 2.5", perf.Benchmark.CumulativeReturnPct)
	}
	// Portfolio is +21%, index +2.5% -> excess 18.5 points.
	if !approxEq(perf.Benchmark.ExcessReturnPct, perf.CumulativeReturnPct-2.5) {
		t.Fatalf("excess = %v, want %v", perf.Benchmark.ExcessReturnPct, perf.CumulativeReturnPct-2.5)
	}
}

func TestPerformance_BenchmarkUsesLastCloseOnOrBeforePoint(t *testing.T) {
	src := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		// Sunday: the index has no bar, so Friday's close stands in.
		daySnap(day(2026, 3, 8).Add(10*time.Hour), 100, 100),
		daySnap(day(2026, 3, 9).Add(10*time.Hour), 100, 100),
	}}
	bench := &fakeBenchSource{closes: []domain.IndexClose{
		{Date: day(2026, 3, 6), Close: 1000},
		{Date: day(2026, 3, 9), Close: 1100},
	}}
	perf, err := NewPerformanceService(src, bench).Series(context.Background(), testUserID, "p1", "all", "sh000300")
	if err != nil {
		t.Fatalf("Series: %v", err)
	}
	if perf.Benchmark == nil {
		t.Fatal("expected a benchmark series")
	}
	if got := perf.Benchmark.Points[0].ReturnPct; got == nil || !approxEq(*got, 0) {
		t.Fatalf("Sunday point should normalize on Friday's close, got %v", got)
	}
	if got := perf.Benchmark.Points[1].ReturnPct; got == nil || !approxEq(*got, 10) {
		t.Fatalf("second point = %v, want +10%%", got)
	}
}

func TestPerformance_BenchmarkLeavesEarlyPointsBlankAndComparesOverTheSharedWindow(t *testing.T) {
	src := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		daySnap(day(2026, 3, 2).Add(10*time.Hour), 100, 100),
		daySnap(day(2026, 3, 5).Add(10*time.Hour), 110, 110),
		daySnap(day(2026, 3, 6).Add(10*time.Hour), 132, 132),
	}}
	// History starts after the first snapshot: that point has nothing to compare,
	// so both curves must be re-based on the second one.
	bench := &fakeBenchSource{closes: []domain.IndexClose{
		{Date: day(2026, 3, 5), Close: 1000},
		{Date: day(2026, 3, 6), Close: 1100},
	}}
	perf, err := NewPerformanceService(src, bench).Series(context.Background(), testUserID, "p1", "all", "sh000300")
	if err != nil {
		t.Fatalf("Series: %v", err)
	}
	if perf.Benchmark == nil {
		t.Fatal("expected a benchmark series")
	}
	if perf.Benchmark.Points[0].ReturnPct != nil {
		t.Fatal("a point before the index history starts must stay blank, not read as 0%")
	}
	if got := perf.Benchmark.Points[1].ReturnPct; got == nil || !approxEq(*got, 0) {
		t.Fatalf("the first shared point must be the 0%% baseline, got %v", got)
	}
	if got := perf.Benchmark.Points[2].ReturnPct; got == nil || !approxEq(*got, 10) {
		t.Fatalf("last point = %v, want +10%%", got)
	}
	if !approxEq(perf.Benchmark.CumulativeReturnPct, 10) {
		t.Fatalf("benchmark cumulative = %v, want 10", perf.Benchmark.CumulativeReturnPct)
	}
	// The portfolio is +32% overall but only +20% since the shared baseline; the
	// excess must use the shared window, not 32 - 10.
	if !approxEq(perf.Benchmark.ExcessReturnPct, 10) {
		t.Fatalf("excess = %v, want 10 (portfolio +20%% vs index +10%% since the shared start)", perf.Benchmark.ExcessReturnPct)
	}
}

func TestPerformance_BenchmarkExcessStopsAtTheLastIndexClose(t *testing.T) {
	// The daily sweep records today's portfolio value at midday, but the index
	// has no bar for today yet — a real, everyday situation. The excess must
	// compare both sides through the last day the index covers, not the
	// portfolio through today against the index through yesterday.
	src := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		daySnap(day(2026, 3, 2).Add(10*time.Hour), 100, 100),
		daySnap(day(2026, 3, 3).Add(10*time.Hour), 110, 110),
		daySnap(day(2026, 3, 4).Add(10*time.Hour), 220, 220),
	}}
	bench := &fakeBenchSource{closes: []domain.IndexClose{
		{Date: day(2026, 3, 2), Close: 1000},
		{Date: day(2026, 3, 3), Close: 1020},
	}}
	perf, err := NewPerformanceService(src, bench).Series(context.Background(), testUserID, "p1", "all", "sh000300")
	if err != nil {
		t.Fatalf("Series: %v", err)
	}
	if perf.Benchmark == nil {
		t.Fatal("expected a benchmark series")
	}
	if len(perf.Benchmark.Points) != 3 || perf.Benchmark.Points[2].ReturnPct != nil {
		t.Fatalf("today's point has no index close and must stay blank: %+v", perf.Benchmark.Points)
	}
	if !approxEq(perf.Benchmark.CumulativeReturnPct, 2) {
		t.Fatalf("benchmark cumulative = %v, want 2", perf.Benchmark.CumulativeReturnPct)
	}
	// Portfolio is +120% overall but +10% through 3/3, the last day the index
	// covers; excess is 10 - 2, not 120 - 2.
	if !approxEq(perf.Benchmark.ExcessReturnPct, 8) {
		t.Fatalf("excess = %v, want 8", perf.Benchmark.ExcessReturnPct)
	}
}

func TestPerformance_BenchmarkNeedsTwoCoveredObservations(t *testing.T) {
	// Only the first observation has a close, so there is no index move to
	// compare — reporting 0%/0% would read as "the index went nowhere".
	src := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		daySnap(day(2026, 3, 2).Add(10*time.Hour), 100, 100),
		daySnap(day(2026, 3, 3).Add(10*time.Hour), 130, 130),
	}}
	bench := &fakeBenchSource{closes: []domain.IndexClose{{Date: day(2026, 3, 2), Close: 1000}}}
	perf, err := NewPerformanceService(src, bench).Series(context.Background(), testUserID, "p1", "all", "sh000300")
	if err != nil {
		t.Fatalf("Series: %v", err)
	}
	if perf.Benchmark != nil {
		t.Fatalf("expected no benchmark series, got %+v", perf.Benchmark)
	}
	if perf.BenchmarkError == "" {
		t.Fatal("expected an explanation instead of a silent 0%")
	}
}

func TestPerformance_BenchmarkFetchFailureDoesNotFailTheSeries(t *testing.T) {
	src := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		daySnap(day(2026, 3, 2), 100, 100),
		daySnap(day(2026, 3, 3), 110, 110),
	}}
	bench := &fakeBenchSource{err: errors.New("upstream 502")}
	perf, err := NewPerformanceService(src, bench).Series(context.Background(), testUserID, "p1", "all", "sh000300")
	if err != nil {
		t.Fatalf("a failing benchmark must not fail the whole series: %v", err)
	}
	if len(perf.Points) != 2 {
		t.Fatalf("expected the portfolio series intact, got %d points", len(perf.Points))
	}
	if perf.Benchmark != nil {
		t.Fatal("expected no benchmark series")
	}
	if perf.BenchmarkError == "" {
		t.Fatal("expected benchmark_error to say why the comparison is missing")
	}
}

func TestPerformance_BenchmarkSkippedForUnknownOrEmptyCode(t *testing.T) {
	for _, code := range []string{"", "sh999999", "../etc/passwd"} {
		src := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
			daySnap(day(2026, 3, 2), 100, 100),
			daySnap(day(2026, 3, 3), 110, 110),
		}}
		bench := &fakeBenchSource{}
		perf, err := NewPerformanceService(src, bench).Series(context.Background(), testUserID, "p1", "all", code)
		if err != nil {
			t.Fatalf("code %q: %v", code, err)
		}
		if bench.calls != 0 {
			t.Fatalf("code %q reached the upstream provider", code)
		}
		if perf.Benchmark != nil {
			t.Fatalf("code %q produced a benchmark series", code)
		}
	}
}

func TestPerformance_BenchmarkSkippedWithoutEnoughPoints(t *testing.T) {
	src := &fakePerfSource{snaps: []repository.HoldingsSnapshot{daySnap(day(2026, 3, 2), 100, 100)}}
	bench := &fakeBenchSource{}
	perf, err := NewPerformanceService(src, bench).Series(context.Background(), testUserID, "p1", "all", "sh000300")
	if err != nil {
		t.Fatalf("Series: %v", err)
	}
	if bench.calls != 0 {
		t.Fatal("a single-point series has no curve to compare; should not fetch")
	}
	if perf.Benchmark != nil {
		t.Fatal("expected no benchmark series")
	}
}

func TestPerformance_BenchmarkBarsCoverTheSpan(t *testing.T) {
	src := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		daySnap(day(2026, 1, 5), 100, 100),
		daySnap(day(2026, 3, 5), 110, 110),
	}}
	bench := &fakeBenchSource{closes: []domain.IndexClose{{Date: day(2026, 1, 5), Close: 100}, {Date: day(2026, 3, 5), Close: 100}}}
	if _, err := NewPerformanceService(src, bench).Series(context.Background(), testUserID, "p1", "all", "sh000300"); err != nil {
		t.Fatalf("Series: %v", err)
	}
	// 59 calendar days of span; asking for fewer bars than that would truncate
	// the comparison at the front.
	if bench.bars < 59 {
		t.Fatalf("requested %d bars for a 59-day span", bench.bars)
	}
	if bench.bars > maxBenchmarkBars {
		t.Fatalf("requested %d bars, above the cap %d", bench.bars, maxBenchmarkBars)
	}
}

func TestPerformance_BenchmarkNilSourceIsSafe(t *testing.T) {
	src := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		daySnap(day(2026, 3, 2), 100, 100),
		daySnap(day(2026, 3, 3), 110, 110),
	}}
	perf, err := NewPerformanceService(src, nil).Series(context.Background(), testUserID, "p1", "all", "sh000300")
	if err != nil {
		t.Fatalf("Series: %v", err)
	}
	if perf.Benchmark != nil {
		t.Fatal("expected no benchmark series without a provider")
	}
}
