package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func TestMarketCacheRepository_Put(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	repo := NewMarketCacheRepository(conn)
	ctx := context.Background()

	q := domain.AssetQuote{Code: "AAPL", Name: "Apple", Source: "yahoo", Price: 190.5}
	if err := repo.Put(ctx, q, 1717200000); err != nil {
		t.Fatalf("Put: %v", err)
	}
	// idempotent on same (code, observed_at)
	if err := repo.Put(ctx, q, 1717200000); err != nil {
		t.Fatalf("Put idempotent: %v", err)
	}

	var count int
	if err := conn.GetContext(ctx, &count, `SELECT COUNT(*) FROM market_data_cache WHERE code = ?`, "AAPL"); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 cached row, got %d", count)
	}
}

func TestMarketCacheRepository_RecentByCode(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	repo := NewMarketCacheRepository(conn)
	ctx := context.Background()

	_ = repo.Put(ctx, domain.AssetQuote{Code: "AAPL", Price: 100}, 1000)
	_ = repo.Put(ctx, domain.AssetQuote{Code: "AAPL", Price: 110}, 2000)
	_ = repo.Put(ctx, domain.AssetQuote{Code: "AAPL", Price: 120}, 3000)
	_ = repo.Put(ctx, domain.AssetQuote{Code: "MSFT", Price: 50}, 2500)

	recent, err := repo.RecentByCode(ctx, "AAPL", 2)
	if err != nil {
		t.Fatalf("RecentByCode: %v", err)
	}
	if len(recent) != 2 {
		t.Fatalf("expected 2 recent, got %d", len(recent))
	}
	// newest first
	if recent[0].Price != 120 || recent[1].Price != 110 {
		t.Fatalf("unexpected recent prices: %+v", recent)
	}
	if recent[0].ObservedAt != 3000 {
		t.Fatalf("expected newest observed_at 3000, got %d", recent[0].ObservedAt)
	}
}

func TestMarketCacheRepository_Prune(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	repo := NewMarketCacheRepository(conn)
	ctx := context.Background()

	const day = int64(86400)
	now := int64(1800000000)
	for i, at := range []int64{now - 40*day, now - 31*day, now - 29*day, now - day, now} {
		q := domain.AssetQuote{Code: "AAPL", Name: "Apple", Source: "yahoo", Price: float64(100 + i)}
		if err := repo.Put(ctx, q, at); err != nil {
			t.Fatalf("Put: %v", err)
		}
	}

	deleted, err := repo.Prune(ctx, now-30*day)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if deleted != 2 {
		t.Fatalf("deleted %d rows, want the 2 older than the cutoff", deleted)
	}

	rows, err := repo.RecentByCode(ctx, "AAPL", 10)
	if err != nil {
		t.Fatalf("RecentByCode: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("kept %d rows, want 3", len(rows))
	}
	for _, row := range rows {
		if row.ObservedAt < now-30*day {
			t.Fatalf("a row older than the cutoff survived: %d", row.ObservedAt)
		}
	}
	// The newest observation — the one every read actually uses — must survive.
	if rows[0].ObservedAt != now {
		t.Fatalf("newest row = %d, want %d", rows[0].ObservedAt, now)
	}
}

func TestMarketCacheRepository_PruneKeepsEverythingWhenNothingIsOldEnough(t *testing.T) {
	conn, _ := db.Open(":memory:")
	defer conn.Close()
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	repo := NewMarketCacheRepository(conn)
	ctx := context.Background()
	if err := repo.Put(ctx, domain.AssetQuote{Code: "AAPL", Price: 1}, 1800000000); err != nil {
		t.Fatalf("Put: %v", err)
	}
	deleted, err := repo.Prune(ctx, 1700000000)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if deleted != 0 {
		t.Fatalf("deleted %d, want 0", deleted)
	}
}
