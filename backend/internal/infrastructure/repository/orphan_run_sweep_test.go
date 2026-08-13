package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newSweepTestDB(t *testing.T) (*AnalysisRunRepository, *PortfolioRepository, *RecommendationRepository) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewAnalysisRunRepository(conn), NewPortfolioRepository(conn), NewRecommendationRepository(conn)
}

// Nothing can still be running across a restart: runs are executed by in-process
// workers, so a 'running' row at boot is a row whose owner is gone.
func TestSweepOrphanRunsFailsEveryRunLeftRunning(t *testing.T) {
	runs, portfolios, recs := newSweepTestDB(t)
	ctx := context.Background()

	pid, err := portfolios.Create(ctx, "u1", domain.Portfolio{
		Name: "P", Holdings: []domain.Holding{{Code: "110022", Amount: 100}},
	})
	if err != nil {
		t.Fatalf("create portfolio: %v", err)
	}
	runID, err := runs.Create(ctx, "u1", pid, domain.TriggeredByManual)
	if err != nil {
		t.Fatalf("create analysis run: %v", err)
	}
	recID, err := recs.Create(ctx, "u1", pid, domain.TriggeredByManual)
	if err != nil {
		t.Fatalf("create recommendation run: %v", err)
	}

	swept, err := SweepOrphanRuns(ctx, runs.db)
	if err != nil {
		t.Fatalf("SweepOrphanRuns: %v", err)
	}
	if swept != 2 {
		t.Fatalf("期望清扫 2 条，得到 %d", swept)
	}

	run, err := runs.Get(ctx, "u1", runID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if run.Status != domain.RunStatusFailed {
		t.Fatalf("分析运行应被标为失败，得到 %q", run.Status)
	}
	// The reason names the restart instead of guessing: whatever killed the run
	// took its error with it, and inventing one would be worse than saying so.
	if run.ErrorMessage == "" {
		t.Fatal("必须写明为什么它是失败的，否则界面上是一条没有原因的失败")
	}

	rec, err := recs.Get(ctx, "u1", recID)
	if err != nil {
		t.Fatalf("Get recommendation: %v", err)
	}
	if rec.Status != domain.RecommendationRunFailed {
		t.Fatalf("调仓建议应被标为失败，得到 %q", rec.Status)
	}
}

func TestSweepOrphanRunsLeavesFinishedRunsAlone(t *testing.T) {
	runs, portfolios, _ := newSweepTestDB(t)
	ctx := context.Background()

	pid, _ := portfolios.Create(ctx, "u1", domain.Portfolio{
		Name: "P", Holdings: []domain.Holding{{Code: "110022", Amount: 100}},
	})
	runID, _ := runs.Create(ctx, "u1", pid, domain.TriggeredByManual)
	if err := runs.Complete(ctx, runID, domain.AnalysisRun{Report: "# 报告"}); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	if _, err := SweepOrphanRuns(ctx, runs.db); err != nil {
		t.Fatalf("SweepOrphanRuns: %v", err)
	}

	run, _ := runs.Get(ctx, "u1", runID)
	if run.Status != domain.RunStatusCompleted {
		t.Fatalf("已完成的运行不应被改动，得到 %q", run.Status)
	}
	if run.Report != "# 报告" {
		t.Fatalf("已完成运行的报告被动了: %q", run.Report)
	}
}

func TestSweepOrphanRunsIsIdempotent(t *testing.T) {
	runs, portfolios, _ := newSweepTestDB(t)
	ctx := context.Background()

	pid, _ := portfolios.Create(ctx, "u1", domain.Portfolio{
		Name: "P", Holdings: []domain.Holding{{Code: "110022", Amount: 100}},
	})
	if _, err := runs.Create(ctx, "u1", pid, domain.TriggeredByManual); err != nil {
		t.Fatalf("create: %v", err)
	}

	first, _ := SweepOrphanRuns(ctx, runs.db)
	second, err := SweepOrphanRuns(ctx, runs.db)
	if err != nil {
		t.Fatalf("第二次清扫失败: %v", err)
	}
	if first != 1 || second != 0 {
		t.Fatalf("重复启动不应反复改写，得到 first=%d second=%d", first, second)
	}
}

func TestSweepOrphanRunsOnAnEmptyDatabase(t *testing.T) {
	runs, _, _ := newSweepTestDB(t)

	swept, err := SweepOrphanRuns(context.Background(), runs.db)
	if err != nil {
		t.Fatalf("空库不应报错: %v", err)
	}
	if swept != 0 {
		t.Fatalf("期望 0，得到 %d", swept)
	}
}
