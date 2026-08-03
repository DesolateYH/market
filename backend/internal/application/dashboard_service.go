package application

import (
	"context"
	"log"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type DashPortfolioReader interface {
	List(ctx context.Context, userID string) ([]domain.Portfolio, error)
}
type DashRunReader interface {
	CountSince(ctx context.Context, userID string, sinceUnix int64) (int, error)
}
type DashNotificationReader interface {
	UnreadCount(ctx context.Context, userID string) (int, error)
	List(ctx context.Context, userID string, unreadOnly bool, limit int) ([]domain.Notification, error)
}
type DashAlertReader interface {
	ListRules(ctx context.Context, userID string) ([]domain.AlertRule, error)
	ListEvents(ctx context.Context, userID, severity string, limit int) ([]domain.AlertEvent, error)
}
type DashScheduleReader interface {
	ListEnabledByUser(ctx context.Context, userID string) ([]domain.ScheduledJob, error)
}

type DashReportReader interface {
	ListRecentRuns(ctx context.Context, userID string, limit int) ([]domain.ReportRun, error)
}

// DashDailyTotalsReader sums the account's portfolio values per trading day
// (repository.PortfolioSnapshotRepository).
type DashDailyTotalsReader interface {
	DailyTotals(ctx context.Context, userID string, sinceUnix int64) ([]repository.DailyTotal, error)
}

type DashboardServiceArgs struct {
	Portfolios    DashPortfolioReader
	Runs          DashRunReader
	Notifications DashNotificationReader
	Alerts        DashAlertReader
	Schedules     DashScheduleReader
	Reports       DashReportReader
	DailyTotals   DashDailyTotalsReader
}

type DashboardService struct {
	portfolios    DashPortfolioReader
	runs          DashRunReader
	notifications DashNotificationReader
	alerts        DashAlertReader
	schedules     DashScheduleReader
	reports       DashReportReader
	dailyTotals   DashDailyTotalsReader
}

func NewDashboardService(args DashboardServiceArgs) *DashboardService {
	return &DashboardService{
		portfolios: args.Portfolios, runs: args.Runs, notifications: args.Notifications,
		alerts: args.Alerts, schedules: args.Schedules, reports: args.Reports,
		dailyTotals: args.DailyTotals,
	}
}

// assetTrendDays is how far back the dashboard trend reaches. Long enough to
// read as a trend, short enough that the overview payload stays small.
const assetTrendDays = 90

type Overview struct {
	PortfolioCount int     `json:"portfolio_count"`
	TotalInvested  float64 `json:"total_invested"`
	TotalCash      float64 `json:"total_cash"`
	// TotalCost and TotalGain cover only the holdings that carry a cost basis
	// — cost is optional, so a book can be partly costed. Pairing every gain
	// with its own cost keeps TotalGain/TotalCost an honest return; zero cost
	// means "nothing to compute a return from", not "0%".
	TotalCost           float64               `json:"total_cost"`
	TotalGain           float64               `json:"total_gain"`
	RecentAnalysisCount int                   `json:"recent_analysis_count"`
	UnreadNotifications int                   `json:"unread_notifications"`
	LatestNotifications []domain.Notification `json:"latest_notifications"`
	ActiveAlertCount    int                   `json:"active_alert_count"`
	RecentAlertEvents   []domain.AlertEvent   `json:"recent_alert_events"`
	UpcomingJobs        []domain.ScheduledJob `json:"upcoming_jobs"`
	RecentReports       []domain.ReportRun    `json:"recent_reports"`
	// AssetTrend is total value per trading day across all the account's
	// portfolios, from the daily snapshots.
	AssetTrend []repository.DailyTotal `json:"asset_trend"`
}

func (s *DashboardService) GetOverview(ctx context.Context, userID string) (Overview, error) {
	var ov Overview

	portfolios, err := s.portfolios.List(ctx, userID)
	if err != nil {
		return ov, err
	}
	ov.PortfolioCount = len(portfolios)
	for _, p := range portfolios {
		ov.TotalCash += p.CashAmount
		for _, h := range p.Holdings {
			ov.TotalInvested += h.Amount
			if h.CostAmount > 0 {
				ov.TotalCost += h.CostAmount
				ov.TotalGain += h.HoldingGain
			}
		}
	}

	// Counted user-wide (quick analyses included), not per portfolio, so the
	// overview costs the same whether there is one portfolio or fifty.
	weekAgo := time.Now().Add(-7 * 24 * time.Hour)
	recentRuns, err := s.runs.CountSince(ctx, userID, weekAgo.Unix())
	if err != nil {
		return ov, err
	}
	ov.RecentAnalysisCount = recentRuns

	// Already ordered newest-first and limited by the repository.
	events, err := s.alerts.ListEvents(ctx, userID, "", 5)
	if err != nil {
		return ov, err
	}
	ov.RecentAlertEvents = events

	unread, err := s.notifications.UnreadCount(ctx, userID)
	if err != nil {
		return ov, err
	}
	ov.UnreadNotifications = unread
	latest, err := s.notifications.List(ctx, userID, false, 3)
	if err != nil {
		return ov, err
	}
	ov.LatestNotifications = latest

	rules, err := s.alerts.ListRules(ctx, userID)
	if err != nil {
		return ov, err
	}
	for _, r := range rules {
		if r.Enabled {
			ov.ActiveAlertCount++
		}
	}

	jobs, err := s.schedules.ListEnabledByUser(ctx, userID)
	if err != nil {
		return ov, err
	}
	ov.UpcomingJobs = jobs

	if s.reports != nil {
		reports, err := s.reports.ListRecentRuns(ctx, userID, 5)
		if err != nil {
			return ov, err
		}
		ov.RecentReports = reports
	}
	if ov.RecentReports == nil {
		ov.RecentReports = []domain.ReportRun{}
	}

	// One card among many: a failure here logs and leaves the trend empty rather
	// than taking the whole dashboard down.
	if s.dailyTotals != nil {
		since := time.Now().Add(-assetTrendDays * 24 * time.Hour).Unix()
		trend, err := s.dailyTotals.DailyTotals(ctx, userID, since)
		if err != nil {
			log.Printf("dashboard: asset trend for %s: %v", userID, err)
		} else {
			ov.AssetTrend = trend
		}
	}
	if ov.AssetTrend == nil {
		ov.AssetTrend = []repository.DailyTotal{}
	}

	if ov.LatestNotifications == nil {
		ov.LatestNotifications = []domain.Notification{}
	}
	if ov.RecentAlertEvents == nil {
		ov.RecentAlertEvents = []domain.AlertEvent{}
	}
	if ov.UpcomingJobs == nil {
		ov.UpcomingJobs = []domain.ScheduledJob{}
	}
	return ov, nil
}
