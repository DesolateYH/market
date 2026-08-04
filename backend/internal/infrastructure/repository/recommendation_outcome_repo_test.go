package repository

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

// newOutcomeTestDB seeds a user and one completed industry run to hang outcomes
// off, since the outcome row references the run.
func newOutcomeTestDB(t *testing.T) (*RecommendationOutcomeRepository, *IndustryRunRepository, string) {
	t.Helper()
	runs := newIndustryTestDB(t)
	ctx := context.Background()
	if _, err := runs.db.ExecContext(ctx,
		`INSERT INTO app_user (id, name, password_hash, role, created_at, updated_at) VALUES (?, ?, 'h', 'user', 0, 0)`,
		"u2", "u2"); err != nil {
		t.Fatalf("seed second user: %v", err)
	}
	runID, err := runs.Create(ctx, "u1", domain.Industry{Key: "baijiu", Label: "食品饮料/白酒"})
	if err != nil {
		t.Fatalf("create run: %v", err)
	}
	return NewRecommendationOutcomeRepository(runs.db), runs, runID
}

func sampleOutcome(runID string, ret float64) RecommendationOutcome {
	return RecommendationOutcome{
		UserID: "u1", RunID: runID, Code: "161725", HorizonDays: 30,
		EntryTradeDate: "2026-06-01", EntryNav: 2.0,
		EvalTradeDate: "2026-07-14", EvalNav: 2.0 * (1 + ret/100),
		ReturnPct:  ret,
		ComputedAt: time.Unix(1_785_000_000, 0).UTC(),
	}
}

func TestRecommendationOutcomeUpsertIsIdempotent(t *testing.T) {
	repo, _, runID := newOutcomeTestDB(t)
	ctx := context.Background()

	if err := repo.Upsert(ctx, sampleOutcome(runID, 5)); err != nil {
		t.Fatalf("first upsert: %v", err)
	}
	// Recomputing must correct the row, not add a second one — otherwise every
	// page load doubles the sample and the average drifts toward whichever
	// horizon was viewed most.
	if err := repo.Upsert(ctx, sampleOutcome(runID, 7.5)); err != nil {
		t.Fatalf("second upsert: %v", err)
	}

	got, err := repo.ListByRun(ctx, "u1", runID, 30)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("rows = %d, want 1 after recomputation", len(got))
	}
	if got[0].ReturnPct != 7.5 || got[0].EvalTradeDate != "2026-07-14" {
		t.Fatalf("row not corrected: %+v", got[0])
	}
	if got[0].ComputedAt.Unix() != 1_785_000_000 {
		t.Fatalf("computed_at = %v", got[0].ComputedAt)
	}
}

// The same pick over a different horizon is a different measurement, not a
// correction of the first.
func TestRecommendationOutcomeKeepsHorizonsApart(t *testing.T) {
	repo, _, runID := newOutcomeTestDB(t)
	ctx := context.Background()

	thirty := sampleOutcome(runID, 5)
	ninety := sampleOutcome(runID, 12)
	ninety.HorizonDays = 90
	for _, o := range []RecommendationOutcome{thirty, ninety} {
		if err := repo.Upsert(ctx, o); err != nil {
			t.Fatalf("upsert: %v", err)
		}
	}

	got, err := repo.ListByRun(ctx, "u1", runID, 30)
	if err != nil {
		t.Fatalf("list 30: %v", err)
	}
	if len(got) != 1 || got[0].ReturnPct != 5 {
		t.Fatalf("30-day rows = %+v", got)
	}
	got, err = repo.ListByRun(ctx, "u1", runID, 90)
	if err != nil {
		t.Fatalf("list 90: %v", err)
	}
	if len(got) != 1 || got[0].ReturnPct != 12 {
		t.Fatalf("90-day rows = %+v", got)
	}
}

func TestRecommendationOutcomeIsScopedToItsOwner(t *testing.T) {
	repo, _, runID := newOutcomeTestDB(t)
	ctx := context.Background()
	if err := repo.Upsert(ctx, sampleOutcome(runID, 5)); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	// Both ids on every read: the run id alone would leak one account's results
	// into another's page.
	got, err := repo.ListByRun(ctx, "u2", runID, 30)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("another account read %d rows", len(got))
	}
}

// Outcomes must outlive replaceIndustryPicks, which DELETEs and re-INSERTs every
// pick row on each Complete. Anything stored on the pick would be wiped.
func TestRecommendationOutcomeSurvivesAPickRewrite(t *testing.T) {
	repo, runs, runID := newOutcomeTestDB(t)
	ctx := context.Background()
	nav := 2.0
	run := domain.IndustryFundRun{Picks: []domain.IndustryFundPick{
		{Code: "161725", Name: "白酒A", EntryNav: &nav, EntryNavDate: "2026-06-01"},
	}}
	if err := runs.Complete(ctx, runID, run); err != nil {
		t.Fatalf("complete: %v", err)
	}
	if err := repo.Upsert(ctx, sampleOutcome(runID, 5)); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	if err := runs.Complete(ctx, runID, run); err != nil {
		t.Fatalf("re-complete: %v", err)
	}

	got, err := repo.ListByRun(ctx, "u1", runID, 30)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("outcome lost when the picks were rewritten: %d rows", len(got))
	}
}
