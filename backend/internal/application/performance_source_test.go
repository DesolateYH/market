package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeDailyValues struct {
	rows  []repository.PortfolioSnapshot
	err   error
	since int64
}

func (f *fakeDailyValues) ListSince(_ context.Context, _, _ string, sinceUnix int64) ([]repository.PortfolioSnapshot, error) {
	f.since = sinceUnix
	return f.rows, f.err
}

func dailyRow(t time.Time, amount, price float64) repository.PortfolioSnapshot {
	return repository.PortfolioSnapshot{
		ObservedAt: t,
		TotalValue: amount,
		Holdings:   []domain.AnalyzedHolding{{Code: "AAPL", Amount: amount, Quote: domain.AssetQuote{Code: "AAPL", Price: price}}},
	}
}

func TestPerformance_PrefersDailySnapshots(t *testing.T) {
	runs := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		snap(1000, "AAPL", 100, 100),
		snap(2000, "AAPL", 500, 500),
	}}
	daily := &fakeDailyValues{rows: []repository.PortfolioSnapshot{
		dailyRow(day(2026, 3, 2), 100, 100),
		dailyRow(day(2026, 3, 3), 110, 110),
		dailyRow(day(2026, 3, 4), 121, 121),
	}}
	svc := NewPerformanceService(runs, nil).WithDailyValues(daily)

	perf, err := svc.Series(context.Background(), testUserID, "p1", "all", "")
	if err != nil {
		t.Fatalf("Series: %v", err)
	}
	if perf.Source != PerfSourceDaily {
		t.Fatalf("source = %q, want %q", perf.Source, PerfSourceDaily)
	}
	if perf.Count != 3 {
		t.Fatalf("expected the 3 daily points, got %d", perf.Count)
	}
	if !approxEq(perf.CumulativeReturnPct, 21) {
		t.Fatalf("cumulative = %v, want 21", perf.CumulativeReturnPct)
	}
}

func TestPerformance_FallsBackToAnalysisRuns(t *testing.T) {
	runs := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		snap(1000, "AAPL", 100, 100),
		snap(2000, "AAPL", 110, 110),
	}}
	for name, daily := range map[string]*fakeDailyValues{
		"no rows":  {},
		"one row":  {rows: []repository.PortfolioSnapshot{dailyRow(day(2026, 3, 2), 100, 100)}},
		"db error": {err: errors.New("db gone")},
	} {
		t.Run(name, func(t *testing.T) {
			svc := NewPerformanceService(runs, nil).WithDailyValues(daily)
			perf, err := svc.Series(context.Background(), testUserID, "p1", "all", "")
			if err != nil {
				t.Fatalf("Series: %v", err)
			}
			if perf.Source != PerfSourceAnalysis {
				t.Fatalf("source = %q, want %q", perf.Source, PerfSourceAnalysis)
			}
			if perf.Count != 2 || !approxEq(perf.CumulativeReturnPct, 10) {
				t.Fatalf("expected the run-based series, got count=%d cum=%v", perf.Count, perf.CumulativeReturnPct)
			}
		})
	}
}

func TestPerformance_DailySnapshotsHonourTheRange(t *testing.T) {
	daily := &fakeDailyValues{rows: []repository.PortfolioSnapshot{
		dailyRow(day(2026, 3, 2), 100, 100),
		dailyRow(day(2026, 3, 3), 110, 110),
	}}
	svc := NewPerformanceService(&fakePerfSource{}, nil).WithDailyValues(daily)
	if _, err := svc.Series(context.Background(), testUserID, "p1", "7d", ""); err != nil {
		t.Fatalf("Series: %v", err)
	}
	if daily.since == 0 {
		t.Fatal("a 7d range must reach the daily source as a since cutoff")
	}
}

func TestPerformance_DrawdownAlertsUseDailySnapshots(t *testing.T) {
	// Runs say the portfolio is at its peak; the daily curve says it is 10% below.
	runs := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		snap(1000, "AAPL", 100, 100),
		snap(2000, "AAPL", 200, 200),
	}}
	daily := &fakeDailyValues{rows: []repository.PortfolioSnapshot{
		dailyRow(day(2026, 3, 2), 100, 100),
		dailyRow(day(2026, 3, 3), 200, 200),
		dailyRow(day(2026, 3, 4), 180, 180),
	}}
	svc := NewPerformanceService(runs, nil).WithDailyValues(daily)

	dd, err := svc.CurrentDrawdownPct(context.Background(), testUserID, "p1")
	if err != nil {
		t.Fatalf("CurrentDrawdownPct: %v", err)
	}
	if !approxEq(dd, 10) {
		t.Fatalf("current drawdown = %v, want 10 from the daily curve", dd)
	}
	max, err := svc.MaxDrawdownPct(context.Background(), testUserID, "p1")
	if err != nil {
		t.Fatalf("MaxDrawdownPct: %v", err)
	}
	if !approxEq(max, 10) {
		t.Fatalf("max drawdown = %v, want 10", max)
	}
}

func TestPerformance_SourceIsAnalysisWithoutADailyProvider(t *testing.T) {
	runs := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		snap(1000, "AAPL", 100, 100),
		snap(2000, "AAPL", 110, 110),
	}}
	perf, err := NewPerformanceService(runs, nil).Series(context.Background(), testUserID, "p1", "all", "")
	if err != nil {
		t.Fatalf("Series: %v", err)
	}
	if perf.Source != PerfSourceAnalysis {
		t.Fatalf("source = %q", perf.Source)
	}
}
