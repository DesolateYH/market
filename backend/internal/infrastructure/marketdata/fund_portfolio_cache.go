package marketdata

import (
	"context"
	"sync"
	"time"

	"market-backend/internal/domain"
)

// FundPortfolioSource is the uncached provider.
type FundPortfolioSource interface {
	FundPortfolio(ctx context.Context, code string) (domain.FundPortfolio, error)
}

// FundPortfolioTTL is how long a disclosure stays fresh in the cache.
//
// Funds disclose quarterly, so a week-old copy is the same copy. The cache is
// here to stop a ten-fund portfolio from hitting EastMoney ten times on every
// page load, not to keep up with data that does not move.
const FundPortfolioTTL = 7 * 24 * time.Hour

// FundPortfolioConcurrency bounds how many funds are resolved at once.
const FundPortfolioConcurrency = 4

// CachingFundPortfolio memoizes disclosures per fund code.
type CachingFundPortfolio struct {
	inner FundPortfolioSource
	ttl   time.Duration
	now   func() time.Time

	mu      sync.Mutex
	entries map[string]fundPortfolioEntry
}

type fundPortfolioEntry struct {
	value     domain.FundPortfolio
	fetchedAt time.Time
}

func NewCachingFundPortfolio(inner FundPortfolioSource, ttl time.Duration) *CachingFundPortfolio {
	if ttl <= 0 {
		ttl = FundPortfolioTTL
	}
	return &CachingFundPortfolio{
		inner:   inner,
		ttl:     ttl,
		now:     time.Now,
		entries: map[string]fundPortfolioEntry{},
	}
}

func (c *CachingFundPortfolio) FundPortfolio(ctx context.Context, code string) (domain.FundPortfolio, error) {
	normalized := domain.NormalizeCode(code)
	c.mu.Lock()
	entry, ok := c.entries[normalized]
	if ok && c.now().Sub(entry.fetchedAt) <= c.ttl {
		hit := copyFundPortfolio(entry.value)
		c.mu.Unlock()
		return hit, nil
	}
	c.mu.Unlock()

	fetched, err := c.inner.FundPortfolio(ctx, normalized)
	if err != nil {
		// Never cache a failure: a fund that was briefly unreachable would
		// otherwise stay invisible in the look-through for a whole week.
		return domain.FundPortfolio{}, err
	}
	c.mu.Lock()
	c.entries[normalized] = fundPortfolioEntry{value: copyFundPortfolio(fetched), fetchedAt: c.now()}
	c.mu.Unlock()
	return fetched, nil
}

func copyFundPortfolio(in domain.FundPortfolio) domain.FundPortfolio {
	out := in
	out.Holdings = append([]domain.FundHolding(nil), in.Holdings...)
	return out
}

// FundPortfolios resolves many codes at once. It is the batch face of the
// cache, so the application layer depends on one small interface instead of on
// this package's free function.
func (c *CachingFundPortfolio) FundPortfolios(ctx context.Context, codes []string, budget time.Duration) (map[string]domain.FundPortfolio, map[string]string) {
	return FetchFundPortfolios(ctx, c, codes, budget)
}

// FetchFundPortfolios resolves many codes concurrently and reports, per code,
// either a disclosure or the reason there is none.
//
// It never returns an error: one unreachable fund must degrade to "this one
// could not be seen through", not to a portfolio-wide failure. The caller feeds
// the reasons straight into LookThrough, which keeps that money out of the
// coverage denominator.
func FetchFundPortfolios(ctx context.Context, source FundPortfolioSource, codes []string, budget time.Duration) (map[string]domain.FundPortfolio, map[string]string) {
	disclosures := map[string]domain.FundPortfolio{}
	reasons := map[string]string{}
	if len(codes) == 0 {
		return disclosures, reasons
	}
	if budget <= 0 {
		budget = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()

	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, FundPortfolioConcurrency)
	for _, code := range codes {
		normalized := domain.NormalizeCode(code)
		if normalized == "" {
			continue
		}
		wg.Add(1)
		go func(fundCode string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			portfolio, err := source.FundPortfolio(ctx, fundCode)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				reasons[fundCode] = err.Error()
				return
			}
			disclosures[fundCode] = portfolio
		}(normalized)
	}
	wg.Wait()
	return disclosures, reasons
}
