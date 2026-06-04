package repository

import (
	"context"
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

	id, err := repo.CreateTemplate(ctx, domain.ReportTemplate{
		Name: "Weekly", OutputFormat: domain.ReportFormatXLSX,
		Sections: []string{"portfolio_overview", "performance"},
		PortfolioIDs: []string{"p1", "p2"}, EmailRecipients: []string{"me@x.com"},
	})
	if err != nil {
		t.Fatalf("CreateTemplate: %v", err)
	}
	got, err := repo.GetTemplate(ctx, id)
	if err != nil {
		t.Fatalf("GetTemplate: %v", err)
	}
	if got.Name != "Weekly" || got.OutputFormat != domain.ReportFormatXLSX {
		t.Fatalf("unexpected: %+v", got)
	}
	if len(got.Sections) != 2 || len(got.PortfolioIDs) != 2 || len(got.EmailRecipients) != 1 {
		t.Fatalf("json fields roundtrip wrong: %+v", got)
	}

	list, _ := repo.ListTemplates(ctx)
	if len(list) != 1 {
		t.Fatalf("ListTemplates expected 1, got %d", len(list))
	}

	got.Name = "Monthly"
	if err := repo.UpdateTemplate(ctx, got); err != nil {
		t.Fatalf("UpdateTemplate: %v", err)
	}
	reloaded, _ := repo.GetTemplate(ctx, id)
	if reloaded.Name != "Monthly" {
		t.Fatalf("update failed: %q", reloaded.Name)
	}

	if err := repo.DeleteTemplate(ctx, id); err != nil {
		t.Fatalf("DeleteTemplate: %v", err)
	}
	if _, err := repo.GetTemplate(ctx, id); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestReportRepository_RunLifecycle(t *testing.T) {
	repo := newReportRepoForTest(t)
	ctx := context.Background()
	tid, _ := repo.CreateTemplate(ctx, domain.ReportTemplate{Name: "T", OutputFormat: domain.ReportFormatMarkdown, PortfolioIDs: []string{"p1"}})

	runID, err := repo.CreateRun(ctx, tid, "manual")
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}
	running, _ := repo.GetRun(ctx, runID)
	if running.Status != domain.ReportRunRunning || running.TemplateID != tid {
		t.Fatalf("unexpected running run: %+v", running)
	}

	if err := repo.CompleteRun(ctx, runID, "/data/reports/x.md", domain.ReportFormatMarkdown); err != nil {
		t.Fatalf("CompleteRun: %v", err)
	}
	done, _ := repo.GetRun(ctx, runID)
	if done.Status != domain.ReportRunCompleted || done.FilePath != "/data/reports/x.md" || done.CompletedAt == nil {
		t.Fatalf("complete wrong: %+v", done)
	}

	rid2, _ := repo.CreateRun(ctx, tid, "scheduled")
	if err := repo.FailRun(ctx, rid2, "render boom"); err != nil {
		t.Fatalf("FailRun: %v", err)
	}
	failed, _ := repo.GetRun(ctx, rid2)
	if failed.Status != domain.ReportRunFailed || failed.ErrorMessage != "render boom" {
		t.Fatalf("fail wrong: %+v", failed)
	}

	byTpl, _ := repo.ListRunsByTemplate(ctx, tid, 10)
	if len(byTpl) != 2 {
		t.Fatalf("ListRunsByTemplate expected 2, got %d", len(byTpl))
	}
	recent, _ := repo.ListRecentRuns(ctx, 10)
	if len(recent) != 2 {
		t.Fatalf("ListRecentRuns expected 2, got %d", len(recent))
	}
}
