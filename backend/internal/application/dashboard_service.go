package application

import (
	"context"
	"time"

	"market-backend/internal/domain"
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

type DashboardServiceArgs struct {
	Portfolios    DashPortfolioReader
	Runs          DashRunReader
	Notifications DashNotificationReader
	Alerts        DashAlertReader
	Schedules     DashScheduleReader
	Reports       DashReportReader
}

type DashboardService struct {
	portfolios    DashPortfolioReader
	runs          DashRunReader
	notifications DashNotificationReader
	alerts        DashAlertReader
	schedules     DashScheduleReader
	reports       DashReportReader
}

func NewDashboardService(args DashboardServiceArgs) *DashboardService {
	return &DashboardService{
		portfolios: args.Portfolios, runs: args.Runs, notifications: args.Notifications,
		alerts: args.Alerts, schedules: args.Schedules, reports: args.Reports,
	}
}

type Overview struct {
	PortfolioCount      int                   `json:"portfolio_count"`
	TotalInvested       float64               `json:"total_invested"`
	TotalCash           float64               `json:"total_cash"`
	RecentAnalysisCount int                   `json:"recent_analysis_count"`
	UnreadNotifications int                   `json:"unread_notifications"`
	LatestNotifications []domain.Notification `json:"latest_notifications"`
	ActiveAlertCount    int                   `json:"active_alert_count"`
	RecentAlertEvents   []domain.AlertEvent   `json:"recent_alert_events"`
	UpcomingJobs        []domain.ScheduledJob `json:"upcoming_jobs"`
	RecentReports       []domain.ReportRun    `json:"recent_reports"`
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
