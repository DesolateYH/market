package application

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeCandidateSource struct {
	byKeyword map[string][]domain.FundMatchCandidate
}

func (f *fakeCandidateSource) SearchTheme(_ context.Context, keyword string) ([]domain.FundMatchCandidate, error) {
	return f.byKeyword[keyword], nil
}

type fakeIndustryQuotes struct{ byCode map[string]domain.AssetQuote }

func (f *fakeIndustryQuotes) Quote(_ context.Context, code, _ string) (domain.AssetQuote, error) {
	q, ok := f.byCode[code]
	if !ok {
		return domain.AssetQuote{}, ErrPortfolioNotFound
	}
	return q, nil
}

type fakeIndustryAI struct{ draft domain.IndustryCurationDraft }

func (f *fakeIndustryAI) CurateFunds(_ context.Context, _ domain.IndustryCurationInput, _ domain.AIConfig) (domain.IndustryCurationDraft, error) {
	return f.draft, nil
}

type fakeIndustryConfig struct{}

func (fakeIndustryConfig) GetAIConfig(_ context.Context, _ string) (domain.AIConfig, error) {
	return domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, APIKey: "k", BaseURL: "http://x", ModelName: "m"}, nil
}

type fakeIndustryRuns struct {
	store map[string]domain.IndustryFundRun
}

func newFakeIndustryRuns() *fakeIndustryRuns {
	return &fakeIndustryRuns{store: map[string]domain.IndustryFundRun{}}
}
func (f *fakeIndustryRuns) Create(_ context.Context, _ string, ind domain.Industry) (string, error) {
	f.store["ir1"] = domain.IndustryFundRun{ID: "ir1", IndustryKey: ind.Key, IndustryLabel: ind.Label, Status: domain.IndustryRunRunning}
	return "ir1", nil
}
func (f *fakeIndustryRuns) Complete(_ context.Context, id string, run domain.IndustryFundRun) error {
	run.ID = id
	run.Status = domain.IndustryRunCompleted
	f.store[id] = run
	return nil
}
func (f *fakeIndustryRuns) Fail(_ context.Context, id, msg string) error {
	run := f.store[id]
	run.Status = domain.IndustryRunFailed
	run.ErrorMessage = msg
	f.store[id] = run
	return nil
}
func (f *fakeIndustryRuns) Get(_ context.Context, _, id string) (domain.IndustryFundRun, error) {
	return f.store[id], nil
}
func (f *fakeIndustryRuns) ListRecent(_ context.Context, _ string, _ int) ([]repository.IndustryRunSummary, error) {
	return nil, nil
}

func newServiceForTest(ai *fakeIndustryAI, runs *fakeIndustryRuns) *IndustryFundService {
	cands := &fakeCandidateSource{byKeyword: map[string][]domain.FundMatchCandidate{
		"白酒": {{Code: "161725"}, {Code: "110011"}},
		"食品": {{Code: "161725"}},
	}}
	quotes := &fakeIndustryQuotes{byCode: map[string]domain.AssetQuote{
		"161725": {Code: "161725", Name: "白酒A", Performance: &domain.FundPerformance{Return1Y: 20}, Profile: &domain.FundProfile{Manager: "甲", ManagerStar: 5, RankInCategory: 1, CategoryTotal: 100, ScaleYi: 10}},
		"110011": {Code: "110011", Name: "基金B", Performance: &domain.FundPerformance{Return1Y: 5}, Profile: &domain.FundProfile{ManagerStar: 3, RankInCategory: 50, CategoryTotal: 100, ScaleYi: 50}},
	}}
	return NewIndustryFundService(IndustryFundServiceArgs{
		Candidates: cands, Quotes: quotes, AI: ai, Runs: runs, Config: fakeIndustryConfig{},
	})
}

func TestIndustryServiceGenerateHappyPath(t *testing.T) {
	runs := newFakeIndustryRuns()
	ai := &fakeIndustryAI{draft: domain.IndustryCurationDraft{
		Picks:  []domain.IndustryCurationDraftPick{{Code: "161725", Reason: "龙头", RiskNote: "波动"}},
		Report: "报告",
	}}
	svc := newServiceForTest(ai, runs)
	id, err := svc.Generate(context.Background(), "u1", "baijiu")
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	run := runs.store[id]
	if run.Status != domain.IndustryRunCompleted {
		t.Fatalf("expected completed, got %s (%s)", run.Status, run.ErrorMessage)
	}
	if len(run.Picks) != 1 || run.Picks[0].Code != "161725" || run.Picks[0].Name != "白酒A" {
		t.Fatalf("unexpected picks: %+v", run.Picks)
	}
}

func TestIndustryServiceUnknownIndustry(t *testing.T) {
	runs := newFakeIndustryRuns()
	svc := newServiceForTest(&fakeIndustryAI{}, runs)
	if _, err := svc.Generate(context.Background(), "u1", "nope"); err == nil {
		t.Fatal("expected ErrInvalidIndustry")
	}
	if len(runs.store) != 0 {
		t.Fatalf("no run should be created for unknown industry, store=%v", runs.store)
	}
}

func TestIndustryServiceAIInvalidPickFailsRun(t *testing.T) {
	runs := newFakeIndustryRuns()
	ai := &fakeIndustryAI{draft: domain.IndustryCurationDraft{
		Picks: []domain.IndustryCurationDraftPick{{Code: "999999", Reason: "编造", RiskNote: "x"}},
	}}
	svc := newServiceForTest(ai, runs)
	id, err := svc.Generate(context.Background(), "u1", "baijiu")
	if err == nil {
		t.Fatal("expected error when no valid picks")
	}
	if runs.store[id].Status != domain.IndustryRunFailed {
		t.Fatalf("expected failed run, got %s", runs.store[id].Status)
	}
}

func TestIndustryServiceEmptyPoolFailsRun(t *testing.T) {
	runs := newFakeIndustryRuns()
	svc := NewIndustryFundService(IndustryFundServiceArgs{
		Candidates: &fakeCandidateSource{byKeyword: map[string][]domain.FundMatchCandidate{}},
		Quotes:     &fakeIndustryQuotes{byCode: map[string]domain.AssetQuote{}},
		AI:         &fakeIndustryAI{},
		Runs:       runs,
		Config:     fakeIndustryConfig{},
	})
	id, err := svc.Generate(context.Background(), "u1", "baijiu")
	if err == nil {
		t.Fatal("expected error for empty candidate pool")
	}
	if runs.store[id].Status != domain.IndustryRunFailed {
		t.Fatalf("expected failed run, got %s", runs.store[id].Status)
	}
}

func TestIndustryServiceAllEnrichFailsRun(t *testing.T) {
	runs := newFakeIndustryRuns()
	svc := NewIndustryFundService(IndustryFundServiceArgs{
		Candidates: &fakeCandidateSource{byKeyword: map[string][]domain.FundMatchCandidate{"白酒": {{Code: "161725"}}}},
		Quotes:     &fakeIndustryQuotes{byCode: map[string]domain.AssetQuote{}}, // every code misses -> error -> dropped
		AI:         &fakeIndustryAI{},
		Runs:       runs,
		Config:     fakeIndustryConfig{},
	})
	id, err := svc.Generate(context.Background(), "u1", "baijiu")
	if err == nil {
		t.Fatal("expected error when all enrichment fails")
	}
	if runs.store[id].Status != domain.IndustryRunFailed {
		t.Fatalf("expected failed run, got %s", runs.store[id].Status)
	}
}
