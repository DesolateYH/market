package application

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

// dashHealthSchedules is a DashScheduleReader that also reports run outcomes.
type dashHealthSchedules struct {
	jobs      []domain.ScheduledJob
	health    map[string]domain.JobRunHealth
	healthErr error
	calls     int
}

func (f *dashHealthSchedules) ListEnabledByUser(context.Context, string) ([]domain.ScheduledJob, error) {
	return f.jobs, nil
}

func (f *dashHealthSchedules) RecentRunHealthByJob(context.Context, string) (map[string]domain.JobRunHealth, error) {
	f.calls++
	return f.health, f.healthErr
}

func dashboardWithJobHealth(schedules DashScheduleReader) *DashboardService {
	return NewDashboardService(DashboardServiceArgs{
		Portfolios:    &fakeDashPortfolios{},
		Runs:          &fakeDashRuns{},
		Notifications: &fakeDashNotifications{},
		Alerts:        &fakeDashAlerts{},
		Schedules:     schedules,
	})
}

// A schedule that has failed every night for a month is exactly what 需要关注 is for:
// nothing on a page anyone visits routinely would otherwise say so, and the run
// history lives on a detail page nobody opens for a job they believe is fine.
func TestOverviewCarriesEachJobsRunOutcome(t *testing.T) {
	schedules := &dashHealthSchedules{
		jobs: []domain.ScheduledJob{
			{ID: "j1", Name: "每日分析", Enabled: true},
			{ID: "j2", Name: "周报", Enabled: true},
		},
		health: map[string]domain.JobRunHealth{
			"j1": {Status: domain.JobRunStatusFailed, Streak: 12},
		},
	}

	ov, err := dashboardWithJobHealth(schedules).GetOverview(context.Background(), "u1")
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	byID := map[string]domain.ScheduledJob{}
	for _, job := range ov.UpcomingJobs {
		byID[job.ID] = job
	}
	if byID["j1"].LastRunStatus != domain.JobRunStatusFailed || byID["j1"].LastRunStreak != 12 {
		t.Fatalf("j1 = %+v", byID["j1"])
	}
	// A job with no history reported gets no outcome, rather than inheriting one.
	if byID["j2"].LastRunStatus != "" {
		t.Fatalf("j2 = %+v", byID["j2"])
	}
}

// One query for the card, not one per job.
func TestOverviewReadsJobHealthOnce(t *testing.T) {
	schedules := &dashHealthSchedules{jobs: []domain.ScheduledJob{
		{ID: "j1"}, {ID: "j2"}, {ID: "j3"},
	}}

	if _, err := dashboardWithJobHealth(schedules).GetOverview(context.Background(), "u1"); err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if schedules.calls != 1 {
		t.Fatalf("read run health %d times for 3 jobs", schedules.calls)
	}
}

// The whole overview must not fail because one card lost some context.
func TestOverviewSurvivesAFailedJobHealthLookup(t *testing.T) {
	schedules := &dashHealthSchedules{
		jobs:      []domain.ScheduledJob{{ID: "j1", Name: "每日分析", Enabled: true}},
		healthErr: context.DeadlineExceeded,
	}

	ov, err := dashboardWithJobHealth(schedules).GetOverview(context.Background(), "u1")
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if len(ov.UpcomingJobs) != 1 || ov.UpcomingJobs[0].LastRunStatus != "" {
		t.Fatalf("jobs = %+v", ov.UpcomingJobs)
	}
}

// A reader without the query at all (every other fake in this suite) still works.
func TestOverviewWithoutAJobHealthReader(t *testing.T) {
	ov, err := dashboardWithJobHealth(&fakeDashSchedules{}).GetOverview(context.Background(), "u1")
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if ov.UpcomingJobs == nil {
		t.Fatal("upcoming jobs must still serialize as a list")
	}
}
