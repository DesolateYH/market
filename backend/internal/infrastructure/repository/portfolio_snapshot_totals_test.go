package repository

import (
	"testing"
)

func TestPortfolioSnapshotRepository_DailyTotalsSumAcrossPortfolios(t *testing.T) {
	repo, portfolios, ctx := snapshotRepoFixture(t)
	a := seedPortfolio(t, portfolios, ctx, "u1", "组合A")
	b := seedPortfolio(t, portfolios, ctx, "u1", "组合B")
	other := seedPortfolio(t, portfolios, ctx, "u2", "别人的")

	for _, s := range []PortfolioSnapshot{
		aSnapshot("u1", a, "2026-03-02", 1000, 100),
		aSnapshot("u1", b, "2026-03-02", 1000, 200),
		aSnapshot("u1", a, "2026-03-03", 2000, 150),
		aSnapshot("u2", other, "2026-03-02", 1000, 9999),
	} {
		if err := repo.Upsert(ctx, s); err != nil {
			t.Fatalf("Upsert: %v", err)
		}
	}

	got, err := repo.DailyTotals(ctx, "u1", 0)
	if err != nil {
		t.Fatalf("DailyTotals: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected one row per day, got %+v", got)
	}
	if got[0].TradeDate != "2026-03-02" || got[0].TotalValue != 300 {
		t.Fatalf("day 1 = %+v, want 2026-03-02 / 300", got[0])
	}
	// Only A recorded on the 3rd, so that day is A alone — no other account's
	// value and no stale carry-forward.
	if got[1].TradeDate != "2026-03-03" || got[1].TotalValue != 150 {
		t.Fatalf("day 2 = %+v, want 2026-03-03 / 150", got[1])
	}
	if got[0].PortfolioCount != 2 || got[1].PortfolioCount != 1 {
		t.Fatalf("portfolio counts = %d, %d; want 2, 1", got[0].PortfolioCount, got[1].PortfolioCount)
	}
}

func TestPortfolioSnapshotRepository_DailyTotalsHonourSince(t *testing.T) {
	repo, portfolios, ctx := snapshotRepoFixture(t)
	pid := seedPortfolio(t, portfolios, ctx, "u1", "组合A")
	for _, s := range []PortfolioSnapshot{
		aSnapshot("u1", pid, "2026-03-01", 1000, 100),
		aSnapshot("u1", pid, "2026-03-02", 2000, 200),
	} {
		if err := repo.Upsert(ctx, s); err != nil {
			t.Fatalf("Upsert: %v", err)
		}
	}
	got, err := repo.DailyTotals(ctx, "u1", 1500)
	if err != nil {
		t.Fatalf("DailyTotals: %v", err)
	}
	if len(got) != 1 || got[0].TradeDate != "2026-03-02" {
		t.Fatalf("since-filter returned %+v", got)
	}
}

func TestPortfolioSnapshotRepository_DailyTotalsEmptyForANewAccount(t *testing.T) {
	repo, _, ctx := snapshotRepoFixture(t)
	got, err := repo.DailyTotals(ctx, "nobody", 0)
	if err != nil {
		t.Fatalf("DailyTotals: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected no rows, got %+v", got)
	}
}
