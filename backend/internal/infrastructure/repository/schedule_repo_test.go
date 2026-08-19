package repository

import (
	"context"
	"encoding/json"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newScheduleRepoForTest(t *testing.T) *ScheduleRepository {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewScheduleRepository(conn)
}

// newScheduleRepoWithRuns shares one connection between the two repositories, so a
// run written through one is visible to the other's query.
func newScheduleRepoWithRuns(t *testing.T) (*ScheduleRepository, *JobRunRepository) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewScheduleRepository(conn), NewJobRunRepository(conn)
}

func mustCreateJob(t *testing.T, repo *ScheduleRepository, userID, name string) string {
	t.Helper()
	id, err := repo.Create(context.Background(), domain.ScheduledJob{
		UserID: userID, Name: name, Kind: domain.JobKindRefreshBacktest,
		CronExpr: "0 3 * * *", Payload: json.RawMessage(`{}`), Enabled: true,
	})
	if err != nil {
		t.Fatalf("create job %q: %v", name, err)
	}
	return id
}

func TestScheduleRepository_CRUD(t *testing.T) {
	repo := newScheduleRepoForTest(t)
	ctx := context.Background()
	const userID = "u1"

	id, err := repo.Create(ctx, domain.ScheduledJob{
		UserID:   userID,
		Name:     "daily",
		Kind:     domain.JobKindRunPortfolioAnalysis,
		CronExpr: "0 16 * * *",
		Payload:  json.RawMessage(`{"portfolio_id":"p1"}`),
		Enabled:  true,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := repo.Get(ctx, userID, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "daily" || got.Kind != domain.JobKindRunPortfolioAnalysis || !got.Enabled {
		t.Fatalf("unexpected: %+v", got)
	}
	if got.UserID != userID {
		t.Fatalf("expected user_id %q persisted, got %q", userID, got.UserID)
	}
	if string(got.Payload) != `{"portfolio_id":"p1"}` {
		t.Fatalf("payload mismatch: %s", got.Payload)
	}

	list, err := repo.List(ctx, userID)
	if err != nil || len(list) != 1 {
		t.Fatalf("List: %v len=%d", err, len(list))
	}

	got.Name = "daily v2"
	got.CronExpr = "0 9 * * 1"
	if err := repo.Update(ctx, userID, got); err != nil {
		t.Fatalf("Update: %v", err)
	}
	reloaded, _ := repo.Get(ctx, userID, id)
	if reloaded.Name != "daily v2" || reloaded.CronExpr != "0 9 * * 1" {
		t.Fatalf("update wrong: %+v", reloaded)
	}

	if err := repo.SetEnabled(ctx, userID, id, false); err != nil {
		t.Fatalf("SetEnabled: %v", err)
	}
	reloaded, _ = repo.Get(ctx, userID, id)
	if reloaded.Enabled {
		t.Fatal("expected disabled")
	}

	if err := repo.MarkRan(ctx, id, 1717200000, 1717203600); err != nil {
		t.Fatalf("MarkRan: %v", err)
	}
	reloaded, _ = repo.Get(ctx, userID, id)
	if reloaded.LastRunAt == nil || reloaded.NextRunAt == nil {
		t.Fatalf("expected last/next run set: %+v", reloaded)
	}

	if err := repo.Delete(ctx, userID, id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.Get(ctx, userID, id); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestScheduleRepository_LoadAllEnabled(t *testing.T) {
	repo := newScheduleRepoForTest(t)
	ctx := context.Background()
	_, _ = repo.Create(ctx, domain.ScheduledJob{UserID: "u1", Name: "on", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: true})
	_, _ = repo.Create(ctx, domain.ScheduledJob{UserID: "u1", Name: "off", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: false})

	enabled, err := repo.LoadAllEnabled(ctx)
	if err != nil {
		t.Fatalf("LoadAllEnabled: %v", err)
	}
	if len(enabled) != 1 || enabled[0].Name != "on" {
		t.Fatalf("expected only the enabled job, got %+v", enabled)
	}
}

func TestScheduleRepository_CrossUserIsolation(t *testing.T) {
	repo := newScheduleRepoForTest(t)
	ctx := context.Background()

	id, err := repo.Create(ctx, domain.ScheduledJob{
		UserID:   "userA",
		Name:     "A's job",
		Kind:     domain.JobKindRunPortfolioAnalysis,
		CronExpr: "0 16 * * *",
		Payload:  json.RawMessage(`{"portfolio_id":"p1"}`),
		Enabled:  true,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// userB cannot Get userA's job.
	if _, err := repo.Get(ctx, "userB", id); err != ErrNotFound {
		t.Fatalf("Get as userB: expected ErrNotFound, got %v", err)
	}
	// userB cannot Update it.
	if err := repo.Update(ctx, "userB", domain.ScheduledJob{ID: id, Name: "hijack", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *"}); err != ErrNotFound {
		t.Fatalf("Update as userB: expected ErrNotFound, got %v", err)
	}
	// userB cannot SetEnabled.
	if err := repo.SetEnabled(ctx, "userB", id, false); err != ErrNotFound {
		t.Fatalf("SetEnabled as userB: expected ErrNotFound, got %v", err)
	}
	// userB cannot Delete it.
	if err := repo.Delete(ctx, "userB", id); err != ErrNotFound {
		t.Fatalf("Delete as userB: expected ErrNotFound, got %v", err)
	}
	// userB's List is empty.
	listB, err := repo.List(ctx, "userB")
	if err != nil {
		t.Fatalf("List as userB: %v", err)
	}
	if len(listB) != 0 {
		t.Fatalf("expected empty list for userB, got %d", len(listB))
	}
	// userB's enabled-by-user list is empty.
	enB, err := repo.ListEnabledByUser(ctx, "userB")
	if err != nil {
		t.Fatalf("ListEnabledByUser as userB: %v", err)
	}
	if len(enB) != 0 {
		t.Fatalf("expected empty enabled list for userB, got %d", len(enB))
	}

	// userA still owns the job, unmutated.
	got, err := repo.Get(ctx, "userA", id)
	if err != nil {
		t.Fatalf("Get as userA: %v", err)
	}
	if got.Name != "A's job" || !got.Enabled {
		t.Fatalf("userA's job was mutated: %+v", got)
	}
}

// A job that has failed every night for a month reads exactly like a healthy one in
// a list that shows only the last run's timestamp.
func TestScheduleRepository_RecentRunHealthByJob(t *testing.T) {
	repo, runs := newScheduleRepoWithRuns(t)
	ctx := context.Background()
	jobID := mustCreateJob(t, repo, "u1", "每日分析")

	// Three failures in a row, newest last as they are written.
	for i := 0; i < 3; i++ {
		runID, err := runs.Create(ctx, jobID)
		if err != nil {
			t.Fatalf("create run: %v", err)
		}
		if err := runs.Finish(ctx, runID, domain.JobRunStatusFailed, "boom"); err != nil {
			t.Fatalf("finish: %v", err)
		}
	}

	health, err := repo.RecentRunHealthByJob(ctx, "u1")
	if err != nil {
		t.Fatalf("RecentRunHealthByJob: %v", err)
	}
	got := health[jobID]
	if got.Status != domain.JobRunStatusFailed {
		t.Fatalf("status = %q", got.Status)
	}
	if got.Streak != 3 {
		t.Fatalf("streak = %d, want 3", got.Streak)
	}
}

// The streak is a prefix, not a total: a job that failed twice last week and has
// worked since is working.
func TestScheduleRepository_RunHealthStreakStopsAtTheFirstDifferentOutcome(t *testing.T) {
	repo, runs := newScheduleRepoWithRuns(t)
	ctx := context.Background()
	jobID := mustCreateJob(t, repo, "u1", "每日分析")

	finish := func(status domain.JobRunStatus) {
		runID, _ := runs.Create(ctx, jobID)
		if err := runs.Finish(ctx, runID, status, ""); err != nil {
			t.Fatalf("finish: %v", err)
		}
	}
	finish(domain.JobRunStatusFailed)
	finish(domain.JobRunStatusFailed)
	finish(domain.JobRunStatusCompleted)

	health, _ := repo.RecentRunHealthByJob(ctx, "u1")
	got := health[jobID]
	if got.Status != domain.JobRunStatusCompleted || got.Streak != 1 {
		t.Fatalf("health = %+v, want one completed run", got)
	}
}

// A run still in flight is not an outcome; counting it would make every job look
// like it is doing whatever 'running' means.
func TestScheduleRepository_RunHealthIgnoresAnInFlightRun(t *testing.T) {
	repo, runs := newScheduleRepoWithRuns(t)
	ctx := context.Background()
	jobID := mustCreateJob(t, repo, "u1", "每日分析")

	runID, _ := runs.Create(ctx, jobID)
	_ = runs.Finish(ctx, runID, domain.JobRunStatusCompleted, "")
	if _, err := runs.Create(ctx, jobID); err != nil { // left running
		t.Fatalf("create run: %v", err)
	}

	health, _ := repo.RecentRunHealthByJob(ctx, "u1")
	got := health[jobID]
	if got.Status != domain.JobRunStatusCompleted || got.Streak != 1 {
		t.Fatalf("health = %+v; the in-flight run should not count", got)
	}
}

// A job that has never run has no outcome, which the list already reports as
// 尚未运行 and must not be given a status.
func TestScheduleRepository_RunHealthOmitsANeverRunJob(t *testing.T) {
	repo, _ := newScheduleRepoWithRuns(t)
	ctx := context.Background()
	jobID := mustCreateJob(t, repo, "u1", "新建的")

	health, err := repo.RecentRunHealthByJob(ctx, "u1")
	if err != nil {
		t.Fatalf("RecentRunHealthByJob: %v", err)
	}
	if _, present := health[jobID]; present {
		t.Fatalf("a never-run job appeared: %+v", health)
	}
}

// Another account's job history must not appear in this one's page.
func TestScheduleRepository_RunHealthIsScopedToTheOwner(t *testing.T) {
	repo, runs := newScheduleRepoWithRuns(t)
	ctx := context.Background()
	jobID := mustCreateJob(t, repo, "userA", "别人的任务")
	runID, _ := runs.Create(ctx, jobID)
	_ = runs.Finish(ctx, runID, domain.JobRunStatusFailed, "boom")

	health, err := repo.RecentRunHealthByJob(ctx, "userB")
	if err != nil {
		t.Fatalf("RecentRunHealthByJob: %v", err)
	}
	if len(health) != 0 {
		t.Fatalf("another account's run history leaked: %+v", health)
	}
}

// The scan is capped, so a long-broken job reports the cap rather than the true
// total — the application layer reads that as "at least this many".
func TestScheduleRepository_RunHealthCapsTheStreak(t *testing.T) {
	repo, runs := newScheduleRepoWithRuns(t)
	ctx := context.Background()
	jobID := mustCreateJob(t, repo, "u1", "长期失败")

	for i := 0; i < runHealthScan+5; i++ {
		runID, _ := runs.Create(ctx, jobID)
		_ = runs.Finish(ctx, runID, domain.JobRunStatusFailed, "")
	}

	health, _ := repo.RecentRunHealthByJob(ctx, "u1")
	if got := health[jobID].Streak; got != runHealthScan {
		t.Fatalf("streak = %d, want the scan cap %d", got, runHealthScan)
	}
}
