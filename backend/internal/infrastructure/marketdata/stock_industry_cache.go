package marketdata

import (
	"context"
	"errors"
	"sync"
	"time"

	"market-backend/internal/domain"
)

// StockIndustrySource is the uncached provider.
type StockIndustrySource interface {
	StockIndustry(ctx context.Context, code string) (domain.StockIndustry, error)
}

// StockIndustryTTL is how long a classification stays fresh.
//
// A listed company changes industry board about never; the cache is here so that
// looking through a ten-fund portfolio does not ask EastMoney about the same
// hundred stocks on every page load.
const StockIndustryTTL = 7 * 24 * time.Hour

// StockIndustryConcurrency bounds how many codes are classified at once. Same
// reasoning as the fund disclosures: enough not to serialise, few enough not to
// look like a scrape.
const StockIndustryConcurrency = 6

// CachingStockIndustry memoizes classifications per code.
type CachingStockIndustry struct {
	inner StockIndustrySource
	ttl   time.Duration
	now   func() time.Time

	mu      sync.Mutex
	entries map[string]stockIndustryEntry
}

type stockIndustryEntry struct {
	value domain.StockIndustry
	// unclassified records "there is no industry for this code" — a fact, not a
	// failure, and so worth remembering. reason is the provider's own wording:
	// "listed but files under no industry" (an index ETF) and "this board does
	// not carry the code" (a HK or US name) are different things to tell the
	// user, and rebuilding a generic message here erased that difference.
	unclassified bool
	reason       string
	fetchedAt    time.Time
}

func NewCachingStockIndustry(inner StockIndustrySource, ttl time.Duration) *CachingStockIndustry {
	if ttl <= 0 {
		ttl = StockIndustryTTL
	}
	return &CachingStockIndustry{
		inner:   inner,
		ttl:     ttl,
		now:     time.Now,
		entries: map[string]stockIndustryEntry{},
	}
}

func (c *CachingStockIndustry) StockIndustry(ctx context.Context, code string) (domain.StockIndustry, error) {
	normalized := domain.NormalizeCode(code)
	c.mu.Lock()
	entry, ok := c.entries[normalized]
	if ok && c.now().Sub(entry.fetchedAt) <= c.ttl {
		c.mu.Unlock()
		if entry.unclassified {
			return domain.StockIndustry{}, unclassified(entry.reason)
		}
		return entry.value, nil
	}
	c.mu.Unlock()

	fetched, err := c.inner.StockIndustry(ctx, normalized)
	if err != nil {
		// Only the "no industry" answer is remembered. A timeout or an upstream
		// blip must not leave a real holding uncategorised for a week.
		if errors.Is(err, domain.ErrUnclassifiedCode) {
			c.mu.Lock()
			c.entries[normalized] = stockIndustryEntry{unclassified: true, reason: err.Error(), fetchedAt: c.now()}
			c.mu.Unlock()
		}
		return domain.StockIndustry{}, err
	}
	c.mu.Lock()
	c.entries[normalized] = stockIndustryEntry{value: fetched, fetchedAt: c.now()}
	c.mu.Unlock()
	return fetched, nil
}

// unclassified replays a remembered answer with its original wording, still
// unwrapping to ErrUnclassifiedCode so callers can tell it from a failure.
func unclassified(reason string) error {
	return &unclassifiedError{reason: reason}
}

type unclassifiedError struct{ reason string }

func (e *unclassifiedError) Error() string { return e.reason }
func (e *unclassifiedError) Unwrap() error { return domain.ErrUnclassifiedCode }

// StockIndustries classifies many codes at once, answering with an industry or a
// reason for every one of them.
//
// It returns no error on purpose: one code the board cannot answer for is a gap
// in the mix — reported as uncategorised money — not a failure of the whole mix.
func (c *CachingStockIndustry) StockIndustries(ctx context.Context, codes []string, budget time.Duration) (map[string]domain.StockIndustry, map[string]string) {
	industries := map[string]domain.StockIndustry{}
	reasons := map[string]string{}
	if len(codes) == 0 {
		return industries, reasons
	}
	if budget <= 0 {
		budget = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()

	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, StockIndustryConcurrency)
	for _, code := range codes {
		normalized := domain.NormalizeCode(code)
		if normalized == "" {
			continue
		}
		wg.Add(1)
		go func(stockCode string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			industry, err := c.StockIndustry(ctx, stockCode)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				reasons[stockCode] = err.Error()
				return
			}
			industries[stockCode] = industry
		}(normalized)
	}
	wg.Wait()
	return industries, reasons
}
