package news

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"market-backend/internal/domain"

	"github.com/go-resty/resty/v2"
)

// userAgent mimics a browser; some upstreams (e.g. wallstreetcn) reject empty
// or default Go user agents.
const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"

// fetchConcurrency bounds how many feeds are fetched in parallel.
const fetchConcurrency = 4

// Fetcher pulls financial news from the configured feed registry.
type Fetcher struct {
	client *resty.Client
	now    func() time.Time
	// feeds is the registry to fetch; tests point it at a local server.
	feeds func() []domain.NewsFeed
}

// NewFetcher builds a Fetcher with the given per-request timeout (0 → 10s),
// mirroring marketdata.NewProvider.
func NewFetcher(timeout time.Duration) *Fetcher {
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	client := resty.New()
	client.SetTimeout(timeout)
	client.SetHeader("User-Agent", userAgent)
	return &Fetcher{client: client, now: time.Now, feeds: domain.Feeds}
}

// FetchResult is the outcome of one FetchAll pass.
type FetchResult struct {
	Items    []domain.NewsItem
	Warnings []string
}

// FetchAll fetches every feed in domain.Feeds() concurrently, then merges and
// de-dupes by item ID (URL hash). A single feed failing only adds a warning;
// other feeds still contribute. Items come back sorted newest-first.
func (f *Fetcher) FetchAll(ctx context.Context) FetchResult {
	feeds := f.feeds()
	fetchedAt := f.now().Unix()

	type feedOut struct {
		items   []domain.NewsItem
		warning string
	}
	results := make([]feedOut, len(feeds))

	sem := make(chan struct{}, fetchConcurrency)
	var wg sync.WaitGroup
	for i, feed := range feeds {
		wg.Add(1)
		go func(i int, feed domain.NewsFeed) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			items, err := f.fetchFeed(ctx, feed, fetchedAt)
			if err != nil {
				results[i] = feedOut{warning: fmt.Sprintf("%s·%s 抓取失败：%v", feed.SourceLabel, feed.Category, err)}
				return
			}
			results[i] = feedOut{items: items}
		}(i, feed)
	}
	wg.Wait()

	seen := make(map[string]bool)
	merged := []domain.NewsItem{}
	warnings := []string{}
	for _, r := range results {
		if r.warning != "" {
			warnings = append(warnings, r.warning)
		}
		for _, item := range r.items {
			if seen[item.ID] {
				continue
			}
			seen[item.ID] = true
			merged = append(merged, item)
		}
	}
	sort.SliceStable(merged, func(i, j int) bool { return merged[i].PublishedAt > merged[j].PublishedAt })

	return FetchResult{Items: merged, Warnings: warnings}
}

func (f *Fetcher) fetchFeed(ctx context.Context, feed domain.NewsFeed, fetchedAt int64) ([]domain.NewsItem, error) {
	resp, err := f.client.R().SetContext(ctx).Get(feed.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	if resp.StatusCode() >= 400 {
		return nil, fmt.Errorf("status %d", resp.StatusCode())
	}
	return parse(feed, resp.Body(), fetchedAt)
}
