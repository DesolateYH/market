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

// QuoteBatch is one batched read: the quotes that resolved, keyed by the
// requested code, and the requested codes that came back without one. The
// latter are two lists because they ask the caller for different things.
type QuoteBatch struct {
	Quotes map[string]domain.AssetQuote
	// Failed were attempted and did not arrive — an upstream error, or the
	// request's own budget running out first. Asking again may well work.
	// Sorted, because goroutine completion order is not a stable response.
	Failed []string
	// Skipped were never attempted: the request was longer than
	// maxBatchQuoteCodes. Re-sending the same list skips the same tail every
	// time, so these only resolve if the caller splits the batch — which is why
	// they are kept out of Failed, where a "retry" button would loop on them
	// forever. In request order, which is already stable.
	Skipped []string
}

// Quotes returns the quotes it could resolve, keyed by the requested code, plus
// every requested code that came back without one (sorted, for a stable
// response). Callers that need to know why — retryable failure, or over the
// per-request cap — use Resolve.
func (s *QuoteBatchService) Quotes(ctx context.Context, userID string, codes []string) (map[string]domain.AssetQuote, []string) {
	batch := s.Resolve(ctx, userID, codes)
	// The union of both kinds: this list answers "which codes have no price",
	// and both kinds answer yes. Leaving either out would put a requested code
	// in neither return value, which is how the over-cap tail used to vanish.
	unresolved := make([]string, 0, len(batch.Failed)+len(batch.Skipped))
	unresolved = append(unresolved, batch.Failed...)
	unresolved = append(unresolved, batch.Skipped...)
	sort.Strings(unresolved)
	return batch.Quotes, unresolved
}

// Resolve is Quotes with the two kinds of miss kept apart; see QuoteBatch.
func (s *QuoteBatchService) Resolve(ctx context.Context, userID string, codes []string) QuoteBatch {
	wanted := make([]string, 0, len(codes))
	skipped := make([]string, 0)
	seen := make(map[string]bool, len(codes))
	for _, raw := range codes {
		code := domain.NormalizeCode(strings.TrimSpace(raw))
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		if len(wanted) == maxBatchQuoteCodes {
			// Name what the cap left out. Dropping it made an 80-holding page
			// look like 20 codes simply have no market data.
			skipped = append(skipped, code)
			continue
		}
		wanted = append(wanted, code)
	}
	if len(wanted) == 0 {
		return QuoteBatch{Quotes: map[string]domain.AssetQuote{}, Failed: []string{}, Skipped: skipped}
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
	return QuoteBatch{Quotes: out, Failed: failed, Skipped: skipped}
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
