package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

// CachedQuote is a single price observation read back from the cache.
type CachedQuote struct {
	ObservedAt int64
	Price      float64
	Quote      domain.AssetQuote
}

// RecentByCode returns up to limit most-recent observations for code, newest first.
// Rows whose stored quote has no usable numeric price are skipped.
func (r *MarketCacheRepository) RecentByCode(ctx context.Context, code string, limit int) ([]CachedQuote, error) {
	if limit <= 0 {
		limit = 10
	}
	type row struct {
		ObservedAt int64  `db:"observed_at"`
		QuoteJSON  string `db:"quote_json"`
	}
	var rows []row
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT observed_at, quote_json FROM market_data_cache WHERE code = ? ORDER BY observed_at DESC LIMIT ?`,
		code, limit); err != nil {
		return nil, fmt.Errorf("market cache recent: %w", err)
	}
	out := make([]CachedQuote, 0, len(rows))
	for _, row := range rows {
		var q domain.AssetQuote
		if err := json.Unmarshal([]byte(row.QuoteJSON), &q); err != nil {
			continue
		}
		price, ok := domain.QuotePrice(q)
		if !ok {
			continue
		}
		out = append(out, CachedQuote{ObservedAt: row.ObservedAt, Price: price, Quote: q})
	}
	return out, nil
}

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

// Prune deletes observations older than the given unix timestamp and returns
// how many rows went. Every read of this table wants the newest row for a
// code (RecentByCode with a limit of 1-2), so old observations are dead weight
// — and this table grows every time any page refreshes a quote.
func (r *MarketCacheRepository) Prune(ctx context.Context, before int64) (int64, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM market_data_cache WHERE observed_at < ?`, before)
	if err != nil {
		return 0, fmt.Errorf("market cache: prune: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, nil // driver didn't report a count; the delete still happened
	}
	return n, nil
}
