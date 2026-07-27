package application

import (
	"context"
	"log"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/news"
	"market-backend/internal/infrastructure/repository"
)

// newsRetention is how far back news is kept; older items are pruned each refresh.
const newsRetention = 7 * 24 * time.Hour

// NewsFetcher fetches the merged, de-duped news feed (implemented by news.Fetcher).
type NewsFetcher interface {
	FetchAll(ctx context.Context) news.FetchResult
}

// NewsRepo persists and reads the global news feed.
type NewsRepo interface {
	Upsert(ctx context.Context, items []domain.NewsItem) error
	ListRecent(ctx context.Context, filter repository.NewsFilter) ([]domain.NewsItem, error)
	Prune(ctx context.Context, before int64) (int64, error)
}

// NewsService aggregates financial news from external feeds into the local
// cache and serves it. The data is global/public (no per-user scoping).
type NewsService struct {
	fetcher NewsFetcher
	repo    NewsRepo
	now     func() time.Time
}

type NewsServiceArgs struct {
	Fetcher NewsFetcher
	Repo    NewsRepo
}

func NewNewsService(args NewsServiceArgs) *NewsService {
	return &NewsService{fetcher: args.Fetcher, repo: args.Repo, now: time.Now}
}

// RefreshAll fetches every feed, stores new items, and prunes stale ones.
// Returns the number of items fetched this pass plus any per-feed warnings.
func (s *NewsService) RefreshAll(ctx context.Context) (int, []string, error) {
	result := s.fetcher.FetchAll(ctx)
	if err := s.repo.Upsert(ctx, result.Items); err != nil {
		return 0, result.Warnings, err
	}
	before := s.now().Add(-newsRetention).Unix()
	if _, err := s.repo.Prune(ctx, before); err != nil {
		// Pruning is best-effort; a failure here shouldn't fail the refresh.
		log.Printf("news prune: %v", err)
	}
	return len(result.Items), result.Warnings, nil
}

// List returns cached news, optionally filtered by source/category/keyword.
func (s *NewsService) List(ctx context.Context, source, category, keyword string, limit int) ([]domain.NewsItem, error) {
	return s.repo.ListRecent(ctx, repository.NewsFilter{Source: source, Category: category, Keyword: keyword, Limit: limit})
}

// Sources returns the available source and category filter options.
func (s *NewsService) Sources() ([]domain.NewsSource, []string) {
	return domain.NewsSources(), domain.NewsCategories()
}
