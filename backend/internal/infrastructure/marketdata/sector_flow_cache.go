package marketdata

import (
	"context"
	"sync"
	"time"

	"market-backend/internal/domain"
)

// SectorFlowSource is the uncached provider (SectorFlowProvider).
type SectorFlowSource interface {
	SectorFlows(ctx context.Context) (domain.MarketContext, error)
}

// CachingSectorFlow memoizes the sector flow board for a short window. Every
// recommendation run asks for the same two upstream pages; a burst of industry
// runs (the UI offers twelve industries) must not turn into a burst of
// EastMoney requests.
type CachingSectorFlow struct {
	inner SectorFlowSource
	ttl   time.Duration
	now   func() time.Time

	mu        sync.Mutex
	cached    domain.MarketContext
	fetchedAt time.Time
	has       bool
}

func NewCachingSectorFlow(inner SectorFlowSource, ttl time.Duration) *CachingSectorFlow {
	if ttl <= 0 {
		ttl = 15 * time.Minute
	}
	return &CachingSectorFlow{inner: inner, ttl: ttl, now: time.Now}
}

func (c *CachingSectorFlow) SectorFlows(ctx context.Context) (domain.MarketContext, error) {
	c.mu.Lock()
	if c.has && c.now().Sub(c.fetchedAt) <= c.ttl {
		hit := copyMarketContext(c.cached)
		c.mu.Unlock()
		return hit, nil
	}
	c.mu.Unlock()

	flows, err := c.inner.SectorFlows(ctx)
	if err != nil {
		// Never cache a failure: the next run should get a fresh chance instead
		// of a whole window without 资金面 signal.
		return domain.MarketContext{}, err
	}
	c.mu.Lock()
	c.cached = copyMarketContext(flows)
	c.fetchedAt = c.now()
	c.has = true
	c.mu.Unlock()
	return flows, nil
}

// copyMarketContext keeps the cache's slices private to it.
func copyMarketContext(in domain.MarketContext) domain.MarketContext {
	out := in
	out.TopInflows = append([]domain.SectorFlow(nil), in.TopInflows...)
	out.TopOutflows = append([]domain.SectorFlow(nil), in.TopOutflows...)
	return out
}
