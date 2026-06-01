package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newJobRunRepoForTest(t *testing.T) (*JobRunRepository, *ScheduleRepository) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewJobRunRepository(conn), NewScheduleRepository(conn)
}

func TestJobRunRepository_Lifecycle(t *testing.T) {
	runRepo, schedRepo := newJobRunRepoForTest(t)
	ctx := context.Background()
	jobID, _ := schedRepo.Create(ctx, domain.ScheduledJob{Name: "j", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: true})

	runID, err := runRepo.Create(ctx, jobID)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Complete one
	if err := runRepo.Finish(ctx, runID, domain.JobRunStatusCompleted, "ok: run abc"); err != nil {
		t.Fatalf("Finish: %v", err)
	}

	// Another, failed
	runID2, _ := runRepo.Create(ctx, jobID)
	if err := runRepo.Finish(ctx, runID2, domain.JobRunStatusFailed, "boom"); err != nil {
		t.Fatalf("Finish failed: %v", err)
	}

	runs, err := runRepo.ListByJob(ctx, jobID, 10)
	if err != nil {
		t.Fatalf("ListByJob: %v", err)
	}
	if len(runs) != 2 {
		t.Fatalf("expected 2 runs, got %d", len(runs))
	}
	// newest first
	if runs[0].ID != runID2 || runs[0].Status != domain.JobRunStatusFailed || runs[0].Log != "boom" {
		t.Fatalf("unexpected newest run: %+v", runs[0])
	}
	if runs[0].CompletedAt == nil {
		t.Fatal("expected completed_at set on finished run")
	}
}
