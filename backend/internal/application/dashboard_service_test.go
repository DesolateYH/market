package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type fakeDashPortfolios struct{ items []domain.Portfolio }

func (f *fakeDashPortfolios) List(_ context.Context, _ string) ([]domain.Portfolio, error) {
	return f.items, nil
}

type fakeDashRuns struct {
	count  int
	calls  int
	since  int64
	failed error
}

func (f *fakeDashRuns) CountSince(_ context.Context, _ string, sinceUnix int64) (int, error) {
	f.calls++
	f.since = sinceUnix
	return f.count, f.failed
}

type fakeDashNotifications struct {
	unread int
	latest []domain.Notification
}

func (f *fakeDashNotifications) UnreadCount(_ context.Context, _ string) (int, error) {
	return f.unread, nil
}
func (f *fakeDashNotifications) List(_ context.Context, _ string, _ bool, _ int) ([]domain.Notification, error) {
	return f.latest, nil
}

type fakeDashAlerts struct {
	rules      []domain.AlertRule
	events     []domain.AlertEvent
	eventCalls int
	eventLimit int
}

func (f *fakeDashAlerts) ListRules(_ context.Context, _ string) ([]domain.AlertRule, error) {
	return f.rules, nil
}
func (f *fakeDashAlerts) ListEvents(_ context.Context, _ string, _ string, limit int) ([]domain.AlertEvent, error) {
	f.eventCalls++
	f.eventLimit = limit
	return f.events, nil
}

type fakeDashSchedules struct{ jobs []domain.ScheduledJob }

func (f *fakeDashSchedules) ListEnabledByUser(_ context.Context, _ string) ([]domain.ScheduledJob, error) {
	return f.jobs, nil
}

type fakeDashReports struct{ runs []domain.ReportRun }

func (f *fakeDashReports) ListRecentRuns(_ context.Context, _ string, _ int) ([]domain.ReportRun, error) {
	return f.runs, nil
}

func TestDashboard_GetOverview(t *testing.T) {
	svc := NewDashboardService(DashboardServiceArgs{
		Portfolios: &fakeDashPortfolios{items: []domain.Portfolio{
			{ID: "p1", Name: "A", CashAmount: 300, Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}, {Code: "MSFT", Amount: 200}}},
			{ID: "p2", Name: "B", CashAmount: 100, Holdings: []domain.Holding{{Code: "TSLA", Amount: 50}}},
		}},
		Runs:          &fakeDashRuns{count: 1},
		Notifications: &fakeDashNotifications{unread: 3, latest: []domain.Notification{{ID: "n1", Title: "hi"}}},
		Alerts: &fakeDashAlerts{
			rules:  []domain.AlertRule{{ID: "a1", Enabled: true}, {ID: "a2", Enabled: false}},
			events: []domain.AlertEvent{{ID: "e1", Message: "fired"}},
		},
		Schedules: &fakeDashSchedules{jobs: []domain.ScheduledJob{{ID: "s1", Name: "daily", Enabled: true}}},
		Reports:   &fakeDashReports{runs: []domain.ReportRun{{ID: "rr1", Status: domain.ReportRunCompleted}}},
	})

	ov, err := svc.GetOverview(context.Background(), testUserID)
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if ov.PortfolioCount != 2 {
		t.Fatalf("expected 2 portfolios, got %d", ov.PortfolioCount)
	}
	if ov.TotalInvested != 350 {
		t.Fatalf("expected total invested 350, got %v", ov.TotalInvested)
	}
	if ov.TotalCash != 400 {
		t.Fatalf("expected total cash 400, got %v", ov.TotalCash)
	}
	if ov.RecentAnalysisCount != 1 {
		t.Fatalf("expected 1 recent (7d) analysis, got %d", ov.RecentAnalysisCount)
	}
	if ov.UnreadNotifications != 3 || len(ov.LatestNotifications) != 1 {
		t.Fatalf("notifications wrong: %+v", ov)
	}
	if ov.ActiveAlertCount != 1 {
		t.Fatalf("expected 1 active alert, got %d", ov.ActiveAlertCount)
	}
	if len(ov.UpcomingJobs) != 1 {
		t.Fatalf("expected 1 upcoming job, got %d", len(ov.UpcomingJobs))
	}
	if len(ov.RecentReports) != 1 {
		t.Fatalf("expected 1 recent report, got %d", len(ov.RecentReports))
	}
}

// A book where only some rows carry a cost basis is normal — cost is optional
// on a holding, and screenshot imports often recover the market value but not
// the cost. The cumulative return has to pair each gain with its own cost, so
// a cost-less row must stay out of BOTH sums: counting its gain against the
// costed rows' cost inflates the return, and counting its market value as cost
// deflates it.
func TestDashboard_CumulativeGainOnlyCountsHoldingsThatCarryACost(t *testing.T) {
	svc := NewDashboardService(DashboardServiceArgs{
		Portfolios: &fakeDashPortfolios{items: []domain.Portfolio{{
			ID: "p1", Name: "A", CashAmount: 100,
			Holdings: []domain.Holding{
				{Code: "AAPL", Amount: 150, CostAmount: 100, HoldingGain: 50},
				{Code: "MSFT", Amount: 90, CostAmount: 100, HoldingGain: -10},
				// No cost recorded: contributes market value only.
				{Code: "TSLA", Amount: 200},
			},
		}}},
		Runs:          &fakeDashRuns{},
		Notifications: &fakeDashNotifications{},
		Alerts:        &fakeDashAlerts{},
		Schedules:     &fakeDashSchedules{},
	})

	ov, err := svc.GetOverview(context.Background(), testUserID)
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if ov.TotalInvested != 440 {
		t.Fatalf("expected market value 440 (all rows), got %v", ov.TotalInvested)
	}
	if ov.TotalCost != 200 {
		t.Fatalf("expected cost 200 (costed rows only), got %v", ov.TotalCost)
	}
	if ov.TotalGain != 40 {
		t.Fatalf("expected gain 40 (costed rows only), got %v", ov.TotalGain)
	}
}

// With no cost anywhere, the dashboard must be able to tell "no cumulative
// return to show" apart from "a return of exactly 0%" — so cost stays at zero
// rather than falling back to market value.
func TestDashboard_LeavesCostAtZeroWhenNoHoldingCarriesOne(t *testing.T) {
	svc := NewDashboardService(DashboardServiceArgs{
		Portfolios: &fakeDashPortfolios{items: []domain.Portfolio{{
			ID: "p1", Holdings: []domain.Holding{{Code: "AAPL", Amount: 500}},
		}}},
		Runs:          &fakeDashRuns{},
		Notifications: &fakeDashNotifications{},
		Alerts:        &fakeDashAlerts{},
		Schedules:     &fakeDashSchedules{},
	})

	ov, err := svc.GetOverview(context.Background(), testUserID)
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if ov.TotalCost != 0 || ov.TotalGain != 0 {
		t.Fatalf("expected no cost/gain, got cost=%v gain=%v", ov.TotalCost, ov.TotalGain)
	}
}

func TestDashboard_ReadsRunsAndEventsOncePerOverview(t *testing.T) {
	// The counters must not scale with the number of portfolios: the runs count
	// and the recent-event page are each a single user-scoped query.
	now := time.Now()
	runs := &fakeDashRuns{count: 7}
	alerts := &fakeDashAlerts{events: []domain.AlertEvent{
		{ID: "e-newest", FiredAt: now.Add(-1 * time.Hour)},
		{ID: "e-older", FiredAt: now.Add(-6 * time.Hour)},
	}}
	svc := NewDashboardService(DashboardServiceArgs{
		Portfolios: &fakeDashPortfolios{items: []domain.Portfolio{
			{ID: "p1"}, {ID: "p2"}, {ID: "p3"},
		}},
		Runs:          runs,
		Notifications: &fakeDashNotifications{},
		Alerts:        alerts,
		Schedules:     &fakeDashSchedules{},
	})

	ov, err := svc.GetOverview(context.Background(), testUserID)
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if runs.calls != 1 || alerts.eventCalls != 1 {
		t.Fatalf("expected one query each, got runs=%d events=%d", runs.calls, alerts.eventCalls)
	}
	if alerts.eventLimit != 5 {
		t.Fatalf("expected the 5 most recent events, asked for %d", alerts.eventLimit)
	}
	if ov.RecentAnalysisCount != 7 {
		t.Fatalf("expected the repository count, got %d", ov.RecentAnalysisCount)
	}
	// The window is the last 7 days.
	if delta := now.Add(-7*24*time.Hour).Unix() - runs.since; delta < -5 || delta > 5 {
		t.Fatalf("expected a 7-day window, got since=%d", runs.since)
	}
	if len(ov.RecentAlertEvents) != 2 || ov.RecentAlertEvents[0].ID != "e-newest" {
		t.Fatalf("events not passed through in repository order: %+v", ov.RecentAlertEvents)
	}
}
