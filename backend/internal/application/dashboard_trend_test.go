package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/infrastructure/repository"
)

type fakeDailyTotals struct {
	rows  []repository.DailyTotal
	err   error
	since int64
	calls int
}

func (f *fakeDailyTotals) DailyTotals(_ context.Context, _ string, sinceUnix int64) ([]repository.DailyTotal, error) {
	f.calls++
	f.since = sinceUnix
	return f.rows, f.err
}

func newDashboardForTrend(t *testing.T, totals DashDailyTotalsReader) *DashboardService {
	t.Helper()
	args := DashboardServiceArgs{
		Portfolios:    &fakeDashPortfolios{},
		Runs:          &fakeDashRuns{},
		Notifications: &fakeDashNotifications{},
		Alerts:        &fakeDashAlerts{},
		Schedules:     &fakeDashSchedules{},
	}
	if totals != nil {
		args.DailyTotals = totals
	}
	return NewDashboardService(args)
}

func TestDashboard_AssetTrendComesFromDailySnapshots(t *testing.T) {
	totals := &fakeDailyTotals{rows: []repository.DailyTotal{
		{TradeDate: "2026-03-02", TotalValue: 1000, PortfolioCount: 1},
		{TradeDate: "2026-03-03", TotalValue: 1100, PortfolioCount: 2},
	}}
	svc := newDashboardForTrend(t, totals)

	ov, err := svc.GetOverview(context.Background(), testUserID)
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if len(ov.AssetTrend) != 2 {
		t.Fatalf("expected 2 trend points, got %+v", ov.AssetTrend)
	}
	if ov.AssetTrend[1].TotalValue != 1100 || ov.AssetTrend[1].PortfolioCount != 2 {
		t.Fatalf("trend point = %+v", ov.AssetTrend[1])
	}
	// Only a bounded window, so the payload does not grow forever.
	if totals.since == 0 {
		t.Fatal("expected a bounded since cutoff, not all history")
	}
	if cutoff := time.Unix(totals.since, 0); time.Since(cutoff) < 30*24*time.Hour {
		t.Fatalf("window is only %s wide; too short to read as a trend", time.Since(cutoff))
	}
}

func TestDashboard_AssetTrendFailureDoesNotFailTheOverview(t *testing.T) {
	svc := newDashboardForTrend(t, &fakeDailyTotals{err: errors.New("db gone")})
	ov, err := svc.GetOverview(context.Background(), testUserID)
	if err != nil {
		t.Fatalf("the trend is one card; it must not take the dashboard down: %v", err)
	}
	if len(ov.AssetTrend) != 0 {
		t.Fatalf("expected no trend, got %+v", ov.AssetTrend)
	}
}

func TestDashboard_AssetTrendIsAnEmptySliceWithoutAProvider(t *testing.T) {
	svc := newDashboardForTrend(t, nil)
	ov, err := svc.GetOverview(context.Background(), testUserID)
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if ov.AssetTrend == nil {
		t.Fatal("expected an empty slice rather than null so the client can map over it")
	}
}
