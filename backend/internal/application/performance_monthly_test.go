package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/infrastructure/repository"
)

func monthlyOf(t *testing.T, rows ...repository.PortfolioSnapshot) []MonthlyReturn {
	t.Helper()
	svc := NewPerformanceService(&fakePerfSource{}, nil).WithDailyValues(&fakeDailyValues{rows: rows})
	perf, err := svc.Series(context.Background(), testUserID, "p1", "all", "")
	if err != nil {
		t.Fatalf("Series: %v", err)
	}
	return perf.MonthlyReturns
}

func TestPerformance_MonthlyReturnsChainWithinEachMonth(t *testing.T) {
	got := monthlyOf(t,
		dailyRow(day(2026, 1, 30), 100, 100),
		dailyRow(day(2026, 2, 10), 110, 110),
		dailyRow(day(2026, 2, 27), 121, 121),
		dailyRow(day(2026, 3, 31), 121, 121),
	)
	if len(got) != 3 {
		t.Fatalf("expected one entry per month with data, got %d: %+v", len(got), got)
	}
	// January holds only the baseline observation: no move yet.
	if got[0].Month != "2026-01" || !approxEq(got[0].ReturnPct, 0) {
		t.Fatalf("january = %+v", got[0])
	}
	// February: 100 -> 121 within the month = +21%.
	if got[1].Month != "2026-02" || !approxEq(got[1].ReturnPct, 21) {
		t.Fatalf("february = %+v", got[1])
	}
	// March flat.
	if got[2].Month != "2026-03" || !approxEq(got[2].ReturnPct, 0) {
		t.Fatalf("march = %+v", got[2])
	}
}

func TestPerformance_MonthlyReturnsIgnoreContributions(t *testing.T) {
	// The position doubles in size at the same price: a top-up, not a gain.
	got := monthlyOf(t,
		dailyRow(day(2026, 1, 30), 100, 100),
		dailyRow(day(2026, 2, 10), 200, 100),
		dailyRow(day(2026, 2, 27), 220, 110),
	)
	if len(got) != 2 {
		t.Fatalf("expected 2 months, got %+v", got)
	}
	if !approxEq(got[1].ReturnPct, 10) {
		t.Fatalf("february = %v, want 10 (the price move only)", got[1].ReturnPct)
	}
}

func TestPerformance_MonthlyReturnsUseShanghaiMonthBoundaries(t *testing.T) {
	// 2026-01-31 20:00 UTC is already February in Shanghai; bucketing on UTC
	// would file it under January.
	got := monthlyOf(t,
		dailyRow(day(2026, 1, 20), 100, 100),
		dailyRow(time.Date(2026, 1, 31, 20, 0, 0, 0, time.UTC), 110, 110),
	)
	if len(got) != 2 || got[1].Month != "2026-02" {
		t.Fatalf("expected the last point in 2026-02, got %+v", got)
	}
}

func TestPerformance_MonthlyReturnsCarryAcrossAGapMonth(t *testing.T) {
	// Nothing recorded in February; March's return must be measured from
	// January's last point, not treated as a fresh baseline.
	got := monthlyOf(t,
		dailyRow(day(2026, 1, 30), 100, 100),
		dailyRow(day(2026, 3, 5), 130, 130),
	)
	if len(got) != 2 {
		t.Fatalf("expected 2 months (no empty February row), got %+v", got)
	}
	if got[1].Month != "2026-03" || !approxEq(got[1].ReturnPct, 30) {
		t.Fatalf("march = %+v, want +30%%", got[1])
	}
}

func TestPerformance_MonthlyReturnsAreEmptyWithoutASeries(t *testing.T) {
	if got := monthlyOf(t); len(got) != 0 {
		t.Fatalf("expected no monthly rows, got %+v", got)
	}
	perf, err := NewPerformanceService(&fakePerfSource{}, nil).Series(context.Background(), testUserID, "p1", "all", "")
	if err != nil {
		t.Fatalf("Series: %v", err)
	}
	if perf.MonthlyReturns == nil {
		t.Fatal("expected an empty slice rather than null, so the client can map over it")
	}
}
