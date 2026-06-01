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
