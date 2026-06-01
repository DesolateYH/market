package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

type MarketCacheRepository struct {
	db *sqlx.DB
}

func NewMarketCacheRepository(conn *sqlx.DB) *MarketCacheRepository {
	return &MarketCacheRepository{db: conn}
}

// Put stores a quote snapshot keyed by (code, observedAt). Re-inserting the same
// key is a no-op (INSERT OR IGNORE) so repeated runs in the same second don't error.
func (r *MarketCacheRepository) Put(ctx context.Context, quote domain.AssetQuote, observedAt int64) error {
	raw, err := json.Marshal(quote)
	if err != nil {
		return fmt.Errorf("market cache: marshal: %w", err)
	}
	if _, err := r.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO market_data_cache (code, observed_at, source, quote_json) VALUES (?, ?, ?, ?)`,
		quote.Code, observedAt, quote.Source, string(raw),
	); err != nil {
		return fmt.Errorf("market cache: insert: %w", err)
	}
	return nil
}
