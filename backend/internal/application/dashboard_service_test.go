package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeDashPortfolios struct{ items []domain.Portfolio }

func (f *fakeDashPortfolios) List(_ context.Context, _ string) ([]domain.Portfolio, error) {
	return f.items, nil
}

type fakeDashRuns struct {
	summaries   []repository.RunSummary
	portfolioID string // if non-empty, only return summaries for this portfolio
}

func (f *fakeDashRuns) ListByPortfolio(_ context.Context, _ string, portfolioID string, _ int) ([]repository.RunSummary, error) {
	if f.portfolioID != "" && portfolioID != f.portfolioID {
		return nil, nil
	}
	return f.summaries, nil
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
	rules  []domain.AlertRule
	events []domain.AlertEvent
}

func (f *fakeDashAlerts) ListRules(_ context.Context, _ string) ([]domain.AlertRule, error) {
	return f.rules, nil
}
func (f *fakeDashAlerts) ListEventsByPortfolio(_ context.Context, _ string, _ string, _ int) ([]domain.AlertEvent, error) {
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
	now := time.Now()
	svc := NewDashboardService(DashboardServiceArgs{
		Portfolios: &fakeDashPortfolios{items: []domain.Portfolio{
			{ID: "p1", Name: "A", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}, {Code: "MSFT", Amount: 200}}},
			{ID: "p2", Name: "B", Holdings: []domain.Holding{{Code: "TSLA", Amount: 50}}},
		}},
		Runs: &fakeDashRuns{
			portfolioID: "p1", // only p1 has runs
			summaries: []repository.RunSummary{
				{ID: "r1", StartedAt: now.Add(-1 * time.Hour)},
				{ID: "r2", StartedAt: now.Add(-200 * time.Hour)}, // older than 7d
			},
		},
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
