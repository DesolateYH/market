package marketdata

import (
	"context"
	"sync"
	"time"

	"market-backend/internal/domain"
)

// FundNavSource is the uncached provider (Provider.FundNavHistory).
type FundNavSource interface {
	FundNavHistory(ctx context.Context, code string) ([]domain.FundNetValuePoint, error)
}

// CachingFundNavHistory memoizes a fund's net-value history for a short window.
//
// The pingzhongdata feed is ~400KB per fund and carries the fund's whole life,
// of which one new bar appears per trading day. A backtest walks every pick of a
// run, and consecutive runs in the same industry recommend largely the same
// funds — without this, re-opening a backtest page refetches all of it.
type CachingFundNavHistory struct {
	inner FundNavSource
	ttl   time.Duration
	now   func() time.Time

	mu      sync.Mutex
	entries map[string]fundNavCacheEntry
}

type fundNavCacheEntry struct {
	series    []domain.FundNetValuePoint
	fetchedAt time.Time
}

func NewCachingFundNavHistory(inner FundNavSource, ttl time.Duration) *CachingFundNavHistory {
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	return &CachingFundNavHistory{
		inner:   inner,
		ttl:     ttl,
		now:     time.Now,
		entries: map[string]fundNavCacheEntry{},
	}
}

// FundNavHistory serves from the cache while the held series is fresh. Unlike
// index history there is no bars argument to widen: the series is always the
// fund's full history, so a hit can never be too short.
func (c *CachingFundNavHistory) FundNavHistory(ctx context.Context, code string) ([]domain.FundNetValuePoint, error) {
	if hit, ok := c.lookup(code); ok {
		return hit, nil
	}
	series, err := c.inner.FundNavHistory(ctx, code)
	if err != nil {
		// Never cache a failure: it would keep every pick of this fund
		// unevaluated for the whole window instead of just this attempt.
		return nil, err
	}
	c.store(code, series)
	return copyNavPoints(series), nil
}

func (c *CachingFundNavHistory) lookup(code string) ([]domain.FundNetValuePoint, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[code]
	if !ok || c.now().Sub(entry.fetchedAt) > c.ttl {
		return nil, false
	}
	return copyNavPoints(entry.series), true
}

func (c *CachingFundNavHistory) store(code string, series []domain.FundNetValuePoint) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[code] = fundNavCacheEntry{series: copyNavPoints(series), fetchedAt: c.now()}
}

// copyNavPoints keeps the cache's own slice private, for the same reason
// copyCloses does: callers are free to sort or trim what they are handed.
func copyNavPoints(in []domain.FundNetValuePoint) []domain.FundNetValuePoint {
	out := make([]domain.FundNetValuePoint, len(in))
	copy(out, in)
	return out
}
