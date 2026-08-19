package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func dashboardWithRules(portfolios []domain.Portfolio, rules []domain.AlertRule) *DashboardService {
	return NewDashboardService(DashboardServiceArgs{
		Portfolios:    &fakeDashPortfolios{items: portfolios},
		Runs:          &fakeDashRuns{},
		Notifications: &fakeDashNotifications{},
		Alerts:        &fakeDashAlerts{rules: rules},
		Schedules:     &fakeDashSchedules{},
	})
}

func archivedBook(id string) domain.Portfolio {
	at := time.Unix(1700000000, 0).UTC()
	return domain.Portfolio{ID: id, Name: id, ArchivedAt: &at}
}

// An alert rule on an archived book cannot fire, and nothing on the dashboard said
// so — you had to go and read the alerts page to find out that a stop-loss you set
// up months ago had quietly stopped watching.
func TestDashboardCountsAlertsThatCanNoLongerFire(t *testing.T) {
	svc := dashboardWithRules(
		[]domain.Portfolio{{ID: "live", Name: "在用"}, archivedBook("done")},
		[]domain.AlertRule{
			{ID: "a1", PortfolioID: "live", Enabled: true},
			{ID: "a2", PortfolioID: "done", Enabled: true},
			// Already off by the user's own hand: not a surprise, not worth flagging.
			{ID: "a3", PortfolioID: "done", Enabled: false},
		},
	)

	ov, err := svc.GetOverview(context.Background(), "u1")
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if ov.DeadAlertCount != 1 {
		t.Fatalf("dead alerts = %d, want 1", ov.DeadAlertCount)
	}
	// The active count keeps meaning "rules the user has switched on", so the two
	// figures do not have to be reconciled against each other.
	if ov.ActiveAlertCount != 2 {
		t.Fatalf("active alerts = %d, want 2", ov.ActiveAlertCount)
	}
}

func TestDashboardCountsNoDeadAlertsWhenEveryBookIsLive(t *testing.T) {
	svc := dashboardWithRules(
		[]domain.Portfolio{{ID: "live", Name: "在用"}},
		[]domain.AlertRule{{ID: "a1", PortfolioID: "live", Enabled: true}},
	)

	ov, _ := svc.GetOverview(context.Background(), "u1")
	if ov.DeadAlertCount != 0 {
		t.Fatalf("dead alerts = %d for a live book", ov.DeadAlertCount)
	}
}

// A rule pointing at a book that is not in the list at all is a different problem
// (a deleted portfolio leaves its schedules, not its rules) and must not be
// counted as archived — the dashboard would then blame archiving for it.
func TestDashboardDoesNotCallAMissingBookArchived(t *testing.T) {
	svc := dashboardWithRules(
		[]domain.Portfolio{{ID: "live", Name: "在用"}},
		[]domain.AlertRule{{ID: "a1", PortfolioID: "gone", Enabled: true}},
	)

	ov, _ := svc.GetOverview(context.Background(), "u1")
	if ov.DeadAlertCount != 0 {
		t.Fatalf("dead alerts = %d; an unknown book is not an archived one", ov.DeadAlertCount)
	}
}
