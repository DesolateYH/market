package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newRecommendationReposForTest(t *testing.T) (*PortfolioRepository, *RecommendationRepository) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewPortfolioRepository(conn), NewRecommendationRepository(conn)
}

func TestRecommendationRepositoryLifecycle(t *testing.T) {
	portfolioRepo, repo := newRecommendationReposForTest(t)
	ctx := context.Background()
	portfolioID, err := portfolioRepo.Create(ctx, domain.Portfolio{
		Name: "Core", CashAmount: 200, RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{{Code: "110011", Amount: 1000}},
	})
	if err != nil {
		t.Fatalf("portfolio create: %v", err)
	}
	runID, err := repo.Create(ctx, portfolioID, domain.TriggeredByManual)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	result := domain.RecommendationRun{
		PortfolioID: portfolioID, TriggeredBy: domain.TriggeredByManual,
		RiskProfile: domain.RiskProfileBalanced, CashAmount: 200, TotalAssetAmount: 1200,
		Targets:  []domain.RecommendationTarget{{Code: "110011", Name: "Fund A", TargetWeight: 0.5, Reason: "core", Validated: true}},
		Actions:  []domain.RecommendationAction{{Type: domain.RecommendationActionBuy, Code: "110011", Name: "Fund A", Amount: 100, CurrentWeight: 0.4, TargetWeight: 0.5, Reason: "rebalance", Executable: true}},
		Report:   "report",
		Warnings: []string{"risk disclosure"},
	}
	if err := repo.Complete(ctx, runID, result); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	got, err := repo.Get(ctx, runID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.ID != runID || got.Status != domain.RecommendationRunCompleted || got.Report != "report" {
		t.Fatalf("unexpected run: %+v", got)
	}
	if len(got.Targets) != 1 || len(got.Actions) != 1 || got.Warnings[0] != "risk disclosure" {
		t.Fatalf("run children not hydrated: %+v", got)
	}
	list, err := repo.ListByPortfolio(ctx, portfolioID, 10)
	if err != nil {
		t.Fatalf("ListByPortfolio: %v", err)
	}
	if len(list) != 1 || list[0].ID != runID || list[0].ActionsCount != 1 {
		t.Fatalf("unexpected list: %+v", list)
	}
}

func TestRecommendationRepositoryExecuteUpdatesPortfolioAtomically(t *testing.T) {
	portfolioRepo, repo := newRecommendationReposForTest(t)
	ctx := context.Background()
	portfolioID, _ := portfolioRepo.Create(ctx, domain.Portfolio{
		Name: "Core", CashAmount: 200, RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{{Code: "110011", Amount: 1000}},
	})
	runID, _ := repo.Create(ctx, portfolioID, domain.TriggeredByManual)
	if err := repo.Complete(ctx, runID, domain.RecommendationRun{PortfolioID: portfolioID}); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	updated := domain.Portfolio{
		ID: portfolioID, Name: "Core", CashAmount: 50, RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{{Code: "110011", Amount: 900}, {Code: "510300", Amount: 250}},
	}
	if err := repo.MarkExecuted(ctx, runID, updated); err != nil {
		t.Fatalf("MarkExecuted: %v", err)
	}
	got, _ := repo.Get(ctx, runID)
	if got.Status != domain.RecommendationRunExecuted || got.ExecutedAt == nil {
		t.Fatalf("expected executed run, got %+v", got)
	}
	portfolio, _ := portfolioRepo.Get(ctx, portfolioID)
	if portfolio.CashAmount != 50 || len(portfolio.Holdings) != 2 {
		t.Fatalf("portfolio not updated with execution: %+v", portfolio)
	}
}
