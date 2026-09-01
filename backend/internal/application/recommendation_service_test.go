package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeRecommendationPortfolioRepo struct {
	portfolio domain.Portfolio
	executed  domain.Portfolio
}

func (f *fakeRecommendationPortfolioRepo) Create(_ context.Context, _ string, p domain.Portfolio) (string, error) {
	f.portfolio = p
	return "p1", nil
}
func (f *fakeRecommendationPortfolioRepo) Get(_ context.Context, _ string, id string) (domain.Portfolio, error) {
	if id != f.portfolio.ID {
		return domain.Portfolio{}, ErrPortfolioNotFound
	}
	return f.portfolio, nil
}
func (f *fakeRecommendationPortfolioRepo) List(_ context.Context, _ string) ([]domain.Portfolio, error) {
	return []domain.Portfolio{f.portfolio}, nil
}
func (f *fakeRecommendationPortfolioRepo) Update(_ context.Context, _ string, p domain.Portfolio) error {
	f.executed = p
	f.portfolio = p
	return nil
}
func (f *fakeRecommendationPortfolioRepo) Delete(_ context.Context, _ string, _ string) error {
	return nil
}

type fakeRecommendationRepo struct {
	store       map[string]domain.RecommendationRun
	executed    domain.Portfolio
	counter     int
	markErr     error
	completeErr error
}

func newFakeRecommendationRepo() *fakeRecommendationRepo {
	return &fakeRecommendationRepo{store: map[string]domain.RecommendationRun{}}
}
func (f *fakeRecommendationRepo) Create(_ context.Context, _ string, portfolioID string, trigger domain.TriggeredBy) (string, error) {
	f.counter++
	id := "r1"
	if f.counter > 1 {
		id = "r2"
	}
	f.store[id] = domain.RecommendationRun{ID: id, PortfolioID: portfolioID, TriggeredBy: trigger, Status: domain.RecommendationRunRunning}
	return id, nil
}
func (f *fakeRecommendationRepo) Complete(_ context.Context, id string, result domain.RecommendationRun) error {
	if f.completeErr != nil {
		return f.completeErr
	}
	result.ID = id
	result.Status = domain.RecommendationRunCompleted
	f.store[id] = result
	return nil
}
func (f *fakeRecommendationRepo) Fail(_ context.Context, id string, message string) error {
	run := f.store[id]
	run.Status = domain.RecommendationRunFailed
	run.ErrorMessage = message
	f.store[id] = run
	return nil
}
func (f *fakeRecommendationRepo) Get(_ context.Context, _ string, id string) (domain.RecommendationRun, error) {
	run, ok := f.store[id]
	if !ok {
		return domain.RecommendationRun{}, repository.ErrNotFound
	}
	return run, nil
}
func (f *fakeRecommendationRepo) ListByPortfolio(_ context.Context, _ string, _ string, _ int) ([]repository.RecommendationRunSummary, error) {
	return []repository.RecommendationRunSummary{}, nil
}
func (f *fakeRecommendationRepo) MarkExecuted(_ context.Context, _ string, id string, portfolio domain.Portfolio) error {
	if f.markErr != nil {
		return f.markErr
	}
	run := f.store[id]
	run.Status = domain.RecommendationRunExecuted
	f.store[id] = run
	f.executed = portfolio
	return nil
}

type fakeRecommendationConfig struct{ ai domain.AIConfig }

func (f fakeRecommendationConfig) GetAIConfig(_ context.Context, _ string) (domain.AIConfig, error) {
	return f.ai, nil
}
func (f fakeRecommendationConfig) GetSourceConfig(_ context.Context) (domain.SourceConfig, error) {
	return domain.DefaultSourceConfig(), nil
}

type fakeRecommendationAI struct {
	draft domain.RecommendationDraft
	// lastInput, when set, receives the input the service actually sent to the
	// AI so tests can assert on the evidence pack (e.g. market_context).
	lastInput *domain.RecommendationInput
}

func (f fakeRecommendationAI) RecommendTargets(_ context.Context, input domain.RecommendationInput, _ domain.AIConfig) (domain.RecommendationDraft, error) {
	if f.lastInput != nil {
		*f.lastInput = input
	}
	return f.draft, nil
}

type fakeRecommendationValidator struct {
	valid bool
	quote domain.AssetQuote
	err   error
}

func (f fakeRecommendationValidator) ValidateFundOrETF(_ context.Context, _ string, _ string) (domain.AssetQuote, bool, error) {
	return f.quote, f.valid, f.err
}

type fakeRecommendationQuotes struct{ quote domain.AssetQuote }

func (f fakeRecommendationQuotes) Quote(_ context.Context, code string, _ string) (domain.AssetQuote, error) {
	q := f.quote
	if q.Code == "" {
		q.Code = code
	}
	return q, nil
}

func newTestRecommendationService(repo *fakeRecommendationRepo, ai fakeRecommendationAI) *RecommendationService {
	return NewRecommendationService(RecommendationServiceArgs{
		Portfolios: &fakeRecommendationPortfolioRepo{portfolio: domain.Portfolio{
			ID: "p1", Name: "Core", CashAmount: 200, RiskProfile: domain.RiskProfileBalanced,
			Holdings: []domain.Holding{{Code: "110011", Amount: 1000}},
		}},
		Runs:      repo,
		Config:    fakeRecommendationConfig{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, APIKey: "key", BaseURL: "http://example.com"}},
		AI:        ai,
		Validator: fakeRecommendationValidator{valid: true, quote: domain.AssetQuote{Code: "510300", Name: "沪深300ETF", NetValue: "1.2"}},
		Quotes:    fakeRecommendationQuotes{quote: domain.AssetQuote{Code: "110011", Name: "Fund A", NetValue: "1.1"}},
	})
}

func TestRecommendationServiceGenerateCompletesRun(t *testing.T) {
	ctx := context.Background()
	portfolios := &fakeRecommendationPortfolioRepo{portfolio: domain.Portfolio{
		ID: "p1", Name: "Core", CashAmount: 200, RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{{Code: "110011", Amount: 1000}},
	}}
	repo := newFakeRecommendationRepo()
	svc := NewRecommendationService(RecommendationServiceArgs{
		Portfolios: portfolios,
		Runs:       repo,
		Config:     fakeRecommendationConfig{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, APIKey: "key", BaseURL: "http://example.com"}},
		AI: fakeRecommendationAI{draft: domain.RecommendationDraft{
			Targets: []domain.RecommendationTarget{{Code: "510300", Name: "沪深300ETF", TargetWeight: 0.25, Reason: "宽基", IsNew: true}},
			Report:  "report",
		}},
		Validator: fakeRecommendationValidator{valid: true, quote: domain.AssetQuote{Code: "510300", Name: "沪深300ETF", NetValue: "1.2"}},
		Quotes:    fakeRecommendationQuotes{quote: domain.AssetQuote{Code: "110011", Name: "Fund A", NetValue: "1.1"}},
	})
	id, err := svc.Generate(ctx, testUserID, GenerateRecommendationArgs{PortfolioID: "p1", TriggeredBy: domain.TriggeredByManual})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	run := repo.store[id]
	if run.Status != domain.RecommendationRunCompleted || len(run.Actions) == 0 || run.Report != "report" {
		t.Fatalf("run not completed: %+v", run)
	}
}

func TestGeneratePassesMarketContextToAI(t *testing.T) {
	repo := newFakeRecommendationRepo()
	var seen domain.RecommendationInput
	svc := newTestRecommendationService(repo, fakeRecommendationAI{
		draft:     domain.RecommendationDraft{Targets: []domain.RecommendationTarget{{Code: "510300", TargetWeight: 0.2}}},
		lastInput: &seen,
	})
	svc.flows = fakeMarketFlows{mc: domain.MarketContext{AsOf: "2026-07-31 14:30", TopInflows: []domain.SectorFlow{{Name: "电子", MainInflowYi: 222.06}}}}
	if _, err := svc.Generate(context.Background(), testUserID, GenerateRecommendationArgs{PortfolioID: "p1"}); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if seen.MarketContext == nil || seen.MarketContext.AsOf != "2026-07-31 14:30" {
		t.Fatalf("AI input missing market context: %+v", seen.MarketContext)
	}
}

func TestGenerateStillCompletesWithAWarningWhenFlowsFail(t *testing.T) {
	repo := newFakeRecommendationRepo()
	var seen domain.RecommendationInput
	svc := newTestRecommendationService(repo, fakeRecommendationAI{
		draft:     domain.RecommendationDraft{Targets: []domain.RecommendationTarget{{Code: "510300", TargetWeight: 0.2}}},
		lastInput: &seen,
	})
	svc.flows = fakeMarketFlows{err: errors.New("upstream down")}
	id, err := svc.Generate(context.Background(), testUserID, GenerateRecommendationArgs{PortfolioID: "p1"})
	if err != nil {
		t.Fatalf("a flows failure must not fail the run: %v", err)
	}
	if seen.MarketContext != nil {
		t.Fatalf("failed flows must not reach the AI as data: %+v", seen.MarketContext)
	}
	run := repo.store[id]
	if run.Status != domain.RecommendationRunCompleted {
		t.Fatalf("run not completed: %+v", run)
	}
	if !containsWarning(run.Warnings, "资金流向") {
		t.Fatalf("expected a missing-资金面 warning, got %v", run.Warnings)
	}
}

// A brand-new target that already ran up hard gets a deterministic 追高
// warning built from the validator's real quote — the AI proposes new codes it
// has no input data for, so its own position judgment cannot be trusted alone.
func TestGenerateWarnsWhenANewTargetChasesARunUp(t *testing.T) {
	repo := newFakeRecommendationRepo()
	svc := newTestRecommendationService(repo, fakeRecommendationAI{
		draft: domain.RecommendationDraft{Targets: []domain.RecommendationTarget{{Code: "512800", Name: "芯片ETF", TargetWeight: 0.2}}},
	})
	svc.validator = fakeRecommendationValidator{valid: true, quote: domain.AssetQuote{
		Code: "512800", Name: "芯片ETF", Performance: &domain.FundPerformance{Return1M: 22.5},
	}}
	id, err := svc.Generate(context.Background(), testUserID, GenerateRecommendationArgs{PortfolioID: "p1"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if !containsWarning(repo.store[id].Warnings, "属于追高买入") {
		t.Fatalf("expected a 追高 warning, got %v", repo.store[id].Warnings)
	}
}

func TestGenerateDoesNotCryChaseOnAModestGain(t *testing.T) {
	repo := newFakeRecommendationRepo()
	svc := newTestRecommendationService(repo, fakeRecommendationAI{
		draft: domain.RecommendationDraft{Targets: []domain.RecommendationTarget{{Code: "512800", Name: "芯片ETF", TargetWeight: 0.2}}},
	})
	svc.validator = fakeRecommendationValidator{valid: true, quote: domain.AssetQuote{
		Code: "512800", Name: "芯片ETF", Performance: &domain.FundPerformance{Return1M: 5},
	}}
	id, err := svc.Generate(context.Background(), testUserID, GenerateRecommendationArgs{PortfolioID: "p1"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if containsWarning(repo.store[id].Warnings, "属于追高买入") {
		t.Fatalf("unexpected 追高 warning: %v", repo.store[id].Warnings)
	}
}

// An existing holding is not a chase: the user already owns the run-up, and
// the warning is about entering a position, not keeping one.
func TestGenerateDoesNotChaseWarnAnExistingHolding(t *testing.T) {
	repo := newFakeRecommendationRepo()
	svc := newTestRecommendationService(repo, fakeRecommendationAI{
		draft: domain.RecommendationDraft{Targets: []domain.RecommendationTarget{{Code: "110011", Name: "Fund A", TargetWeight: 0.2}}},
	})
	svc.validator = fakeRecommendationValidator{valid: true, quote: domain.AssetQuote{
		Code: "110011", Name: "Fund A", Performance: &domain.FundPerformance{Return1M: 30},
	}}
	id, err := svc.Generate(context.Background(), testUserID, GenerateRecommendationArgs{PortfolioID: "p1"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if containsWarning(repo.store[id].Warnings, "属于追高买入") {
		t.Fatalf("unexpected 追高 warning for an existing holding: %v", repo.store[id].Warnings)
	}
}

func containsWarning(warnings []string, needle string) bool {
	for _, w := range warnings {
		if strings.Contains(w, needle) {
			return true
		}
	}
	return false
}

func TestRecommendationServiceGenerateTurnsInvalidNewTargetIntoWatch(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRecommendationRepo()
	svc := newTestRecommendationService(repo, fakeRecommendationAI{draft: domain.RecommendationDraft{
		Targets: []domain.RecommendationTarget{{Code: "BAD", Name: "Bad", TargetWeight: 0.2, Reason: "ai"}},
	}})
	svc.validator = fakeRecommendationValidator{valid: false}
	id, err := svc.Generate(ctx, testUserID, GenerateRecommendationArgs{PortfolioID: "p1", TriggeredBy: domain.TriggeredByManual})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if repo.store[id].Actions[0].Type != domain.RecommendationActionWatch {
		t.Fatalf("invalid target should be watch, got %+v", repo.store[id].Actions)
	}
}

func TestRecommendationServiceExecuteUpdatesPortfolio(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRecommendationRepo()
	portfolios := &fakeRecommendationPortfolioRepo{portfolio: domain.Portfolio{
		ID: "p1", Name: "Core", CashAmount: 200, RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{{Code: "110011", Amount: 1000}},
	}}
	repo.store["r1"] = domain.RecommendationRun{
		ID: "r1", PortfolioID: "p1", Status: domain.RecommendationRunCompleted,
		Actions: []domain.RecommendationAction{
			{Type: domain.RecommendationActionSell, Code: "110011", Amount: 100, Executable: true},
			{Type: domain.RecommendationActionBuy, Code: "510300", Amount: 150, Executable: true},
		},
	}
	svc := NewRecommendationService(RecommendationServiceArgs{Portfolios: portfolios, Runs: repo})
	if err := svc.Execute(ctx, testUserID, "r1"); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if repo.executed.CashAmount != 150 {
		t.Fatalf("expected cash 150 after sell 100 and buy 150, got %+v", repo.executed)
	}
	if len(repo.executed.Holdings) != 2 {
		t.Fatalf("expected new holding added, got %+v", repo.executed.Holdings)
	}
}

func TestRecommendationServiceExecuteCarriesActionName(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRecommendationRepo()
	portfolios := &fakeRecommendationPortfolioRepo{portfolio: domain.Portfolio{
		ID: "p1", Name: "Core", CashAmount: 200, RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{{Code: "110011", Amount: 1000, Name: "Fund A"}},
	}}
	repo.store["r1"] = domain.RecommendationRun{
		ID: "r1", PortfolioID: "p1", Status: domain.RecommendationRunCompleted,
		Actions: []domain.RecommendationAction{
			{Type: domain.RecommendationActionBuy, Code: "510300", Name: "沪深300ETF", Amount: 150, Executable: true},
		},
	}
	svc := NewRecommendationService(RecommendationServiceArgs{Portfolios: portfolios, Runs: repo})
	if err := svc.Execute(ctx, testUserID, "r1"); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	var bought, existing domain.Holding
	for _, h := range repo.executed.Holdings {
		switch h.Code {
		case "510300":
			bought = h
		case "110011":
			existing = h
		}
	}
	if bought.Name != "沪深300ETF" {
		t.Fatalf("new holding should carry action name, got %+v", repo.executed.Holdings)
	}
	if existing.Name != "Fund A" {
		t.Fatalf("existing holding name must be preserved, got %q", existing.Name)
	}
}

func TestApplyRecommendationActions(t *testing.T) {
	base := domain.Portfolio{
		CashAmount: 1000,
		Holdings:   []domain.Holding{{Code: "AAPL", Amount: 500}},
	}

	t.Run("buy within cash adds a new holding and debits cash", func(t *testing.T) {
		got, err := applyRecommendationActions(base, []domain.RecommendationAction{
			{Type: domain.RecommendationActionBuy, Code: "MSFT", Name: "微软", Amount: 300, Executable: true},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		var msft *domain.Holding
		for i := range got.Holdings {
			if got.Holdings[i].Code == "MSFT" {
				msft = &got.Holdings[i]
			}
		}
		if msft == nil || msft.Amount != 300 {
			t.Fatalf("expected new MSFT holding of 300, got %+v", got.Holdings)
		}
		if got.CashAmount != 700 {
			t.Fatalf("expected cash 700 after buy, got %v", got.CashAmount)
		}
	})

	t.Run("sell exceeding the holding is a conflict", func(t *testing.T) {
		_, err := applyRecommendationActions(base, []domain.RecommendationAction{
			{Type: domain.RecommendationActionSell, Code: "AAPL", Amount: 600, Executable: true},
		})
		if !errors.Is(err, ErrRecommendationConflict) {
			t.Fatalf("expected ErrRecommendationConflict, got %v", err)
		}
	})

	t.Run("buy exceeding cash is a conflict", func(t *testing.T) {
		_, err := applyRecommendationActions(base, []domain.RecommendationAction{
			{Type: domain.RecommendationActionBuy, Code: "MSFT", Amount: 5000, Executable: true},
		})
		if !errors.Is(err, ErrRecommendationConflict) {
			t.Fatalf("expected ErrRecommendationConflict, got %v", err)
		}
	})

	t.Run("a negative amount is rejected", func(t *testing.T) {
		_, err := applyRecommendationActions(base, []domain.RecommendationAction{
			{Type: domain.RecommendationActionBuy, Code: "MSFT", Amount: -10, Executable: true},
		})
		if !errors.Is(err, domain.ErrInvalidRecommendation) {
			t.Fatalf("expected ErrInvalidRecommendation, got %v", err)
		}
	})

	// A rebalance is "sell A, buy B" — the cash for B comes from A. The AI
	// writes the actions in whatever order reads best, so applying them in
	// array order fails a swap that is perfectly fundable.
	t.Run("a swap works regardless of the order the actions arrive in", func(t *testing.T) {
		actions := []domain.RecommendationAction{
			{Type: domain.RecommendationActionBuy, Code: "MSFT", Name: "微软", Amount: 1200, Executable: true},
			{Type: domain.RecommendationActionSell, Code: "AAPL", Amount: 500, Executable: true},
		}
		got, err := applyRecommendationActions(base, actions)
		if err != nil {
			t.Fatalf("buy-before-sell should still fund from the sale: %v", err)
		}
		if got.CashAmount != 300 { // 1000 + 500 - 1200
			t.Fatalf("cash = %v, want 300", got.CashAmount)
		}
		var msft, aapl float64
		for _, h := range got.Holdings {
			switch h.Code {
			case "MSFT":
				msft = h.Amount
			case "AAPL":
				aapl = h.Amount
			}
		}
		if msft != 1200 {
			t.Fatalf("MSFT = %v, want 1200", msft)
		}
		if aapl != 0 {
			t.Fatalf("AAPL should be gone after selling all of it, got %v", aapl)
		}
	})

	t.Run("a position sold down to zero drops out of the book", func(t *testing.T) {
		got, err := applyRecommendationActions(base, []domain.RecommendationAction{
			{Type: domain.RecommendationActionSell, Code: "AAPL", Amount: 500, Executable: true},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		for _, h := range got.Holdings {
			if h.Code == "AAPL" {
				t.Fatalf("a zeroed position should not stay in the book: %+v", h)
			}
		}
		if got.CashAmount != 1500 {
			t.Fatalf("cash = %v, want 1500", got.CashAmount)
		}
	})

	t.Run("non-executable actions are skipped", func(t *testing.T) {
		got, err := applyRecommendationActions(base, []domain.RecommendationAction{
			{Type: domain.RecommendationActionSell, Code: "AAPL", Amount: 100, Executable: false},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.CashAmount != 1000 {
			t.Fatalf("non-executable action must not move cash, got %v", got.CashAmount)
		}
	})
}

func TestRecommendationServiceExecuteRefusesAnAlreadyExecutedRun(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRecommendationRepo()
	portfolios := &fakeRecommendationPortfolioRepo{portfolio: domain.Portfolio{
		ID: "p1", CashAmount: 200, Holdings: []domain.Holding{{Code: "110011", Amount: 1000}},
	}}
	executedAt := time.Unix(1717203600, 0)
	repo.store["r1"] = domain.RecommendationRun{
		ID: "r1", PortfolioID: "p1", Status: domain.RecommendationRunExecuted, ExecutedAt: &executedAt,
		Actions: []domain.RecommendationAction{
			{Type: domain.RecommendationActionSell, Code: "110011", Amount: 100, Executable: true},
		},
	}
	svc := NewRecommendationService(RecommendationServiceArgs{Portfolios: portfolios, Runs: repo})

	// Applying the same plan twice would sell twice.
	if err := svc.Execute(ctx, testUserID, "r1"); !errors.Is(err, ErrRecommendationConflict) {
		t.Fatalf("expected ErrRecommendationConflict, got %v", err)
	}
	if repo.executed.ID != "" {
		t.Fatalf("expected no portfolio write, got %+v", repo.executed)
	}
}

func TestRecommendationServiceExecuteRefusesAnUnfinishedRun(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRecommendationRepo()
	repo.store["r1"] = domain.RecommendationRun{ID: "r1", PortfolioID: "p1", Status: domain.RecommendationRunRunning}
	svc := NewRecommendationService(RecommendationServiceArgs{
		Portfolios: &fakeRecommendationPortfolioRepo{portfolio: domain.Portfolio{ID: "p1"}},
		Runs:       repo,
	})
	if err := svc.Execute(ctx, testUserID, "r1"); !errors.Is(err, ErrRecommendationConflict) {
		t.Fatalf("expected ErrRecommendationConflict for a running run, got %v", err)
	}
}

func TestRecommendationServiceExecuteMapsAStorageConflict(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRecommendationRepo()
	repo.markErr = repository.ErrConflict
	repo.store["r1"] = domain.RecommendationRun{
		ID: "r1", PortfolioID: "p1", Status: domain.RecommendationRunCompleted,
		Actions: []domain.RecommendationAction{
			{Type: domain.RecommendationActionSell, Code: "110011", Amount: 100, Executable: true},
		},
	}
	svc := NewRecommendationService(RecommendationServiceArgs{
		Portfolios: &fakeRecommendationPortfolioRepo{portfolio: domain.Portfolio{
			ID: "p1", CashAmount: 0, Holdings: []domain.Holding{{Code: "110011", Amount: 1000}},
		}},
		Runs: repo,
	})
	// Two clients racing to execute: the loser must see a conflict, not a 500.
	if err := svc.Execute(ctx, testUserID, "r1"); !errors.Is(err, ErrRecommendationConflict) {
		t.Fatalf("expected ErrRecommendationConflict, got %v", err)
	}
}

func TestRecommendationServiceExecuteUnknownRun(t *testing.T) {
	svc := NewRecommendationService(RecommendationServiceArgs{
		Portfolios: &fakeRecommendationPortfolioRepo{},
		Runs:       newFakeRecommendationRepo(),
	})
	if err := svc.Execute(context.Background(), testUserID, "nope"); err == nil {
		t.Fatal("expected an error for an unknown run")
	}
}

// recommendation_target is keyed on (run_id, code): a repeated code fails the
// insert, rolls back the whole run, and (before the Fail below) left the row
// 'running' forever with the 调仓建议 page spinning on it. The industry path
// already deduped for exactly this reason.
func TestGenerateDedupesRepeatedTargetCodes(t *testing.T) {
	repo := newFakeRecommendationRepo()
	svc := newTestRecommendationService(repo, fakeRecommendationAI{draft: domain.RecommendationDraft{
		Targets: []domain.RecommendationTarget{
			{Code: "510300", Name: "沪深300ETF", TargetWeight: 0.2, IsNew: true},
			{Code: "510300", Name: "沪深300ETF", TargetWeight: 0.2, IsNew: true}, // repeated
		},
		Report: "report",
	}})

	id, err := svc.Generate(context.Background(), testUserID, GenerateRecommendationArgs{
		PortfolioID: "p1", TriggeredBy: domain.TriggeredByManual,
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	run := repo.store[id]
	count := 0
	for _, target := range run.Targets {
		if target.Code == "510300" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("510300 appears %d times in the targets, want 1", count)
	}
	if !strings.Contains(strings.Join(run.Warnings, " "), "重复") {
		t.Fatalf("the duplicate should be reported, warnings = %v", run.Warnings)
	}
	for _, action := range run.Actions {
		if action.Code == "510300" {
			count--
		}
	}
	if count < 0 {
		t.Fatalf("more than one action for the same code: %+v", run.Actions)
	}
}

func TestGenerateMarksTheRunFailedWhenCompleteFails(t *testing.T) {
	repo := newFakeRecommendationRepo()
	repo.completeErr = errors.New("UNIQUE constraint failed")
	svc := newTestRecommendationService(repo, fakeRecommendationAI{draft: domain.RecommendationDraft{
		Targets: []domain.RecommendationTarget{{Code: "510300", Name: "沪深300ETF", TargetWeight: 0.2, IsNew: true}},
		Report:  "report",
	}})

	id, err := svc.Generate(context.Background(), testUserID, GenerateRecommendationArgs{
		PortfolioID: "p1", TriggeredBy: domain.TriggeredByManual,
	})
	if err == nil {
		t.Fatal("a failed Complete should be reported")
	}
	if got := repo.store[id].Status; got != domain.RecommendationRunFailed {
		t.Fatalf("run status = %q, want failed — otherwise it spins in 'running' forever", got)
	}
}

// An unvalidated target is excluded from the target set, and every current
// holding that isn't in the target set gets weight zero — i.e. sold down to the
// turnover cap. So treating "the validator errored" the same as "this isn't a
// fund" turns a few upstream timeouts into a fully executable sell-everything
// plan, with one line of warning.
func TestGenerateAbandonsTheRunWhenValidationCannotBeCarriedOut(t *testing.T) {
	repo := newFakeRecommendationRepo()
	svc := NewRecommendationService(RecommendationServiceArgs{
		Portfolios: &fakeRecommendationPortfolioRepo{portfolio: domain.Portfolio{
			ID: "p1", Name: "Core", CashAmount: 200, RiskProfile: domain.RiskProfileBalanced,
			Holdings: []domain.Holding{{Code: "110011", Amount: 1000}},
		}},
		Runs:   repo,
		Config: fakeRecommendationConfig{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, APIKey: "key", BaseURL: "http://example.com"}},
		AI: fakeRecommendationAI{draft: domain.RecommendationDraft{
			Targets: []domain.RecommendationTarget{{Code: "510300", Name: "沪深300ETF", TargetWeight: 0.25, IsNew: true}},
			Report:  "report",
		}},
		Validator: fakeRecommendationValidator{err: errors.New("upstream timeout")},
		Quotes:    fakeRecommendationQuotes{},
	})

	id, err := svc.Generate(context.Background(), testUserID, GenerateRecommendationArgs{
		PortfolioID: "p1", TriggeredBy: domain.TriggeredByManual,
	})
	if err == nil {
		t.Fatal("a validator failure should abandon the run, not produce a plan")
	}
	run := repo.store[id]
	if run.Status != domain.RecommendationRunFailed {
		t.Fatalf("run status = %q, want failed", run.Status)
	}
	for _, action := range run.Actions {
		if action.Type == domain.RecommendationActionSell {
			t.Fatalf("a sell action survived a validator failure: %+v", action)
		}
	}
}

// "Confirmed not a fund" still degrades to watch-only, as before.
func TestGenerateKeepsTreatingANonFundAsUnvalidated(t *testing.T) {
	repo := newFakeRecommendationRepo()
	svc := NewRecommendationService(RecommendationServiceArgs{
		Portfolios: &fakeRecommendationPortfolioRepo{portfolio: domain.Portfolio{
			ID: "p1", Name: "Core", CashAmount: 200, RiskProfile: domain.RiskProfileBalanced,
			Holdings: []domain.Holding{{Code: "110011", Amount: 1000}},
		}},
		Runs:   repo,
		Config: fakeRecommendationConfig{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, APIKey: "key", BaseURL: "http://example.com"}},
		AI: fakeRecommendationAI{draft: domain.RecommendationDraft{
			Targets: []domain.RecommendationTarget{{Code: "NOTAFUND", Name: "?", TargetWeight: 0.25, IsNew: true}},
			Report:  "report",
		}},
		Validator: fakeRecommendationValidator{valid: false},
		Quotes:    fakeRecommendationQuotes{},
	})

	id, err := svc.Generate(context.Background(), testUserID, GenerateRecommendationArgs{
		PortfolioID: "p1", TriggeredBy: domain.TriggeredByManual,
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	run := repo.store[id]
	if run.Status != domain.RecommendationRunCompleted {
		t.Fatalf("run status = %q, want completed", run.Status)
	}
	if len(run.Targets) != 1 || run.Targets[0].Validated {
		t.Fatalf("the target should be present but unvalidated: %+v", run.Targets)
	}
}

func TestGenerateFeedsTodayChangeAndSectorCandidates(t *testing.T) {
	repo := newFakeRecommendationRepo()
	var seen domain.RecommendationInput
	svc := newTestRecommendationService(repo, fakeRecommendationAI{
		draft:     domain.RecommendationDraft{Targets: []domain.RecommendationTarget{{Code: "510300", TargetWeight: 0.2}}},
		lastInput: &seen,
	})
	svc.quotes = fakeRecommendationQuotes{quote: domain.AssetQuote{Code: "110011", Name: "国泰CES半导体芯片ETF联接A", EstimateGrowth: "1.5"}}
	svc.explorer = NewSectorExplorer(SectorExplorerArgs{
		AI: &fakeSectorPickAI{draft: domain.SectorPickDraft{Picks: []domain.SectorPickChoice{{Key: "yiyao", Reason: "资金回流"}}}},
		Shortlist: IndustryShortlistBuilder{
			Candidates: &fakeCandidateSource{byKeyword: map[string][]domain.FundMatchCandidate{"医药": {{Code: "000001"}}}},
			Quotes:     &fakeIndustryQuotes{byCode: map[string]domain.AssetQuote{"000001": {Code: "000001", Name: "工银前沿医疗股票A", EstimateGrowth: "0.8"}}},
		},
	})
	if _, err := svc.Generate(context.Background(), testUserID, GenerateRecommendationArgs{PortfolioID: "p1"}); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(seen.Quotes) == 0 || seen.Quotes[0].TodayChangePct == nil || *seen.Quotes[0].TodayChangePct != 1.5 {
		t.Fatalf("持仓当日涨跌幅未进入 input：%+v", seen.Quotes)
	}
	if len(seen.NewSectorCandidates) != 1 || seen.NewSectorCandidates[0].IndustryKey != "yiyao" {
		t.Fatalf("新领域候选未进入 input：%+v", seen.NewSectorCandidates)
	}
	if seen.NewSectorCandidates[0].PickReason != "资金回流" {
		t.Fatalf("候选组应带选择理由：%+v", seen.NewSectorCandidates[0])
	}
}

func TestValidateTargetsMarksOnlyGenuinelyNewSectors(t *testing.T) {
	for _, tc := range []struct {
		name       string
		targetName string
		want       bool
	}{
		{"未覆盖领域", "工银前沿医疗股票A", true},
		{"同领域换基金", "华夏国证半导体芯片ETF联接A", false},
		{"宽基不算新领域", "易方达沪深300ETF联接A", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := newFakeRecommendationRepo()
			svc := newTestRecommendationService(repo, fakeRecommendationAI{
				draft: domain.RecommendationDraft{Targets: []domain.RecommendationTarget{{Code: "000001", TargetWeight: 0.05}}},
			})
			svc.quotes = fakeRecommendationQuotes{quote: domain.AssetQuote{Code: "110011", Name: "国泰CES半导体芯片ETF联接A"}}
			svc.validator = fakeRecommendationValidator{valid: true, quote: domain.AssetQuote{Code: "000001", Name: tc.targetName}}
			id, err := svc.Generate(context.Background(), testUserID, GenerateRecommendationArgs{PortfolioID: "p1"})
			if err != nil {
				t.Fatalf("Generate: %v", err)
			}
			run := repo.store[id]
			if len(run.Targets) != 1 {
				t.Fatalf("应有 1 个目标，实际 %+v", run.Targets)
			}
			if run.Targets[0].IsNewSector != tc.want {
				t.Fatalf("IsNewSector 应为 %v，实际 %+v", tc.want, run.Targets[0])
			}
		})
	}
}

func TestGenerateWithoutExplorerBehavesAsBefore(t *testing.T) {
	repo := newFakeRecommendationRepo()
	var seen domain.RecommendationInput
	svc := newTestRecommendationService(repo, fakeRecommendationAI{
		draft:     domain.RecommendationDraft{Targets: []domain.RecommendationTarget{{Code: "510300", TargetWeight: 0.2}}},
		lastInput: &seen,
	})
	id, err := svc.Generate(context.Background(), testUserID, GenerateRecommendationArgs{PortfolioID: "p1"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(seen.NewSectorCandidates) != 0 {
		t.Fatalf("没有 explorer 时不应有候选：%+v", seen.NewSectorCandidates)
	}
	if repo.store[id].Status != domain.RecommendationRunCompleted {
		t.Fatalf("运行应正常完成，实际 %+v", repo.store[id])
	}
}

// Executing a 调仓 moves 金额 but the row keeps its old 成本 and 持有收益, and
// MarkExecuted writes all three back. The dashboard then adds up a 持有收益 that
// describes a position size the book no longer holds, on a row where
// 金额 − 成本 says something else entirely.
func TestApplyRecommendationActionsRewritesCostAndGainWithTheAmount(t *testing.T) {
	holdingByCode := func(t *testing.T, p domain.Portfolio, code string) domain.Holding {
		t.Helper()
		for _, h := range p.Holdings {
			if h.Code == code {
				return h
			}
		}
		t.Fatalf("%s is not in the book: %+v", code, p.Holdings)
		return domain.Holding{}
	}

	t.Run("selling part of a position amortizes its cost by what is left", func(t *testing.T) {
		got, err := applyRecommendationActions(domain.Portfolio{
			Holdings: []domain.Holding{{Code: "110022", Amount: 10000, CostAmount: 8000, HoldingGain: 2000}},
		}, []domain.RecommendationAction{sellAction("110022", 5000)})
		if err != nil {
			t.Fatalf("applyRecommendationActions: %v", err)
		}
		h := holdingByCode(t, got, "110022")
		if h.Amount != 5000 {
			t.Fatalf("金额 = %v, want 5000", h.Amount)
		}
		if h.CostAmount != 4000 {
			t.Fatalf("成本 = %v, want 4000 (half the position left, half the cost)", h.CostAmount)
		}
		if h.HoldingGain != 1000 {
			t.Fatalf("持有收益 = %v, want 1000 (= 金额 − 成本)", h.HoldingGain)
		}
	})

	t.Run("buying more raises the cost by what the new money paid", func(t *testing.T) {
		got, err := applyRecommendationActions(domain.Portfolio{
			CashAmount: 5000,
			Holdings:   []domain.Holding{{Code: "110022", Amount: 10000, CostAmount: 8000, HoldingGain: 2000}},
		}, []domain.RecommendationAction{buyAction("110022", 2000)})
		if err != nil {
			t.Fatalf("applyRecommendationActions: %v", err)
		}
		h := holdingByCode(t, got, "110022")
		if h.Amount != 12000 {
			t.Fatalf("金额 = %v, want 12000", h.Amount)
		}
		if h.CostAmount != 10000 {
			t.Fatalf("成本 = %v, want 10000 (the new money went in at today's price)", h.CostAmount)
		}
		if h.HoldingGain != 2000 {
			t.Fatalf("持有收益 = %v, want 2000 (= 金额 − 成本)", h.HoldingGain)
		}
	})

	// A cost of 0 is "not recorded", not "acquired for free". Whatever 持有收益 the
	// row was carrying was about the old position size, so it cannot survive.
	t.Run("a row with no cost recorded does not keep its old gain", func(t *testing.T) {
		got, err := applyRecommendationActions(domain.Portfolio{
			Holdings: []domain.Holding{{Code: "110022", Amount: 10000, HoldingGain: 2000}},
		}, []domain.RecommendationAction{sellAction("110022", 5000)})
		if err != nil {
			t.Fatalf("applyRecommendationActions: %v", err)
		}
		h := holdingByCode(t, got, "110022")
		if h.CostAmount != 0 {
			t.Fatalf("成本 = %v, want it left unknown at 0", h.CostAmount)
		}
		if h.HoldingGain != 0 {
			t.Fatalf("持有收益 = %v, want 0: 2000 was the gain on a position twice this size", h.HoldingGain)
		}
	})

	// Adding to a position whose cost is unknown cannot produce a known cost: the
	// old shares were paid for too. Calling the new money the whole cost would
	// report the entire old position as profit.
	t.Run("buying into a row with no cost recorded leaves the cost unknown", func(t *testing.T) {
		got, err := applyRecommendationActions(domain.Portfolio{
			CashAmount: 5000,
			Holdings:   []domain.Holding{{Code: "110022", Amount: 10000, HoldingGain: 2000}},
		}, []domain.RecommendationAction{buyAction("110022", 1000)})
		if err != nil {
			t.Fatalf("applyRecommendationActions: %v", err)
		}
		h := holdingByCode(t, got, "110022")
		if h.CostAmount != 0 {
			t.Fatalf("成本 = %v, want it left unknown at 0", h.CostAmount)
		}
		if h.HoldingGain != 0 {
			t.Fatalf("持有收益 = %v, want 0", h.HoldingGain)
		}
	})

	t.Run("a newly opened position is worth exactly what it cost", func(t *testing.T) {
		got, err := applyRecommendationActions(domain.Portfolio{CashAmount: 3000},
			[]domain.RecommendationAction{buyAction("510300", 3000)})
		if err != nil {
			t.Fatalf("applyRecommendationActions: %v", err)
		}
		h := holdingByCode(t, got, "510300")
		if h.CostAmount != 3000 || h.HoldingGain != 0 {
			t.Fatalf("成本 = %v 持有收益 = %v, want 3000 and 0", h.CostAmount, h.HoldingGain)
		}
	})

	// Only the rows the 调仓 moved. BuildBookPnL reads the stored 持有收益 on purpose,
	// because a hand-edited row is allowed to disagree with 金额 − 成本; rewriting a
	// row no action touched would silently overwrite that.
	t.Run("rows the actions did not touch are left exactly as they were", func(t *testing.T) {
		untouched := domain.Holding{Code: "110011", Amount: 4000, CostAmount: 3000, HoldingGain: 1234}
		got, err := applyRecommendationActions(domain.Portfolio{
			Holdings: []domain.Holding{untouched, {Code: "110022", Amount: 10000, CostAmount: 8000, HoldingGain: 2000}},
		}, []domain.RecommendationAction{sellAction("110022", 5000)})
		if err != nil {
			t.Fatalf("applyRecommendationActions: %v", err)
		}
		if h := holdingByCode(t, got, "110011"); h != untouched {
			t.Fatalf("untouched row changed: %+v, want %+v", h, untouched)
		}
	})
}
