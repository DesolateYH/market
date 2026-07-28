package application

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type refreshQuoteFetcher struct {
	mu       sync.Mutex
	asked    []string
	tokens   []string
	byCode   map[string]domain.AssetQuote
	failCode string
}

func (f *refreshQuoteFetcher) Quote(_ context.Context, code, token string) (domain.AssetQuote, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, code)
	f.tokens = append(f.tokens, token)
	if code == f.failCode {
		return domain.AssetQuote{}, errors.New("upstream down")
	}
	return f.byCode[code], nil
}

type refreshCacheWriter struct {
	mu     sync.Mutex
	quotes []domain.AssetQuote
}

func (w *refreshCacheWriter) Put(_ context.Context, q domain.AssetQuote, _ int64) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.quotes = append(w.quotes, q)
	return nil
}

type tokenConfigSource struct{ token string }

func (c tokenConfigSource) GetAIConfig(context.Context, string) (domain.AIConfig, error) {
	return domain.AIConfig{TushareToken: c.token}, nil
}
func (c tokenConfigSource) GetSourceConfig(context.Context) (domain.SourceConfig, error) {
	return domain.SourceConfig{}, nil
}

func newRefreshService(t *testing.T, fetcher *refreshQuoteFetcher, cache *refreshCacheWriter, cfg ConfigSource) (
	*AlertService, *fakeAlertRepo, *fakePriceSource, *fakeDispatcher, *fakePortfolioRepo,
) {
	t.Helper()
	alerts := newFakeAlertRepo()
	prices := &fakePriceSource{recent: map[string][]repository.CachedQuote{}}
	disp := &fakeDispatcher{}
	pRepo := newFakePortfolioRepo()
	svc := NewAlertService(AlertServiceArgs{
		Alerts:        alerts,
		Prices:        prices,
		Notifications: disp,
		Portfolios:    pRepo,
		Quotes:        fetcher,
		CacheWriter:   cache,
		Config:        cfg,
	})
	return svc, alerts, prices, disp, pRepo
}

func TestRefreshAndEvaluateFetchesEveryHoldingThenFires(t *testing.T) {
	ctx := context.Background()
	fetcher := &refreshQuoteFetcher{byCode: map[string]domain.AssetQuote{
		"AAPL":   {Code: "AAPL", Price: 90},
		"600519": {Code: "600519", Price: 1700},
	}}
	cache := &refreshCacheWriter{}
	svc, alerts, prices, disp, pRepo := newRefreshService(t, fetcher, cache, tokenConfigSource{token: "tok-1"})

	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{
		Name:     "P",
		Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}, {Code: "600519", Amount: 200}},
	})
	// The rule reads the price cache, which the refresh is supposed to fill;
	// seed it as the writer would so evaluation has something to compare.
	prices.recent["AAPL"] = []repository.CachedQuote{{Price: 90, Quote: domain.AssetQuote{Code: "AAPL", Price: 90}}}
	if _, err := alerts.CreateRule(ctx, testUserID, domain.AlertRule{
		PortfolioID: pid, Name: "跌破 100", Metric: domain.MetricHoldingPriceAbs,
		Comparator: domain.ComparatorLT, Threshold: 100, Code: "AAPL",
		Severity: domain.SeverityWarning, Channels: []string{"inapp"}, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.RefreshAndEvaluate(ctx, testUserID, pid); err != nil {
		t.Fatalf("RefreshAndEvaluate: %v", err)
	}

	if len(fetcher.asked) != 2 {
		t.Fatalf("fetched %v, want both holdings", fetcher.asked)
	}
	for _, tok := range fetcher.tokens {
		if tok != "tok-1" {
			t.Fatalf("the account's TuShare token should reach the fetcher, got %q", tok)
		}
	}
	if len(cache.quotes) != 2 {
		t.Fatalf("cached %d quotes, want 2", len(cache.quotes))
	}
	if len(disp.dispatched) != 1 {
		t.Fatalf("expected the rule to fire once, got %d notifications", len(disp.dispatched))
	}
}

func TestRefreshAndEvaluateSkipsCodesThatFailToFetch(t *testing.T) {
	ctx := context.Background()
	fetcher := &refreshQuoteFetcher{
		failCode: "BAD",
		byCode:   map[string]domain.AssetQuote{"AAPL": {Code: "AAPL", Price: 90}},
	}
	cache := &refreshCacheWriter{}
	svc, _, _, _, pRepo := newRefreshService(t, fetcher, cache, tokenConfigSource{})

	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{
		Name:     "P",
		Holdings: []domain.Holding{{Code: "BAD", Amount: 1}, {Code: "AAPL", Amount: 1}},
	})

	// One bad code must not abort the whole refresh.
	if _, err := svc.RefreshAndEvaluate(ctx, testUserID, pid); err != nil {
		t.Fatalf("RefreshAndEvaluate: %v", err)
	}
	if len(cache.quotes) != 1 || cache.quotes[0].Code != "AAPL" {
		t.Fatalf("cached = %+v, want only the code that resolved", cache.quotes)
	}
}

func TestRefreshAndEvaluateNeedsAQuoteFetcher(t *testing.T) {
	svc, _, _, _, pRepo := newAlertServiceForTest() // built without Quotes/CacheWriter
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{Name: "P"})

	_, err := svc.RefreshAndEvaluate(ctx, testUserID, pid)
	if err == nil {
		t.Fatal("a refresh without a fetcher should say so, not silently do nothing")
	}
}

func TestRefreshAndEvaluateReportsAMissingPortfolio(t *testing.T) {
	svc, _, _, _, _ := newRefreshService(t, &refreshQuoteFetcher{}, &refreshCacheWriter{}, tokenConfigSource{})
	if _, err := svc.RefreshAndEvaluate(context.Background(), testUserID, "nope"); err == nil {
		t.Fatal("expected an error for a portfolio that does not exist")
	}
}

func TestRefreshAndEvaluateReportsWhatItDid(t *testing.T) {
	ctx := context.Background()
	fetcher := &refreshQuoteFetcher{
		failCode: "BAD",
		byCode:   map[string]domain.AssetQuote{"AAPL": {Code: "AAPL", Price: 90}},
	}
	cache := &refreshCacheWriter{}
	svc, alerts, prices, _, pRepo := newRefreshService(t, fetcher, cache, tokenConfigSource{})

	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{
		Name:     "P",
		Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}, {Code: "BAD", Amount: 100}},
	})
	prices.recent["AAPL"] = []repository.CachedQuote{{Price: 90, Quote: domain.AssetQuote{Code: "AAPL", Price: 90}}}
	mk := func(name string, threshold float64) {
		if _, err := alerts.CreateRule(ctx, testUserID, domain.AlertRule{
			PortfolioID: pid, Name: name, Metric: domain.MetricHoldingPriceAbs,
			Comparator: domain.ComparatorLT, Threshold: threshold, Code: "AAPL",
			Severity: domain.SeverityWarning, Channels: []string{"inapp"}, Enabled: true,
		}); err != nil {
			t.Fatal(err)
		}
	}
	mk("会触发", 100) // 90 < 100
	mk("不触发", 50)  // 90 > 50

	summary, err := svc.RefreshAndEvaluate(ctx, testUserID, pid)
	if err != nil {
		t.Fatalf("RefreshAndEvaluate: %v", err)
	}
	if summary.Fetched != 1 || summary.FailedQuotes != 1 {
		t.Fatalf("quote counts = %+v, want 1 fetched / 1 failed", summary)
	}
	if summary.Evaluated != 2 || summary.Triggered != 1 {
		t.Fatalf("rule counts = %+v, want 2 evaluated / 1 triggered", summary)
	}
	if !strings.Contains(summary.String(), "触发 1") {
		t.Fatalf("summary text should say what happened, got %q", summary.String())
	}
}
