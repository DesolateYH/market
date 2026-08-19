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

// report_run and job_run carry a 'running' state too, and were missed. A report
// render killed by a restart spun on the report list forever showing 生成中, with
// the row offering only 删除 — the exact failure this sweep was written to fix.
func TestSweepOrphanRunsCoversReportAndJobRuns(t *testing.T) {
	runs, _, _ := newSweepTestDB(t)
	ctx := context.Background()

	if _, err := runs.db.ExecContext(ctx,
		`INSERT INTO report_template (id, user_id, name, sections_json, output_format, created_at, updated_at)
		 VALUES ('t1', 'u1', '月报', '[]', 'md', 1, 1)`); err != nil {
		t.Fatalf("insert template: %v", err)
	}
	if _, err := runs.db.ExecContext(ctx,
		`INSERT INTO report_run (id, template_id, triggered_by, status, generated_at, output_format)
		 VALUES ('rr1', 't1', 'manual', 'running', 1, 'md')`); err != nil {
		t.Fatalf("insert report run: %v", err)
	}
	if _, err := runs.db.ExecContext(ctx,
		`INSERT INTO scheduled_job (id, user_id, name, kind, cron_expr, payload_json, enabled, created_at, updated_at)
		 VALUES ('j1', 'u1', '每日分析', 'run_portfolio_analysis', '0 9 * * *', '{}', 1, 1, 1)`); err != nil {
		t.Fatalf("insert job: %v", err)
	}
	if _, err := runs.db.ExecContext(ctx,
		`INSERT INTO job_run (id, job_id, started_at, status) VALUES ('jr1', 'j1', 1, 'running')`); err != nil {
		t.Fatalf("insert job run: %v", err)
	}

	swept, err := SweepOrphanRuns(ctx, runs.db)
	if err != nil {
		t.Fatalf("SweepOrphanRuns: %v", err)
	}
	if swept != 2 {
		t.Fatalf("swept %d, want both the report run and the job run", swept)
	}

	var report struct {
		Status string `db:"status"`
		Err    string `db:"error_message"`
	}
	if err := runs.db.GetContext(ctx, &report,
		`SELECT status, error_message FROM report_run WHERE id = 'rr1'`); err != nil {
		t.Fatalf("select report run: %v", err)
	}
	if report.Status != "failed" {
		t.Fatalf("report run status = %q", report.Status)
	}
	if report.Err == "" {
		t.Fatal("a failure with no reason is a row nobody can act on")
	}

	// job_run has no error_message column — it keeps its reason in `log`, so the
	// sweep cannot use one uniform UPDATE for every table.
	var job struct {
		Status string `db:"status"`
		Log    string `db:"log"`
	}
	if err := runs.db.GetContext(ctx, &job, `SELECT status, log FROM job_run WHERE id = 'jr1'`); err != nil {
		t.Fatalf("select job run: %v", err)
	}
	if job.Status != "failed" {
		t.Fatalf("job run status = %q", job.Status)
	}
	if job.Log == "" {
		t.Fatal("the job run's log must say why it is failed")
	}
}

// The sweep is only correct because every table that can hold 'running' is in it.
// Missing one is invisible until a restart lands mid-run, months later, so the
// list is checked against the schema rather than trusted.
func TestSweepOrphanRunsCoversEveryTableWithARunningState(t *testing.T) {
	runs, _, _ := newSweepTestDB(t)
	ctx := context.Background()

	// Every table whose schema comments a 'running' status, per the migrations.
	wantTables := map[string]bool{
		"analysis_run": true, "recommendation_run": true,
		"industry_recommendation_run": true, "report_run": true, "job_run": true,
	}
	covered := map[string]bool{}
	for _, target := range runTables {
		covered[target.table] = true
	}
	for table := range wantTables {
		if !covered[table] {
			t.Errorf("%s can hold a 'running' row and is not swept — a restart mid-run "+
				"leaves it spinning on the page forever", table)
		}
	}
	for table := range covered {
		if !wantTables[table] {
			t.Errorf("%s is swept but is not in the known list; if it is a new run table, "+
				"add it here so the next one is noticed too", table)
		}
	}
	// And the sweep must actually run against each of them.
	if _, err := SweepOrphanRuns(ctx, runs.db); err != nil {
		t.Fatalf("SweepOrphanRuns: %v", err)
	}
}
