package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

/*
Two blank codes in one run cannot be stored, and the whole run goes with them.

This is the constraint the caller's dedup exists for. recommendation_target is
keyed on (recommendation_run_id, code) and SQLite treats the empty string as an
ordinary key value, so the second blank row violates it, Complete rolls back,
and a run that had real advice in it lands as failed.

Pinned here rather than left to the application test alone: if this key ever
changes, the check upstream turns into dead weight and should be reconsidered
deliberately, not discovered by a failing insert in production.
*/
func TestRecommendationCompleteRejectsTwoBlankCodeTargets(t *testing.T) {
	portfolioRepo, repo := newRecommendationReposForTest(t)
	ctx := context.Background()
	const userID = "u1"
	portfolioID, err := portfolioRepo.Create(ctx, userID, domain.Portfolio{
		Name: "Core", CashAmount: 200, RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{{Code: "110011", Amount: 1000}},
	})
	if err != nil {
		t.Fatalf("portfolio create: %v", err)
	}
	runID, err := repo.Create(ctx, userID, portfolioID, domain.TriggeredByManual)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	err = repo.Complete(ctx, runID, domain.RecommendationRun{
		PortfolioID: portfolioID, TriggeredBy: domain.TriggeredByManual,
		RiskProfile: domain.RiskProfileBalanced, CashAmount: 200, TotalAssetAmount: 1200,
		Targets: []domain.RecommendationTarget{
			{Code: "110011", Name: "Fund A", TargetWeight: 0.5, Validated: true},
			{Code: "", Warning: "代码为空"},
			{Code: "", Warning: "代码为空"},
		},
	})
	if err == nil {
		t.Fatal("two blank-code targets were stored — if the key really allows this, the dedup in validateTargets is dead code")
	}
}
