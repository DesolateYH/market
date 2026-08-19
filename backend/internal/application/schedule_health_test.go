package application

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

// healthSchedules is a ScheduleRepo that also reports recent run outcomes.
type healthSchedules struct {
	ScheduleRepo
	jobs      []domain.ScheduledJob
	health    map[string]domain.JobRunHealth
	healthErr error
	calls     int
}

func (f *healthSchedules) List(context.Context, string) ([]domain.ScheduledJob, error) {
	return f.jobs, nil
}

func (f *healthSchedules) RecentRunHealthByJob(context.Context, string) (map[string]domain.JobRunHealth, error) {
	f.calls++
	return f.health, f.healthErr
}

func healthService(store *healthSchedules) *ScheduleService {
	return NewScheduleService(ScheduleServiceArgs{Schedules: store})
}

// A job that has failed every night for a month read exactly like a healthy one:
// "上次运行 <昨天 03:00>". The list carried a timestamp and no outcome.
func TestListReportsTheLastRunOutcome(t *testing.T) {
	store := &healthSchedules{
		jobs: []domain.ScheduledJob{{ID: "j1", Name: "每日分析", Enabled: true}},
		health: map[string]domain.JobRunHealth{
			"j1": {Status: domain.JobRunStatusFailed, Streak: 12},
		},
	}

	jobs, err := healthService(store).List(context.Background(), "u1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if jobs[0].LastRunStatus != domain.JobRunStatusFailed {
		t.Fatalf("status = %q", jobs[0].LastRunStatus)
	}
	// The streak is what turns "failed once, whatever" into "this has been broken
	// for two weeks".
	if jobs[0].LastRunStreak != 12 {
		t.Fatalf("streak = %d, want 12", jobs[0].LastRunStreak)
	}
}

// A job that keeps skipping is not broken and not working: its target is archived.
// Reporting it as failed would send someone hunting for a bug that is not there.
func TestListDistinguishesSkippedFromFailed(t *testing.T) {
	store := &healthSchedules{
		jobs: []domain.ScheduledJob{{ID: "j1", Name: "归档账上的分析", Enabled: true}},
		health: map[string]domain.JobRunHealth{
			"j1": {Status: domain.JobRunStatusSkipped, Streak: 30},
		},
	}

	jobs, _ := healthService(store).List(context.Background(), "u1")
	if jobs[0].LastRunStatus != domain.JobRunStatusSkipped {
		t.Fatalf("status = %q", jobs[0].LastRunStatus)
	}
}

// A job that has never run has no outcome, which is different from one that ran and
// failed — the list already says 尚未运行 and must not gain a status.
func TestListLeavesANeverRunJobWithoutAStatus(t *testing.T) {
	store := &healthSchedules{
		jobs:   []domain.ScheduledJob{{ID: "j1", Name: "新建的", Enabled: true}},
		health: map[string]domain.JobRunHealth{},
	}

	jobs, _ := healthService(store).List(context.Background(), "u1")
	if jobs[0].LastRunStatus != "" || jobs[0].LastRunStreak != 0 {
		t.Fatalf("a never-run job was given an outcome: %+v", jobs[0])
	}
}

// One query for the page, not one per job.
func TestListReadsRunHealthOnce(t *testing.T) {
	store := &healthSchedules{jobs: []domain.ScheduledJob{
		{ID: "j1"}, {ID: "j2"}, {ID: "j3"},
	}}

	if _, err := healthService(store).List(context.Background(), "u1"); err != nil {
		t.Fatalf("List: %v", err)
	}
	if store.calls != 1 {
		t.Fatalf("read run health %d times for 3 jobs", store.calls)
	}
}

// The outcome is context on a page whose job is to list the schedules. A failed
// lookup leaves them on screen without it rather than blanking the page.
func TestListSurvivesAFailedHealthLookup(t *testing.T) {
	store := &healthSchedules{
		jobs:      []domain.ScheduledJob{{ID: "j1", Name: "每日分析"}},
		healthErr: context.DeadlineExceeded,
	}

	jobs, err := healthService(store).List(context.Background(), "u1")
	if err != nil {
		t.Fatalf("a failed health lookup must not fail the list: %v", err)
	}
	if len(jobs) != 1 || jobs[0].LastRunStatus != "" {
		t.Fatalf("jobs = %+v", jobs)
	}
}

// A store without the query at all still lists jobs.
func TestListWithoutAHealthReader(t *testing.T) {
	svc := NewScheduleService(ScheduleServiceArgs{Schedules: &plainSchedules{
		jobs: []domain.ScheduledJob{{ID: "j1", Name: "每日分析"}},
	}})

	jobs, err := svc.List(context.Background(), "u1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(jobs) != 1 || jobs[0].LastRunStatus != "" {
		t.Fatalf("jobs = %+v", jobs)
	}
}

// plainSchedules is a store with no health query, standing in for the narrow fakes
// across the rest of the suite.
type plainSchedules struct {
	ScheduleRepo
	jobs []domain.ScheduledJob
}

func (f *plainSchedules) List(context.Context, string) ([]domain.ScheduledJob, error) {
	return f.jobs, nil
}
