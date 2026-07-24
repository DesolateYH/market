package application

import (
	"context"
	"sort"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type DashPortfolioReader interface {
	List(ctx context.Context, userID string) ([]domain.Portfolio, error)
}
type DashRunReader interface {
	ListByPortfolio(ctx context.Context, userID, portfolioID string, limit int) ([]repository.RunSummary, error)
}
type DashNotificationReader interface {
	UnreadCount(ctx context.Context, userID string) (int, error)
	List(ctx context.Context, userID string, unreadOnly bool, limit int) ([]domain.Notification, error)
}
type DashAlertReader interface {
	ListRules(ctx context.Context, userID string) ([]domain.AlertRule, error)
	ListEventsByPortfolio(ctx context.Context, userID, portfolioID string, limit int) ([]domain.AlertEvent, error)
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
	weekAgo := time.Now().Add(-7 * 24 * time.Hour)
	for _, p := range portfolios {
		ov.TotalCash += p.CashAmount
		for _, h := range p.Holdings {
			ov.TotalInvested += h.Amount
		}
		runs, err := s.runs.ListByPortfolio(ctx, userID, p.ID, 100)
		if err != nil {
			return ov, err
		}
		for _, r := range runs {
			if r.StartedAt.After(weekAgo) {
				ov.RecentAnalysisCount++
			}
		}
		events, err := s.alerts.ListEventsByPortfolio(ctx, userID, p.ID, 5)
		if err != nil {
			return ov, err
		}
		ov.RecentAlertEvents = append(ov.RecentAlertEvents, events...)
	}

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

	// Events are collected per portfolio; sort by fired time across portfolios
	// before keeping the 5 most recent overall.
	sort.SliceStable(ov.RecentAlertEvents, func(i, j int) bool {
		return ov.RecentAlertEvents[i].FiredAt.After(ov.RecentAlertEvents[j].FiredAt)
	})
	if len(ov.RecentAlertEvents) > 5 {
		ov.RecentAlertEvents = ov.RecentAlertEvents[:5]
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
