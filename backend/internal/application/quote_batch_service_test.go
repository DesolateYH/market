package application

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type batchQuotes struct {
	byCode map[string]domain.AssetQuote
	calls  int32
	mu     sync.Mutex
	token  string
}

func (b *batchQuotes) Quote(_ context.Context, code, token string) (domain.AssetQuote, error) {
	atomic.AddInt32(&b.calls, 1)
	b.mu.Lock()
	b.token = token
	b.mu.Unlock()
	q, ok := b.byCode[code]
	if !ok {
		return domain.AssetQuote{}, errors.New("not found")
	}
	return q, nil
}

type batchCache struct {
	mu   sync.Mutex
	rows map[string]repository.CachedQuote
	puts int32
}

func (c *batchCache) RecentByCode(_ context.Context, code string, _ int) ([]repository.CachedQuote, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if row, ok := c.rows[code]; ok {
		return []repository.CachedQuote{row}, nil
	}
	return nil, nil
}

func (c *batchCache) Put(_ context.Context, quote domain.AssetQuote, observedAt int64) error {
	atomic.AddInt32(&c.puts, 1)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rows == nil {
		c.rows = map[string]repository.CachedQuote{}
	}
	c.rows[quote.Code] = repository.CachedQuote{Quote: quote, ObservedAt: observedAt}
	return nil
}

type batchConfig struct{ token string }

func (b batchConfig) GetAIConfig(_ context.Context, _ string) (domain.AIConfig, error) {
	return domain.AIConfig{TushareToken: b.token}, nil
}
func (b batchConfig) GetSourceConfig(_ context.Context) (domain.SourceConfig, error) {
	return domain.DefaultSourceConfig(), nil
}

func newBatchService(quotes *batchQuotes, cache *batchCache, cfg ConfigSource, now int64) *QuoteBatchService {
	svc := NewQuoteBatchService(QuoteBatchServiceArgs{Quotes: quotes, Cache: cache, Config: cfg})
	svc.now = func() time.Time { return time.Unix(now, 0) }
	return svc
}

func TestQuoteBatch_FetchesEachCodeOnceAndCachesIt(t *testing.T) {
	const now = 1_700_000_000
	quotes := &batchQuotes{byCode: map[string]domain.AssetQuote{
		"110011": {Code: "110011", Name: "易方达"},
		"AAPL":   {Code: "AAPL", Name: "Apple"},
	}}
	cache := &batchCache{}
	svc := newBatchService(quotes, cache, batchConfig{}, now)

	// The duplicate must not cost a second upstream call.
	got, failed := svc.Quotes(context.Background(), "u1", []string{"110011", "AAPL", "110011"})
	if len(got) != 2 || got["AAPL"].Name != "Apple" {
		t.Fatalf("unexpected quotes: %+v", got)
	}
	if len(failed) != 0 {
		t.Fatalf("expected no failures, got %v", failed)
	}
	if atomic.LoadInt32(&quotes.calls) != 2 || atomic.LoadInt32(&cache.puts) != 2 {
		t.Fatalf("calls=%d puts=%d", quotes.calls, cache.puts)
	}
}

func TestQuoteBatch_ServesFreshCacheWithoutCallingUpstream(t *testing.T) {
	const now = 1_700_000_000
	cache := &batchCache{rows: map[string]repository.CachedQuote{
		"110011": {Quote: domain.AssetQuote{Code: "110011", Name: "缓存的"}, ObservedAt: now - 10},
	}}
	quotes := &batchQuotes{byCode: map[string]domain.AssetQuote{"110011": {Code: "110011", Name: "上游的"}}}
	svc := newBatchService(quotes, cache, batchConfig{}, now)

	got, _ := svc.Quotes(context.Background(), "u1", []string{"110011"})
	if got["110011"].Name != "缓存的" || atomic.LoadInt32(&quotes.calls) != 0 {
		t.Fatalf("expected the cached quote, got %+v calls=%d", got, quotes.calls)
	}
}

func TestQuoteBatch_RefetchesWhenTheCachedQuoteIsStale(t *testing.T) {
	const now = 1_700_000_000
	cache := &batchCache{rows: map[string]repository.CachedQuote{
		"110011": {Quote: domain.AssetQuote{Code: "110011", Name: "旧的"}, ObservedAt: now - quoteCacheFreshnessSec - 1},
	}}
	quotes := &batchQuotes{byCode: map[string]domain.AssetQuote{"110011": {Code: "110011", Name: "新的"}}}
	svc := newBatchService(quotes, cache, batchConfig{}, now)

	got, _ := svc.Quotes(context.Background(), "u1", []string{"110011"})
	if got["110011"].Name != "新的" || atomic.LoadInt32(&quotes.calls) != 1 {
		t.Fatalf("expected a refetch, got %+v calls=%d", got, quotes.calls)
	}
}

func TestQuoteBatch_ReportsUnfetchableCodesWithoutFailingTheRest(t *testing.T) {
	quotes := &batchQuotes{byCode: map[string]domain.AssetQuote{"AAPL": {Code: "AAPL", Name: "Apple"}}}
	svc := newBatchService(quotes, &batchCache{}, batchConfig{}, 1_700_000_000)

	got, failed := svc.Quotes(context.Background(), "u1", []string{"AAPL", "BOGUS"})
	if len(got) != 1 || got["AAPL"].Name != "Apple" {
		t.Fatalf("healthy code lost: %+v", got)
	}
	if len(failed) != 1 || failed[0] != "BOGUS" {
		t.Fatalf("expected BOGUS reported as failed, got %v", failed)
	}
}

func TestQuoteBatch_PassesTheStoredTuShareToken(t *testing.T) {
	quotes := &batchQuotes{byCode: map[string]domain.AssetQuote{"600519.SS": {Code: "600519.SS"}}}
	svc := newBatchService(quotes, &batchCache{}, batchConfig{token: "tk-1"}, 1_700_000_000)

	// A-share quotes need the user's token; the browser must never see it.
	svc.Quotes(context.Background(), "u1", []string{"600519.SS"})
	quotes.mu.Lock()
	defer quotes.mu.Unlock()
	if quotes.token != "tk-1" {
		t.Fatalf("expected the stored token to reach the provider, got %q", quotes.token)
	}
}

func TestQuoteBatch_IgnoresBlanksAndCapsTheRequest(t *testing.T) {
	quotes := &batchQuotes{byCode: map[string]domain.AssetQuote{}}
	svc := newBatchService(quotes, &batchCache{}, batchConfig{}, 1_700_000_000)

	codes := make([]string, 0, maxBatchQuoteCodes+10)
	codes = append(codes, "", "   ")
	for i := 0; i < maxBatchQuoteCodes+8; i++ {
		codes = append(codes, "C"+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	_, unresolved := svc.Quotes(context.Background(), "u1", codes)
	if int(atomic.LoadInt32(&quotes.calls)) > maxBatchQuoteCodes {
		t.Fatalf("expected at most %d upstream calls, got %d", maxBatchQuoteCodes, quotes.calls)
	}
	// The cap bounds the fetching, not the reporting: nothing here could be
	// priced, so every real code comes back unresolved — and only the real ones,
	// since the two blanks are not codes anybody asked about.
	if len(unresolved) != maxBatchQuoteCodes+8 {
		t.Fatalf("expected the %d real codes reported back, got %d", maxBatchQuoteCodes+8, len(unresolved))
	}
}

// An over-cap request used to lose its tail without a trace: the extra codes came
// back neither quoted nor reported, so an 80-holding page showed 60 prices, an
// empty failure list, and nothing to tell the user the other 20 were never asked.
func TestQuoteBatch_AccountsForEveryCodeOverTheCap(t *testing.T) {
	const extra = 5
	requested := make([]string, 0, maxBatchQuoteCodes+extra)
	priced := map[string]domain.AssetQuote{}
	for i := 0; i < maxBatchQuoteCodes+extra; i++ {
		code := fmt.Sprintf("C%03d", i)
		requested = append(requested, code)
		priced[code] = domain.AssetQuote{Code: code, Price: 1}
	}
	svc := newBatchService(&batchQuotes{byCode: priced}, &batchCache{}, batchConfig{}, 1_700_000_000)

	got, unresolved := svc.Quotes(context.Background(), "u1", requested)

	for _, code := range requested {
		if _, ok := got[code]; ok {
			continue
		}
		if !slices.Contains(unresolved, code) {
			t.Fatalf("%s vanished: neither quoted nor reported back", code)
		}
	}
}

// The two ways a code comes back unpriced need different things from the caller:
// a failure is worth re-sending, a code over the cap comes back over the cap every
// time. Merged into one list, a "retry" button would loop forever on the tail.
func TestQuoteBatch_SeparatesTheCodesItSkippedFromTheOnesThatFailed(t *testing.T) {
	const extra = 3
	requested := make([]string, 0, maxBatchQuoteCodes+extra)
	priced := map[string]domain.AssetQuote{}
	for i := 0; i < maxBatchQuoteCodes+extra; i++ {
		code := fmt.Sprintf("C%03d", i)
		requested = append(requested, code)
		priced[code] = domain.AssetQuote{Code: code, Price: 1}
	}
	// One code inside the cap is attempted and errors, so both lists are in play.
	delete(priced, requested[7])
	svc := newBatchService(&batchQuotes{byCode: priced}, &batchCache{}, batchConfig{}, 1_700_000_000)

	batch := svc.Resolve(context.Background(), "u1", requested)

	if !slices.Equal(batch.Failed, []string{requested[7]}) {
		t.Fatalf("failed = %v, want only the code that was tried and errored", batch.Failed)
	}
	if !slices.Equal(batch.Skipped, requested[maxBatchQuoteCodes:]) {
		t.Fatalf("skipped = %v, want the %d codes past the cap", batch.Skipped, extra)
	}
	if len(batch.Quotes) != maxBatchQuoteCodes-1 {
		t.Fatalf("got %d quotes, want the rest of the capped batch priced", len(batch.Quotes))
	}
}

// The browser gives up at 30s; 60 codes at 6-wide with a 10s upstream timeout
// can run for 100s, so the request has to bound itself or the work continues
// for a response nobody is waiting for.
func TestQuotesReturnsWithinItsBudgetAndReportsTheStragglers(t *testing.T) {
	slow := make(chan struct{})
	defer close(slow)
	fetcher := &budgetFetcher{slowCode: "SLOW", block: slow}
	svc := NewQuoteBatchService(QuoteBatchServiceArgs{Quotes: fetcher})
	svc.budget = 150 * time.Millisecond

	start := time.Now()
	out, failed := svc.Quotes(context.Background(), "u1", []string{"FAST", "SLOW"})
	elapsed := time.Since(start)

	if elapsed > 2*time.Second {
		t.Fatalf("took %v — the budget did not cut it off", elapsed)
	}
	if _, ok := out["FAST"]; !ok {
		t.Fatalf("the quote that resolved should still be returned, got %+v", out)
	}
	if len(failed) != 1 || failed[0] != "SLOW" {
		t.Fatalf("failed = %v, want the straggler reported", failed)
	}
}

type budgetFetcher struct {
	slowCode string
	block    chan struct{}
}

func (f *budgetFetcher) Quote(ctx context.Context, code, _ string) (domain.AssetQuote, error) {
	if code == f.slowCode {
		select {
		case <-ctx.Done():
			return domain.AssetQuote{}, ctx.Err()
		case <-f.block:
			return domain.AssetQuote{}, nil
		}
	}
	return domain.AssetQuote{Code: code, Price: 1}, nil
}
