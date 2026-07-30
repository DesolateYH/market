package marketdata

import (
	"context"
	"sync"
	"time"

	"market-backend/internal/domain"
)

// IndexHistorySource is the uncached provider (IndexHistoryProvider).
type IndexHistorySource interface {
	DailyCloses(ctx context.Context, symbol string, bars int) ([]domain.IndexClose, error)
}

// CachingIndexHistory memoizes an index's daily closes for a short window.
//
// Daily closes change once a day, but every performance page load asked the
// exchange for them again — and once the portfolio detail tab started showing the
// comparison too, opening one portfolio cost two upstream fetches of identical
// data. The market cache already does this for quotes; index history had nothing.
type CachingIndexHistory struct {
	inner IndexHistorySource
	ttl   time.Duration
	now   func() time.Time

	mu      sync.Mutex
	entries map[string]indexCacheEntry
}

type indexCacheEntry struct {
	closes    []domain.IndexClose
	bars      int
	fetchedAt time.Time
}

func NewCachingIndexHistory(inner IndexHistorySource, ttl time.Duration) *CachingIndexHistory {
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	return &CachingIndexHistory{
		inner:   inner,
		ttl:     ttl,
		now:     time.Now,
		entries: map[string]indexCacheEntry{},
	}
}

// DailyCloses serves from the cache when the held slice is fresh and reaches at
// least as far back as asked. A wider request refetches: the cached slice does
// not go back far enough, and serving it would silently shorten the comparison.
func (c *CachingIndexHistory) DailyCloses(ctx context.Context, symbol string, bars int) ([]domain.IndexClose, error) {
	if hit, ok := c.lookup(symbol, bars); ok {
		return hit, nil
	}
	closes, err := c.inner.DailyCloses(ctx, symbol, bars)
	if err != nil {
		// Never cache a failure: it would keep the comparison broken for the whole
		// window instead of just this request.
		return nil, err
	}
	c.store(symbol, bars, closes)
	return copyCloses(closes), nil
}

func (c *CachingIndexHistory) lookup(symbol string, bars int) ([]domain.IndexClose, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[symbol]
	if !ok || entry.bars < bars || c.now().Sub(entry.fetchedAt) > c.ttl {
		return nil, false
	}
	return copyCloses(entry.closes), true
}

func (c *CachingIndexHistory) store(symbol string, bars int, closes []domain.IndexClose) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[symbol] = indexCacheEntry{closes: copyCloses(closes), bars: bars, fetchedAt: c.now()}
}

// copyCloses keeps the cache's own slice private: callers sort what they are
// given (alignBenchmark does), which would reorder the cached entry in place.
func copyCloses(in []domain.IndexClose) []domain.IndexClose {
	out := make([]domain.IndexClose, len(in))
	copy(out, in)
	return out
}
