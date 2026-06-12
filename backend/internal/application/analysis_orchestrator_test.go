package application

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
)

// --- fakes ---

type fakeRunRepo struct {
	created   []string
	completed map[string]domain.AnalysisRun
	failed    map[string]string
	counter   int
	runs      map[string]domain.AnalysisRun
}

func newFakeRunRepo() *fakeRunRepo {
	return &fakeRunRepo{completed: map[string]domain.AnalysisRun{}, failed: map[string]string{}, runs: map[string]domain.AnalysisRun{}}
}
func (f *fakeRunRepo) Create(_ context.Context, portfolioID string, trigger domain.TriggeredBy) (string, error) {
	f.counter++
	id := "r" + string(rune('0'+f.counter))
	f.created = append(f.created, id)
	f.runs[id] = domain.AnalysisRun{ID: id, PortfolioID: portfolioID, TriggeredBy: trigger, Status: domain.RunStatusRunning}
	return id, nil
}
func (f *fakeRunRepo) Complete(_ context.Context, id string, result domain.AnalysisRun) error {
	result.ID = id
	result.Status = domain.RunStatusCompleted
	f.completed[id] = result
	f.runs[id] = result
	return nil
}
func (f *fakeRunRepo) Fail(_ context.Context, id, msg string) error {
	f.failed[id] = msg
	r := f.runs[id]
	r.Status = domain.RunStatusFailed
	r.ErrorMessage = msg
	f.runs[id] = r
	return nil
}

type fakeMarketCache struct {
	puts int
}

func (f *fakeMarketCache) Put(_ context.Context, _ domain.AssetQuote, _ int64) error {
	f.puts++
	return nil
}

type fakeAnalyzer struct {
	result domain.PortfolioAnalysis
	err    error
	gotCmd AnalyzePortfolioCommand
}

func (f *fakeAnalyzer) AnalyzePortfolio(_ context.Context, cmd AnalyzePortfolioCommand) (domain.PortfolioAnalysis, error) {
	f.gotCmd = cmd
	return f.result, f.err
}

type fakeConfigSource struct {
	ai  domain.AIConfig
	src domain.SourceConfig
}

func (f *fakeConfigSource) GetAIConfig(_ context.Context) (domain.AIConfig, error) {
	return f.ai, nil
}
func (f *fakeConfigSource) GetSourceConfig(_ context.Context) (domain.SourceConfig, error) {
	return f.src, nil
}

func orchestratorWithPortfolio(t *testing.T, holdings []domain.Holding) (*AnalysisOrchestrator, *fakeRunRepo, *fakeMarketCache, *fakeAnalyzer, string) {
	t.Helper()
	pRepo := newFakePortfolioRepo()
	pid, _ := pRepo.Create(context.Background(), domain.Portfolio{Name: "P", Holdings: holdings})
	runRepo := newFakeRunRepo()
	cache := &fakeMarketCache{}
	analyzer := &fakeAnalyzer{result: domain.PortfolioAnalysis{
		Report:  "# r",
		Summary: domain.PortfolioSummary{TotalAmount: 100, HoldingsCount: 1},
		Holdings: []domain.AnalyzedHolding{
			{Code: "AAPL", Amount: 100, Allocation: 1, Quote: domain.AssetQuote{Code: "AAPL", Source: "yahoo"}},
		},
	}}
	cfg := &fakeConfigSource{ai: domain.AIConfig{BaseURL: "https://x", APIKey: "k", ModelName: "m"}}
	orch := NewAnalysisOrchestrator(AnalysisOrchestratorArgs{
		Portfolios:  pRepo,
		Runs:        runRepo,
		MarketCache: cache,
		Analyzer:    analyzer,
		Config:      cfg,
	})
	return orch, runRepo, cache, analyzer, pid
}

func TestOrchestrator_RunAndPersist_Success(t *testing.T) {
	orch, runRepo, cache, analyzer, pid := orchestratorWithPortfolio(t, []domain.Holding{{Code: "AAPL", Amount: 100}})
	ctx := context.Background()

	runID, err := orch.RunAndPersist(ctx, pid, domain.TriggeredByManual)
	if err != nil {
		t.Fatalf("RunAndPersist: %v", err)
	}
	if len(runRepo.created) != 1 || runRepo.created[0] != runID {
		t.Fatalf("expected one created run = %s, got %v", runID, runRepo.created)
	}
	if _, ok := runRepo.completed[runID]; !ok {
		t.Fatalf("expected run %s completed", runID)
	}
	// Quotes cached (1 holding with a non-empty quote)
	if cache.puts != 1 {
		t.Fatalf("expected 1 cache put, got %d", cache.puts)
	}
	// Analyzer received the portfolio holdings + config from settings
	if len(analyzer.gotCmd.Holdings) != 1 || analyzer.gotCmd.Holdings[0].Code != "AAPL" {
		t.Fatalf("analyzer got wrong holdings: %+v", analyzer.gotCmd.Holdings)
	}
	if analyzer.gotCmd.AIConfig.APIKey != "k" {
		t.Fatalf("analyzer did not get AI config from settings: %+v", analyzer.gotCmd.AIConfig)
	}
}

func TestOrchestrator_RunAndPersist_ForwardsProgressCallback(t *testing.T) {
	orch, _, _, analyzer, pid := orchestratorWithPortfolio(t, []domain.Holding{{Code: "AAPL", Amount: 100}})

	var events []domain.AnalysisProgress
	onProgress := func(p domain.AnalysisProgress) { events = append(events, p) }
	if _, err := orch.RunAndPersist(context.Background(), pid, domain.TriggeredByManual, onProgress); err != nil {
		t.Fatalf("RunAndPersist: %v", err)
	}
	if analyzer.gotCmd.OnProgress == nil {
		t.Fatal("expected progress callback forwarded to analyzer command")
	}
	analyzer.gotCmd.OnProgress(domain.AnalysisProgress{Stage: domain.StageAI})
	if len(events) != 1 || events[0].Stage != domain.StageAI {
		t.Fatalf("expected forwarded callback to record event, got %#v", events)
	}
}

func TestOrchestrator_RunAndPersist_AnalyzerErrorMarksFailed(t *testing.T) {
	orch, runRepo, _, analyzer, pid := orchestratorWithPortfolio(t, []domain.Holding{{Code: "AAPL", Amount: 100}})
	analyzer.err = errors.New("openai down")
	ctx := context.Background()

	runID, err := orch.RunAndPersist(ctx, pid, domain.TriggeredByManual)
	if err == nil {
		t.Fatal("expected error bubbled up")
	}
	if runID == "" {
		t.Fatal("expected non-empty runID even on analyzer failure")
	}
	if len(runRepo.failed) != 1 {
		t.Fatalf("expected one failed run, got %v", runRepo.failed)
	}
	if _, ok := runRepo.failed[runID]; !ok {
		t.Fatalf("expected the returned runID %q to be the one marked failed", runID)
	}
}

func TestOrchestrator_RunAndPersist_UnknownPortfolio(t *testing.T) {
	orch, runRepo, _, _, _ := orchestratorWithPortfolio(t, []domain.Holding{{Code: "AAPL", Amount: 100}})
	if _, err := orch.RunAndPersist(context.Background(), "missing", domain.TriggeredByManual); err == nil {
		t.Fatal("expected error for unknown portfolio")
	}
	if len(runRepo.created) != 0 {
		t.Fatalf("expected no run created for unknown portfolio, got %v", runRepo.created)
	}
}

func TestOrchestrator_RunAndPersist_EmptyPortfolio(t *testing.T) {
	orch, _, _, _, pid := orchestratorWithPortfolio(t, nil)
	if _, err := orch.RunAndPersist(context.Background(), pid, domain.TriggeredByManual); err == nil {
		t.Fatal("expected error for portfolio with no holdings")
	}
}
