package repository

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newReportRepoForTest(t *testing.T) *ReportRepository {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewReportRepository(conn)
}

func TestReportRepository_TemplateCRUD(t *testing.T) {
	repo := newReportRepoForTest(t)
	ctx := context.Background()
	const userID = "u1"

	id, err := repo.CreateTemplate(ctx, userID, domain.ReportTemplate{
		Name: "Weekly", OutputFormat: domain.ReportFormatXLSX,
		Sections:     []string{"portfolio_overview", "performance"},
		PortfolioIDs: []string{"p1", "p2"}, EmailRecipients: []string{"me@x.com"},
	})
	if err != nil {
		t.Fatalf("CreateTemplate: %v", err)
	}
	got, err := repo.GetTemplate(ctx, userID, id)
	if err != nil {
		t.Fatalf("GetTemplate: %v", err)
	}
	if got.Name != "Weekly" || got.OutputFormat != domain.ReportFormatXLSX {
		t.Fatalf("unexpected: %+v", got)
	}
	if len(got.Sections) != 2 || len(got.PortfolioIDs) != 2 || len(got.EmailRecipients) != 1 {
		t.Fatalf("json fields roundtrip wrong: %+v", got)
	}

	list, _ := repo.ListTemplates(ctx, userID)
	if len(list) != 1 {
		t.Fatalf("ListTemplates expected 1, got %d", len(list))
	}

	got.Name = "Monthly"
	if err := repo.UpdateTemplate(ctx, userID, got); err != nil {
		t.Fatalf("UpdateTemplate: %v", err)
	}
	reloaded, _ := repo.GetTemplate(ctx, userID, id)
	if reloaded.Name != "Monthly" {
		t.Fatalf("update failed: %q", reloaded.Name)
	}

	if err := repo.DeleteTemplate(ctx, userID, id); err != nil {
		t.Fatalf("DeleteTemplate: %v", err)
	}
	if _, err := repo.GetTemplate(ctx, userID, id); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestReportRepository_RunLifecycle(t *testing.T) {
	repo := newReportRepoForTest(t)
	ctx := context.Background()
	const userID = "u1"
	tid, _ := repo.CreateTemplate(ctx, userID, domain.ReportTemplate{Name: "T", OutputFormat: domain.ReportFormatMarkdown, PortfolioIDs: []string{"p1"}})

	runID, err := repo.CreateRun(ctx, tid, "manual")
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}
	running, _ := repo.GetRun(ctx, userID, runID)
	if running.Status != domain.ReportRunRunning || running.TemplateID != tid {
		t.Fatalf("unexpected running run: %+v", running)
	}

	if err := repo.CompleteRun(ctx, runID, "/data/reports/x.md", domain.ReportFormatMarkdown); err != nil {
		t.Fatalf("CompleteRun: %v", err)
	}
	done, _ := repo.GetRun(ctx, userID, runID)
	if done.Status != domain.ReportRunCompleted || done.FilePath != "/data/reports/x.md" || done.CompletedAt == nil {
		t.Fatalf("complete wrong: %+v", done)
	}

	rid2, _ := repo.CreateRun(ctx, tid, "scheduled")
	if err := repo.FailRun(ctx, rid2, "render boom"); err != nil {
		t.Fatalf("FailRun: %v", err)
	}
	failed, _ := repo.GetRun(ctx, userID, rid2)
	if failed.Status != domain.ReportRunFailed || failed.ErrorMessage != "render boom" {
		t.Fatalf("fail wrong: %+v", failed)
	}

	byTpl, _ := repo.ListRunsByTemplate(ctx, userID, tid, 10)
	if len(byTpl) != 2 {
		t.Fatalf("ListRunsByTemplate expected 2, got %d", len(byTpl))
	}
	recent, _ := repo.ListRecentRuns(ctx, userID, 10)
	if len(recent) != 2 {
		t.Fatalf("ListRecentRuns expected 2, got %d", len(recent))
	}
}

func TestReportRepository_CrossUserIsolation(t *testing.T) {
	repo := newReportRepoForTest(t)
	ctx := context.Background()

	tid, err := repo.CreateTemplate(ctx, "userA", domain.ReportTemplate{
		Name: "A's template", OutputFormat: domain.ReportFormatMarkdown, PortfolioIDs: []string{"p1"},
	})
	if err != nil {
		t.Fatalf("CreateTemplate: %v", err)
	}
	// A run hangs off A's template (run_run has no user_id; scoping is via the template join).
	runID, err := repo.CreateRun(ctx, tid, "manual")
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}
	if err := repo.CompleteRun(ctx, runID, "/data/reports/a.md", domain.ReportFormatMarkdown); err != nil {
		t.Fatalf("CompleteRun: %v", err)
	}

	// Template isolation.
	if _, err := repo.GetTemplate(ctx, "userB", tid); err != ErrNotFound {
		t.Fatalf("GetTemplate as userB: expected ErrNotFound, got %v", err)
	}
	if err := repo.UpdateTemplate(ctx, "userB", domain.ReportTemplate{ID: tid, Name: "hijack", OutputFormat: domain.ReportFormatMarkdown}); err != ErrNotFound {
		t.Fatalf("UpdateTemplate as userB: expected ErrNotFound, got %v", err)
	}
	if err := repo.DeleteTemplate(ctx, "userB", tid); err != ErrNotFound {
		t.Fatalf("DeleteTemplate as userB: expected ErrNotFound, got %v", err)
	}
	if list, err := repo.ListTemplates(ctx, "userB"); err != nil || len(list) != 0 {
		t.Fatalf("ListTemplates as userB: expected empty, got %d (err=%v)", len(list), err)
	}

	// Run isolation (enforced via JOIN to the template's user_id).
	if _, err := repo.GetRun(ctx, "userB", runID); err != ErrNotFound {
		t.Fatalf("GetRun as userB: expected ErrNotFound, got %v", err)
	}
	if byTpl, err := repo.ListRunsByTemplate(ctx, "userB", tid, 10); err != nil || len(byTpl) != 0 {
		t.Fatalf("ListRunsByTemplate as userB: expected empty, got %d (err=%v)", len(byTpl), err)
	}
	if recent, err := repo.ListRecentRuns(ctx, "userB", 10); err != nil || len(recent) != 0 {
		t.Fatalf("ListRecentRuns as userB: expected empty, got %d (err=%v)", len(recent), err)
	}

	// userA still owns everything.
	if _, err := repo.GetTemplate(ctx, "userA", tid); err != nil {
		t.Fatalf("GetTemplate as userA: %v", err)
	}
	if _, err := repo.GetRun(ctx, "userA", runID); err != nil {
		t.Fatalf("GetRun as userA: %v", err)
	}
	if recent, err := repo.ListRecentRuns(ctx, "userA", 10); err != nil || len(recent) != 1 {
		t.Fatalf("ListRecentRuns as userA: expected 1, got %d (err=%v)", len(recent), err)
	}
}

func TestReportRepository_DeleteRun(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	repo := NewReportRepository(conn)
	ctx := context.Background()

	tid, err := repo.CreateTemplate(ctx, "u-me", domain.ReportTemplate{
		Name: "周报", OutputFormat: domain.ReportFormatMarkdown, PortfolioIDs: []string{"p1"},
	})
	if err != nil {
		t.Fatalf("CreateTemplate: %v", err)
	}
	runID, err := repo.CreateRun(ctx, tid, "manual")
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}
	if err := repo.CompleteRun(ctx, runID, "/tmp/x.md", domain.ReportFormatMarkdown); err != nil {
		t.Fatalf("CompleteRun: %v", err)
	}

	// Another account cannot delete it (ownership goes through the template).
	if err := repo.DeleteRun(ctx, "u-other", runID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete by another user = %v, want ErrNotFound", err)
	}
	if _, err := repo.GetRun(ctx, "u-me", runID); err != nil {
		t.Fatalf("the run should still be there: %v", err)
	}

	if err := repo.DeleteRun(ctx, "u-me", runID); err != nil {
		t.Fatalf("DeleteRun: %v", err)
	}
	if _, err := repo.GetRun(ctx, "u-me", runID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete GetRun = %v, want ErrNotFound", err)
	}
	if err := repo.DeleteRun(ctx, "u-me", runID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleting twice = %v, want ErrNotFound", err)
	}
}
