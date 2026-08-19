package repository

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newRunRepoForTest(t *testing.T) (*AnalysisRunRepository, *PortfolioRepository) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewAnalysisRunRepository(conn), NewPortfolioRepository(conn)
}

func TestAnalysisRunRepository_Lifecycle(t *testing.T) {
	runRepo, pRepo := newRunRepoForTest(t)
	ctx := context.Background()
	const userID = "u1"
	pid, _ := pRepo.Create(ctx, userID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})

	runID, err := runRepo.Create(ctx, userID, pid, domain.TriggeredByManual)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	running, err := runRepo.Get(ctx, userID, runID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if running.Status != domain.RunStatusRunning {
		t.Fatalf("expected running, got %q", running.Status)
	}
	if running.PortfolioID != pid {
		t.Fatalf("portfolio id mismatch")
	}

	// Complete with a result
	result := domain.AnalysisRun{
		Summary:       domain.PortfolioSummary{TotalAmount: 100, HoldingsCount: 1},
		Holdings:      []domain.AnalyzedHolding{{Code: "AAPL", Amount: 100, Allocation: 1.0}},
		Report:        "# Report",
		Warnings:      []string{"w1"},
		SourceResults: []domain.SourceResult{},
		DataSources:   []string{"eastmoney"},
	}
	if err := runRepo.Complete(ctx, runID, result); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	done, _ := runRepo.Get(ctx, userID, runID)
	if done.Status != domain.RunStatusCompleted {
		t.Fatalf("expected completed, got %q", done.Status)
	}
	if done.Report != "# Report" || len(done.Warnings) != 1 || done.Summary.TotalAmount != 100 {
		t.Fatalf("result not persisted: %+v", done)
	}
	if done.CompletedAt == nil {
		t.Fatal("expected completed_at set")
	}

	// List projection
	summaries, err := runRepo.ListByPortfolio(ctx, userID, pid, 10)
	if err != nil {
		t.Fatalf("ListByPortfolio: %v", err)
	}
	if len(summaries) != 1 {
		t.Fatalf("expected 1 summary, got %d", len(summaries))
	}
	if summaries[0].WarningsCount != 1 || summaries[0].HoldingsCount != 1 {
		t.Fatalf("summary counts wrong: %+v", summaries[0])
	}

	// Fail path on a second run
	runID2, _ := runRepo.Create(ctx, userID, pid, domain.TriggeredByScheduled)
	if err := runRepo.Fail(ctx, runID2, "boom"); err != nil {
		t.Fatalf("Fail: %v", err)
	}
	failed, _ := runRepo.Get(ctx, userID, runID2)
	if failed.Status != domain.RunStatusFailed || failed.ErrorMessage != "boom" {
		t.Fatalf("fail not persisted: %+v", failed)
	}

	if err := runRepo.Delete(ctx, userID, runID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := runRepo.Get(ctx, userID, runID); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestCreateQuickRunWithoutPortfolio(t *testing.T) {
	runRepo, _ := newRunRepoForTest(t)
	ctx := context.Background()
	const userID = "u1"

	id, err := runRepo.CreateQuick(ctx, userID, domain.TriggeredByManual)
	if err != nil {
		t.Fatalf("CreateQuick: %v", err)
	}

	running, err := runRepo.Get(ctx, userID, id)
	if err != nil {
		t.Fatalf("Get after CreateQuick: %v", err)
	}
	if running.Status != domain.RunStatusRunning {
		t.Fatalf("expected running, got %q", running.Status)
	}
	if running.PortfolioID != "" {
		t.Fatalf("PortfolioID = %q, want empty", running.PortfolioID)
	}

	if err := runRepo.Complete(ctx, id, domain.AnalysisRun{Report: "hi"}); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	run, err := runRepo.Get(ctx, userID, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if run.PortfolioID != "" {
		t.Fatalf("PortfolioID = %q, want empty", run.PortfolioID)
	}
	if run.Report != "hi" {
		t.Fatalf("Report = %q", run.Report)
	}
}

func TestAnalysisRunRepository_ListCompletedHoldings(t *testing.T) {
	runRepo, pRepo := newRunRepoForTest(t)
	ctx := context.Background()
	const userID = "u1"
	pid, _ := pRepo.Create(ctx, userID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})

	// One running (excluded), two completed.
	r1, _ := runRepo.Create(ctx, userID, pid, domain.TriggeredByManual)
	_ = runRepo.Complete(ctx, r1, domain.AnalysisRun{
		Holdings: []domain.AnalyzedHolding{{Code: "AAPL", Amount: 100, Quote: domain.AssetQuote{Code: "AAPL", Price: 100}}},
	})
	r2, _ := runRepo.Create(ctx, userID, pid, domain.TriggeredByScheduled)
	_ = runRepo.Complete(ctx, r2, domain.AnalysisRun{
		Holdings: []domain.AnalyzedHolding{{Code: "AAPL", Amount: 100, Quote: domain.AssetQuote{Code: "AAPL", Price: 110}}},
	})
	rRunning, _ := runRepo.Create(ctx, userID, pid, domain.TriggeredByManual) // stays running
	_ = rRunning

	snaps, err := runRepo.ListCompletedHoldings(ctx, userID, pid, 0)
	if err != nil {
		t.Fatalf("ListCompletedHoldings: %v", err)
	}
	if len(snaps) != 2 {
		t.Fatalf("expected 2 completed snapshots, got %d", len(snaps))
	}
	// ascending by started_at; both have one AAPL holding
	if len(snaps[0].Holdings) != 1 || snaps[0].Holdings[0].Code != "AAPL" {
		t.Fatalf("snapshot 0 holdings wrong: %+v", snaps[0].Holdings)
	}
	if snaps[0].StartedAt.After(snaps[1].StartedAt) {
		t.Fatal("expected ascending started_at order")
	}
}

func TestAnalysisRunRepository_GetLatestCompleted(t *testing.T) {
	runRepo, pRepo := newRunRepoForTest(t)
	ctx := context.Background()
	const userID = "u1"
	pid, _ := pRepo.Create(ctx, userID, domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 1}}})

	if _, ok, err := runRepo.GetLatestCompleted(ctx, userID, pid); err != nil || ok {
		t.Fatalf("expected no completed run yet, ok=%v err=%v", ok, err)
	}

	r1, _ := runRepo.Create(ctx, userID, pid, domain.TriggeredByManual)
	_ = runRepo.Complete(ctx, r1, domain.AnalysisRun{Report: "# first"})
	r2, _ := runRepo.Create(ctx, userID, pid, domain.TriggeredByManual)
	_ = runRepo.Complete(ctx, r2, domain.AnalysisRun{Report: "# second"})
	_, _ = runRepo.Create(ctx, userID, pid, domain.TriggeredByManual) // running, excluded

	latest, ok, err := runRepo.GetLatestCompleted(ctx, userID, pid)
	if err != nil || !ok {
		t.Fatalf("expected a completed run, ok=%v err=%v", ok, err)
	}
	if latest.Report != "# second" {
		t.Fatalf("expected latest completed = second, got %q", latest.Report)
	}
}

func TestAnalysisRunRepository_ListQuick(t *testing.T) {
	runRepo, pRepo := newRunRepoForTest(t)
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, "u1", domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	if _, err := runRepo.Create(ctx, "u1", pid, domain.TriggeredByManual); err != nil {
		t.Fatalf("Create: %v", err)
	}
	quickID, err := runRepo.CreateQuick(ctx, "u1", domain.TriggeredByManual)
	if err != nil {
		t.Fatalf("CreateQuick: %v", err)
	}
	if err := runRepo.Complete(ctx, quickID, domain.AnalysisRun{
		Holdings: []domain.AnalyzedHolding{{Code: "AAPL", Amount: 100}}, Report: "# quick",
	}); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if _, err := runRepo.CreateQuick(ctx, "u2", domain.TriggeredByManual); err != nil {
		t.Fatalf("CreateQuick for u2: %v", err)
	}

	got, err := runRepo.ListQuick(ctx, "u1", 10)
	if err != nil {
		t.Fatalf("ListQuick: %v", err)
	}
	// Only u1's portfolio-less run: the portfolio run and u2's run are excluded.
	if len(got) != 1 || got[0].ID != quickID {
		t.Fatalf("expected only u1's quick run, got %+v", got)
	}
	if got[0].Status != domain.RunStatusCompleted || got[0].HoldingsCount != 1 {
		t.Fatalf("summary not filled in: %+v", got[0])
	}
	if got[0].PortfolioID != "" {
		t.Fatalf("expected an empty portfolio id, got %q", got[0].PortfolioID)
	}
}

func TestAnalysisRunRepository_CountSince(t *testing.T) {
	runRepo, pRepo := newRunRepoForTest(t)
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, "u1", domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})
	if _, err := runRepo.Create(ctx, "u1", pid, domain.TriggeredByManual); err != nil {
		t.Fatalf("Create: %v", err)
	}
	// A portfolio-less quick analysis still counts as an analysis for the user.
	if _, err := runRepo.CreateQuick(ctx, "u1", domain.TriggeredByManual); err != nil {
		t.Fatalf("CreateQuick: %v", err)
	}
	otherPid, _ := pRepo.Create(ctx, "u2", domain.Portfolio{Name: "Q", Holdings: []domain.Holding{{Code: "TSM", Amount: 50}}})
	if _, err := runRepo.Create(ctx, "u2", otherPid, domain.TriggeredByManual); err != nil {
		t.Fatalf("Create for u2: %v", err)
	}

	now := time.Now().Unix()
	n, err := runRepo.CountSince(ctx, "u1", now-3600)
	if err != nil {
		t.Fatalf("CountSince: %v", err)
	}
	if n != 2 {
		t.Fatalf("expected 2 runs for u1, got %d", n)
	}
	// Nothing started after "now"; the window is respected.
	future, err := runRepo.CountSince(ctx, "u1", now+3600)
	if err != nil {
		t.Fatalf("CountSince future: %v", err)
	}
	if future != 0 {
		t.Fatalf("expected 0 runs in the future window, got %d", future)
	}
}

func TestAnalysisRunRepository_CrossUserIsolation(t *testing.T) {
	runRepo, pRepo := newRunRepoForTest(t)
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, "userA", domain.Portfolio{Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}})

	runID, err := runRepo.Create(ctx, "userA", pid, domain.TriggeredByManual)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := runRepo.Complete(ctx, runID, domain.AnalysisRun{Report: "# A"}); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	// userB cannot Get userA's run.
	if _, err := runRepo.Get(ctx, "userB", runID); err != ErrNotFound {
		t.Fatalf("Get as userB: expected ErrNotFound, got %v", err)
	}
	// userB cannot Delete it.
	if err := runRepo.Delete(ctx, "userB", runID); err != ErrNotFound {
		t.Fatalf("Delete as userB: expected ErrNotFound, got %v", err)
	}
	// userB sees no runs for the portfolio.
	summaries, err := runRepo.ListByPortfolio(ctx, "userB", pid, 10)
	if err != nil {
		t.Fatalf("ListByPortfolio as userB: %v", err)
	}
	if len(summaries) != 0 {
		t.Fatalf("expected empty summaries for userB, got %d", len(summaries))
	}
	// userB has no latest completed.
	if _, ok, err := runRepo.GetLatestCompleted(ctx, "userB", pid); err != nil || ok {
		t.Fatalf("GetLatestCompleted as userB: expected none, ok=%v err=%v", ok, err)
	}
	// userB has no completed holdings snapshots.
	snaps, err := runRepo.ListCompletedHoldings(ctx, "userB", pid, 0)
	if err != nil {
		t.Fatalf("ListCompletedHoldings as userB: %v", err)
	}
	if len(snaps) != 0 {
		t.Fatalf("expected empty snapshots for userB, got %d", len(snaps))
	}

	// userA still sees the run.
	if _, err := runRepo.Get(ctx, "userA", runID); err != nil {
		t.Fatalf("Get as userA: %v", err)
	}
}

// A list of runs that says only "3 个持仓" gives no way back to the one you want.
func TestRunSummaryNamesTheFirstFewHoldings(t *testing.T) {
	labels := holdingLabels([]domain.AnalyzedHolding{
		{Code: "110022", Quote: domain.AssetQuote{Name: "易方达消费"}},
		{Code: "600519", Quote: domain.AssetQuote{Name: "贵州茅台"}},
	})
	if len(labels) != 2 || labels[0] != "易方达消费" || labels[1] != "贵州茅台" {
		t.Fatalf("labels = %+v", labels)
	}
}

// A holding whose name never arrived is still recognisable by its code; a blank
// would be a gap in the middle of the line.
func TestRunSummaryFallsBackToTheCode(t *testing.T) {
	labels := holdingLabels([]domain.AnalyzedHolding{{Code: "005827"}})
	if len(labels) != 1 || labels[0] != "005827" {
		t.Fatalf("labels = %+v", labels)
	}
}

// Capped so the line stays beside the date; HoldingsCount already carries the rest.
func TestRunSummaryCapsTheLabels(t *testing.T) {
	var holdings []domain.AnalyzedHolding
	for i := 0; i < 12; i++ {
		holdings = append(holdings, domain.AnalyzedHolding{Code: "code"})
	}
	if got := len(holdingLabels(holdings)); got != summaryLabelCap {
		t.Fatalf("labels = %d, want the cap %d", got, summaryLabelCap)
	}
}

func TestRunSummaryHasNoLabelsForAnEmptyRun(t *testing.T) {
	if labels := holdingLabels(nil); labels != nil {
		t.Fatalf("labels = %+v, want nil so the key is omitted", labels)
	}
}
