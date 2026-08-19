package application

import (
	"context"
	"log"
	"regexp"
	"strings"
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
	fetcher    NewsFetcher
	repo       NewsRepo
	portfolios PortfolioRepo
	now        func() time.Time
}

type NewsServiceArgs struct {
	Fetcher NewsFetcher
	Repo    NewsRepo
	// Optional: enables ListRelevant (news mentioning the user's holdings).
	Portfolios PortfolioRepo
}

func NewNewsService(args NewsServiceArgs) *NewsService {
	return &NewsService{fetcher: args.Fetcher, repo: args.Repo, portfolios: args.Portfolios, now: time.Now}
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

// relevantScanPool is how deep into the cached feed ListRelevant looks. A
// holding may be mentioned well below the first page, but the cache only keeps
// a week, so this stays cheap.
const relevantScanPool = 200

// ListRelevant returns cached news mentioning any of the user's holdings by
// name, newest first. Names shorter than two characters are skipped: a
// one-character token matches half the feed. Empty when nothing is configured.
func (s *NewsService) ListRelevant(ctx context.Context, userID string, limit int) ([]domain.NewsItem, error) {
	return s.ListRelevantFor(ctx, userID, "", limit)
}

// ListRelevantFor narrows ListRelevant to a single portfolio's holdings; an
// empty portfolioID means "all of the user's portfolios".
func (s *NewsService) ListRelevantFor(ctx context.Context, userID, portfolioID string, limit int) ([]domain.NewsItem, error) {
	if s.portfolios == nil {
		return []domain.NewsItem{}, nil
	}
	if limit <= 0 {
		limit = 20
	}
	portfolios, err := s.portfolios.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	tokens := make([]string, 0, 16)
	for _, p := range portfolios {
		if portfolioID != "" && p.ID != portfolioID {
			continue
		}
		// Across the whole account, a retired book's holdings are not what the
		// reader holds, and news about them is noise on a page whose only value is
		// that everything on it concerns something they own. A book named
		// explicitly is answered whatever its state: that is a direct request.
		if portfolioID == "" && p.Archived() {
			continue
		}
		for _, h := range p.Holdings {
			for _, token := range relevanceTokens(h) {
				if seen[token] {
					continue
				}
				seen[token] = true
				tokens = append(tokens, token)
			}
		}
	}
	if len(tokens) == 0 {
		return []domain.NewsItem{}, nil
	}

	items, err := s.repo.ListRecent(ctx, repository.NewsFilter{Limit: relevantScanPool})
	if err != nil {
		return nil, err
	}
	out := make([]domain.NewsItem, 0, limit)
	for _, it := range items {
		if len(out) >= limit {
			break
		}
		haystack := it.Title + " " + it.Summary
		for _, token := range tokens {
			if strings.Contains(haystack, token) {
				out = append(out, it)
				break
			}
		}
	}
	return out, nil
}

// relevanceTokens is what a holding can be called in a headline: its full
// registered name, the same name without the parenthesised suffix and trailing
// share-class letter (funds are registered as "易方达优质精选混合(QDII)" but
// written about as "易方达优质精选混合"), and its code. One-character names and
// short tickers are dropped — they match half the feed.
func relevanceTokens(h domain.Holding) []string {
	tokens := make([]string, 0, 3)
	name := strings.TrimSpace(h.Name)
	if len([]rune(name)) >= 2 {
		tokens = append(tokens, name)
		base := baseSecurityName(name)
		if base != name && len([]rune(base)) >= 3 {
			tokens = append(tokens, base)
		}
		// News usually drops the product-type word as well.
		if core := trimFundTypeWord(base); core != base && len([]rune(core)) >= 3 {
			tokens = append(tokens, core)
		}
	}
	if code := strings.TrimSpace(h.Code); len(code) >= 4 {
		tokens = append(tokens, code)
	}
	return tokens
}

var parenSuffix = regexp.MustCompile(`[(（][^)）]*[)）]\s*$`)

// fundTypeWords are the product-type suffixes registered fund names carry and
// headlines usually leave out.
var fundTypeWords = []string{"混合", "股票", "指数", "债券", "联接", "增强", "ETF"}

func trimFundTypeWord(name string) string {
	for _, w := range fundTypeWords {
		if strings.HasSuffix(name, w) {
			return strings.TrimSpace(strings.TrimSuffix(name, w))
		}
	}
	return name
}

// baseSecurityName strips the parenthesised suffix and a trailing share-class
// letter from a registered fund name.
func baseSecurityName(name string) string {
	base := strings.TrimSpace(parenSuffix.ReplaceAllString(name, ""))
	if runes := []rune(base); len(runes) > 1 {
		switch runes[len(runes)-1] {
		case 'A', 'B', 'C', 'E', 'I', 'Y':
			base = strings.TrimSpace(string(runes[:len(runes)-1]))
		}
	}
	return base
}
