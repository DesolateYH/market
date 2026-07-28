package application

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

const (
	// quoteCacheFreshnessSec is how long a cached quote is good enough for a
	// dashboard-style read. Short enough to feel live, long enough that several
	// pages (and users) share one upstream call.
	quoteCacheFreshnessSec = 120
	// maxBatchQuoteCodes bounds one request; a browser asking for hundreds of
	// codes would otherwise fan out to hundreds of upstream fetches.
	maxBatchQuoteCodes = 60
	// batchQuoteConcurrency caps parallel upstream fetches per request.
	batchQuoteConcurrency = 6
	// batchQuoteBudget bounds the whole request. 60 codes 6-wide against a 10s
	// upstream timeout is 100s worst case, and the browser gives up at 30s — so
	// without this the work carries on for a response nobody will read. What
	// resolved in time is returned; the rest come back as failures the caller
	// can retry.
	batchQuoteBudget = 20 * time.Second
)

// QuoteCacheStore is the market-data cache (repository.MarketCacheRepository).
type QuoteCacheStore interface {
	RecentByCode(ctx context.Context, code string, limit int) ([]repository.CachedQuote, error)
	Put(ctx context.Context, quote domain.AssetQuote, observedAt int64) error
}

type QuoteBatchServiceArgs struct {
	Quotes QuoteFetcher
	Cache  QuoteCacheStore
	Config ConfigSource
}

// QuoteBatchService resolves many quotes in one call, sharing the market cache
// so a page with N holdings costs at most N upstream fetches every two minutes
// instead of N per page load.
type QuoteBatchService struct {
	quotes QuoteFetcher
	cache  QuoteCacheStore
	config ConfigSource
	now    func() time.Time
	budget time.Duration
}

func NewQuoteBatchService(args QuoteBatchServiceArgs) *QuoteBatchService {
	return &QuoteBatchService{
		quotes: args.Quotes, cache: args.Cache, config: args.Config,
		now: time.Now, budget: batchQuoteBudget,
	}
}

// Quotes returns the quotes it could resolve, keyed by the requested code, plus
// the codes that could not be fetched (sorted, for a stable response).
func (s *QuoteBatchService) Quotes(ctx context.Context, userID string, codes []string) (map[string]domain.AssetQuote, []string) {
	wanted := make([]string, 0, len(codes))
	seen := make(map[string]bool, len(codes))
	for _, raw := range codes {
		code := domain.NormalizeCode(strings.TrimSpace(raw))
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		wanted = append(wanted, code)
		if len(wanted) == maxBatchQuoteCodes {
			break
		}
	}
	if len(wanted) == 0 {
		return map[string]domain.AssetQuote{}, []string{}
	}

	var token string
	if s.config != nil {
		if cfg, err := s.config.GetAIConfig(ctx, userID); err == nil {
			token = cfg.TushareToken
		}
	}

	ctx, cancel := context.WithTimeout(ctx, s.budget)
	defer cancel()

	var mu sync.Mutex
	out := make(map[string]domain.AssetQuote, len(wanted))
	failed := make([]string, 0)

	sem := make(chan struct{}, batchQuoteConcurrency)
	var wg sync.WaitGroup
	for _, code := range wanted {
		wg.Add(1)
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			// Out of budget before this code even started.
			wg.Done()
			mu.Lock()
			failed = append(failed, code)
			mu.Unlock()
			continue
		}
		go func(code string) {
			defer wg.Done()
			defer func() { <-sem }()
			quote, err := s.one(ctx, code, token)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failed = append(failed, code)
				return
			}
			out[code] = quote
		}(code)
	}
	wg.Wait()
	sort.Strings(failed)
	return out, failed
}

func (s *QuoteBatchService) one(ctx context.Context, code, token string) (domain.AssetQuote, error) {
	if s.cache != nil {
		if rows, err := s.cache.RecentByCode(ctx, code, 1); err == nil && len(rows) > 0 {
			if s.now().Unix()-rows[0].ObservedAt <= quoteCacheFreshnessSec {
				return rows[0].Quote, nil
			}
		}
	}
	quote, err := s.quotes.Quote(ctx, code, token)
	if err != nil {
		return domain.AssetQuote{}, err
	}
	if s.cache != nil {
		_ = s.cache.Put(ctx, quote, s.now().Unix())
	}
	return quote, nil
}
