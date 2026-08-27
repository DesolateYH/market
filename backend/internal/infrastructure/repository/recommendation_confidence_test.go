package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

/*
Confidence and the entry net value survive a round trip, and absent stays absent.

The second half is the whole reason both are pointers. A target written before
this field existed has no confidence, and a nil that comes back as a pointer to
zero would claim the model said "no conviction whatsoever". For entry_nav a zero
is worse than a claim: the settlement that will read it divides by it, and would
report a fund it cannot evaluate as a +∞% triumph.

is_new_sector is here because it was computed and then dropped — absent from the
INSERT, the SELECT and the 006 schema — so the 新领域 badge vanished the moment a
run was re-read.
*/
func TestRecommendationTargetsRoundTripConfidenceAndEntryNav(t *testing.T) {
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

	confidence := 85
	nav := 1.2345
	if err := repo.Complete(ctx, runID, domain.RecommendationRun{
		PortfolioID: portfolioID, TriggeredBy: domain.TriggeredByManual,
		RiskProfile: domain.RiskProfileBalanced, CashAmount: 200, TotalAssetAmount: 1200,
		Targets: []domain.RecommendationTarget{
			{
				Code: "110011", Name: "Fund A", TargetWeight: 0.5, Reason: "core", Validated: true,
				Confidence: &confidence, EntryNav: &nav, EntryNavDate: "2026-08-27",
				IsNew: true, IsNewSector: true,
			},
			{Code: "110022", Name: "Fund B", TargetWeight: 0.2, Reason: "hedge", Validated: true},
		},
	}); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	got, err := repo.Get(ctx, userID, runID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(got.Targets) != 2 {
		t.Fatalf("expected 2 targets, got %d", len(got.Targets))
	}
	full, bare := got.Targets[0], got.Targets[1]

	if full.Confidence == nil || *full.Confidence != 85 {
		t.Fatalf("confidence = %v, want 85", full.Confidence)
	}
	if full.EntryNav == nil || *full.EntryNav != 1.2345 {
		t.Fatalf("entry_nav = %v, want 1.2345", full.EntryNav)
	}
	if full.EntryNavDate != "2026-08-27" {
		t.Fatalf("entry_nav_date = %q", full.EntryNavDate)
	}
	if !full.IsNewSector {
		t.Fatal("is_new_sector did not survive the round trip — the 新领域 badge disappears on reload")
	}

	if bare.Confidence != nil {
		t.Fatalf("an absent confidence came back as %v — nil must stay nil, not become a pointer to 0", *bare.Confidence)
	}
	if bare.EntryNav != nil {
		t.Fatalf("an absent entry_nav came back as %v — a zero net value would be divided by later", *bare.EntryNav)
	}
	if bare.EntryNavDate != "" {
		t.Fatalf("entry_nav_date = %q, want empty", bare.EntryNavDate)
	}
	if bare.IsNewSector {
		t.Fatal("is_new_sector should be false for a target that never set it")
	}
}
