package repository

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func snapshotRepoFixture(t *testing.T) (*PortfolioSnapshotRepository, *PortfolioRepository, context.Context) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx := context.Background()
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewPortfolioSnapshotRepository(conn), NewPortfolioRepository(conn), ctx
}

func seedPortfolio(t *testing.T, repo *PortfolioRepository, ctx context.Context, userID, name string) string {
	t.Helper()
	id, err := repo.Create(ctx, userID, domain.Portfolio{Name: name, Holdings: []domain.Holding{{Code: "600519", Amount: 1000}}})
	if err != nil {
		t.Fatalf("Create portfolio: %v", err)
	}
	return id
}

func aSnapshot(userID, portfolioID, tradeDate string, observedAt int64, value float64) PortfolioSnapshot {
	return PortfolioSnapshot{
		UserID:      userID,
		PortfolioID: portfolioID,
		TradeDate:   tradeDate,
		ObservedAt:  time.Unix(observedAt, 0).UTC(),
		TotalValue:  value,
		CashAmount:  100,
		Holdings:    []domain.AnalyzedHolding{{Code: "600519", Amount: value, Quote: domain.AssetQuote{Code: "600519", Price: 10}}},
	}
}

func TestPortfolioSnapshotRepository_UpsertOneRowPerDay(t *testing.T) {
	repo, portfolios, ctx := snapshotRepoFixture(t)
	pid := seedPortfolio(t, portfolios, ctx, "u1", "组合A")

	if err := repo.Upsert(ctx, aSnapshot("u1", pid, "2026-03-02", 1000, 5000)); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	// Same day again: the day's value is corrected, not duplicated.
	if err := repo.Upsert(ctx, aSnapshot("u1", pid, "2026-03-02", 2000, 5500)); err != nil {
		t.Fatalf("Upsert again: %v", err)
	}
	if err := repo.Upsert(ctx, aSnapshot("u1", pid, "2026-03-03", 3000, 6000)); err != nil {
		t.Fatalf("Upsert next day: %v", err)
	}

	got, err := repo.ListSince(ctx, "u1", pid, 0)
	if err != nil {
		t.Fatalf("ListSince: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 daily rows, got %d", len(got))
	}
	if got[0].TotalValue != 5500 {
		t.Fatalf("the second write should have replaced the day's value, got %v", got[0].TotalValue)
	}
	if !got[0].ObservedAt.Before(got[1].ObservedAt) {
		t.Fatal("expected oldest first")
	}
	if len(got[0].Holdings) != 1 || got[0].Holdings[0].Code != "600519" {
		t.Fatalf("holdings did not survive the round trip: %+v", got[0].Holdings)
	}
	if got[0].CashAmount != 100 {
		t.Fatalf("cash = %v, want 100", got[0].CashAmount)
	}
}

func TestPortfolioSnapshotRepository_ListSinceFiltersAndScopes(t *testing.T) {
	repo, portfolios, ctx := snapshotRepoFixture(t)
	mine := seedPortfolio(t, portfolios, ctx, "u1", "我的")
	theirs := seedPortfolio(t, portfolios, ctx, "u2", "别人的")

	for _, s := range []PortfolioSnapshot{
		aSnapshot("u1", mine, "2026-03-01", 1000, 100),
		aSnapshot("u1", mine, "2026-03-02", 2000, 200),
		aSnapshot("u2", theirs, "2026-03-02", 2000, 999),
	} {
		if err := repo.Upsert(ctx, s); err != nil {
			t.Fatalf("Upsert: %v", err)
		}
	}

	got, err := repo.ListSince(ctx, "u1", mine, 1500)
	if err != nil {
		t.Fatalf("ListSince: %v", err)
	}
	if len(got) != 1 || got[0].TotalValue != 200 {
		t.Fatalf("since-filter returned %+v", got)
	}

	// Another account's portfolio id must not leak, even with the right id.
	other, err := repo.ListSince(ctx, "u1", theirs, 0)
	if err != nil {
		t.Fatalf("ListSince other: %v", err)
	}
	if len(other) != 0 {
		t.Fatalf("expected no rows for another account's portfolio, got %d", len(other))
	}
}

func TestPortfolioSnapshotRepository_DeletedPortfolioTakesItsSnapshots(t *testing.T) {
	repo, portfolios, ctx := snapshotRepoFixture(t)
	pid := seedPortfolio(t, portfolios, ctx, "u1", "组合A")
	if err := repo.Upsert(ctx, aSnapshot("u1", pid, "2026-03-02", 1000, 5000)); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	if err := portfolios.Delete(ctx, "u1", pid); err != nil {
		t.Fatalf("Delete portfolio: %v", err)
	}
	got, err := repo.ListSince(ctx, "u1", pid, 0)
	if err != nil {
		t.Fatalf("ListSince: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("snapshots outlived their portfolio: %d rows", len(got))
	}
}

func TestPortfolioSnapshotRepository_LatestTradeDate(t *testing.T) {
	repo, portfolios, ctx := snapshotRepoFixture(t)
	pid := seedPortfolio(t, portfolios, ctx, "u1", "组合A")

	if _, ok, err := repo.LatestTradeDate(ctx, pid); err != nil || ok {
		t.Fatalf("expected no latest date yet (ok=%v err=%v)", ok, err)
	}
	for _, d := range []string{"2026-03-01", "2026-03-03", "2026-03-02"} {
		if err := repo.Upsert(ctx, aSnapshot("u1", pid, d, 1000, 100)); err != nil {
			t.Fatalf("Upsert %s: %v", d, err)
		}
	}
	date, ok, err := repo.LatestTradeDate(ctx, pid)
	if err != nil || !ok {
		t.Fatalf("LatestTradeDate: ok=%v err=%v", ok, err)
	}
	if date != "2026-03-03" {
		t.Fatalf("latest = %q, want 2026-03-03", date)
	}
}
