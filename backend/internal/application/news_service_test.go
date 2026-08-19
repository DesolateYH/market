package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/news"
	"market-backend/internal/infrastructure/repository"
)

type fakeNewsRepo struct {
	items     []domain.NewsItem
	lastLimit int
	err       error
}

func (f *fakeNewsRepo) Upsert(_ context.Context, _ []domain.NewsItem) error { return nil }
func (f *fakeNewsRepo) ListRecent(_ context.Context, filter repository.NewsFilter) ([]domain.NewsItem, error) {
	f.lastLimit = filter.Limit
	return f.items, f.err
}
func (f *fakeNewsRepo) Prune(_ context.Context, _ int64) (int64, error) { return 0, nil }

type fakeNewsPortfolios struct {
	items []domain.Portfolio
	err   error
}

func (f *fakeNewsPortfolios) Create(context.Context, string, domain.Portfolio) (string, error) {
	return "", nil
}
func (f *fakeNewsPortfolios) Get(context.Context, string, string) (domain.Portfolio, error) {
	return domain.Portfolio{}, nil
}
func (f *fakeNewsPortfolios) List(_ context.Context, _ string) ([]domain.Portfolio, error) {
	return f.items, f.err
}
func (f *fakeNewsPortfolios) Update(context.Context, string, domain.Portfolio) error { return nil }
func (f *fakeNewsPortfolios) Delete(context.Context, string, string) error           { return nil }

func newsItem(id, title, summary string, publishedAt int64) domain.NewsItem {
	return domain.NewsItem{ID: id, Title: title, Summary: summary, PublishedAt: publishedAt}
}

func TestNewsService_ListRelevantMatchesHoldingNames(t *testing.T) {
	news := &fakeNewsRepo{items: []domain.NewsItem{
		newsItem("a", "贵州茅台三季报超预期", "", 3000),
		newsItem("b", "央行公开市场操作", "", 2500),
		newsItem("c", "光伏板块回暖", "多家券商看好易方达蓝筹持仓方向", 2000),
	}}
	svc := NewNewsService(NewsServiceArgs{Repo: news, Portfolios: &fakeNewsPortfolios{items: []domain.Portfolio{
		{ID: "p1", Holdings: []domain.Holding{
			{Code: "600519", Name: "贵州茅台"},
			{Code: "005827", Name: "易方达蓝筹"},
		}},
	}}})

	got, err := svc.ListRelevant(context.Background(), "u1", 10)
	if err != nil {
		t.Fatalf("ListRelevant: %v", err)
	}
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "c" {
		t.Fatalf("expected the two holding-related items newest-first, got %+v", got)
	}
}

func TestNewsService_ListRelevantRespectsTheLimit(t *testing.T) {
	news := &fakeNewsRepo{items: []domain.NewsItem{
		newsItem("a", "贵州茅台涨停", "", 3000),
		newsItem("b", "贵州茅台分红", "", 2000),
	}}
	svc := NewNewsService(NewsServiceArgs{Repo: news, Portfolios: &fakeNewsPortfolios{items: []domain.Portfolio{
		{Holdings: []domain.Holding{{Code: "600519", Name: "贵州茅台"}}},
	}}})

	got, _ := svc.ListRelevant(context.Background(), "u1", 1)
	if len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("expected only the newest match, got %+v", got)
	}
	// The scan pool must be wider than the requested page, or nothing matches.
	if news.lastLimit <= 1 {
		t.Fatalf("expected a wider scan pool than the limit, got %d", news.lastLimit)
	}
}

func TestNewsService_ListRelevantWithoutUsableNamesIsEmpty(t *testing.T) {
	news := &fakeNewsRepo{items: []domain.NewsItem{newsItem("a", "贵州茅台涨停", "", 3000)}}
	// One-character and empty names are noise: "A" would match half the feed.
	svc := NewNewsService(NewsServiceArgs{Repo: news, Portfolios: &fakeNewsPortfolios{items: []domain.Portfolio{
		{Holdings: []domain.Holding{{Code: "600519", Name: ""}, {Code: "X", Name: "A"}}},
	}}})

	got, err := svc.ListRelevant(context.Background(), "u1", 10)
	if err != nil || len(got) != 0 {
		t.Fatalf("expected no matches, got %+v err=%v", got, err)
	}
}

func TestNewsService_ListRelevantWithoutPortfoliosIsEmpty(t *testing.T) {
	svc := NewNewsService(NewsServiceArgs{Repo: &fakeNewsRepo{}})
	got, err := svc.ListRelevant(context.Background(), "u1", 10)
	if err != nil || len(got) != 0 {
		t.Fatalf("expected an empty result without a portfolio source, got %+v err=%v", got, err)
	}
}

func TestNewsService_ListRelevantPropagatesErrors(t *testing.T) {
	svc := NewNewsService(NewsServiceArgs{
		Repo:       &fakeNewsRepo{},
		Portfolios: &fakeNewsPortfolios{err: errors.New("db down")},
	})
	if _, err := svc.ListRelevant(context.Background(), "u1", 10); err == nil {
		t.Fatal("expected the portfolio error to propagate")
	}
}

func TestNewsService_ListRelevantScopedToOnePortfolio(t *testing.T) {
	news := &fakeNewsRepo{items: []domain.NewsItem{
		newsItem("a", "贵州茅台三季报", "", 3000),
		newsItem("b", "易方达蓝筹调仓", "", 2000),
	}}
	portfolios := &fakeNewsPortfolios{items: []domain.Portfolio{
		{ID: "p1", Holdings: []domain.Holding{{Code: "600519", Name: "贵州茅台"}}},
		{ID: "p2", Holdings: []domain.Holding{{Code: "005827", Name: "易方达蓝筹"}}},
	}}
	svc := NewNewsService(NewsServiceArgs{Repo: news, Portfolios: portfolios})

	got, err := svc.ListRelevantFor(context.Background(), "u1", "p2", 10)
	if err != nil {
		t.Fatalf("ListRelevantFor: %v", err)
	}
	if len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("expected only p2's holding news, got %+v", got)
	}
}

func TestNewsService_ListRelevantForUnknownPortfolioIsEmpty(t *testing.T) {
	news := &fakeNewsRepo{items: []domain.NewsItem{newsItem("a", "贵州茅台三季报", "", 3000)}}
	portfolios := &fakeNewsPortfolios{items: []domain.Portfolio{
		{ID: "p1", Holdings: []domain.Holding{{Code: "600519", Name: "贵州茅台"}}},
	}}
	svc := NewNewsService(NewsServiceArgs{Repo: news, Portfolios: portfolios})

	got, err := svc.ListRelevantFor(context.Background(), "u1", "nope", 10)
	if err != nil || len(got) != 0 {
		t.Fatalf("expected no matches for an unknown portfolio, got %+v err=%v", got, err)
	}
}

func TestNewsService_ListRelevantMatchesAFundByItsBaseName(t *testing.T) {
	// Real holdings carry the full registered name; news writes the short one.
	news := &fakeNewsRepo{items: []domain.NewsItem{
		newsItem("a", "易方达优质精选年内回撤扩大", "", 3000),
		newsItem("b", "无关新闻", "", 2000),
	}}
	svc := NewNewsService(NewsServiceArgs{Repo: news, Portfolios: &fakeNewsPortfolios{items: []domain.Portfolio{
		{Holdings: []domain.Holding{{Code: "110011", Name: "易方达优质精选混合(QDII)"}}},
	}}})

	got, err := svc.ListRelevant(context.Background(), "u1", 10)
	if err != nil {
		t.Fatalf("ListRelevant: %v", err)
	}
	if len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("expected the base-name match, got %+v", got)
	}
}

func TestNewsService_ListRelevantMatchesByCode(t *testing.T) {
	news := &fakeNewsRepo{items: []domain.NewsItem{
		newsItem("a", "贵州茅台(600519)三季报点评", "", 3000),
	}}
	svc := NewNewsService(NewsServiceArgs{Repo: news, Portfolios: &fakeNewsPortfolios{items: []domain.Portfolio{
		{Holdings: []domain.Holding{{Code: "600519", Name: ""}}},
	}}})

	got, _ := svc.ListRelevant(context.Background(), "u1", 10)
	if len(got) != 1 {
		t.Fatalf("expected the code to match, got %+v", got)
	}
}

func TestNewsService_ListRelevantIgnoresShortCodes(t *testing.T) {
	// A two-letter ticker would match half the feed.
	news := &fakeNewsRepo{items: []domain.NewsItem{newsItem("a", "GDP 数据公布", "", 3000)}}
	svc := NewNewsService(NewsServiceArgs{Repo: news, Portfolios: &fakeNewsPortfolios{items: []domain.Portfolio{
		{Holdings: []domain.Holding{{Code: "GD", Name: ""}}},
	}}})

	got, _ := svc.ListRelevant(context.Background(), "u1", 10)
	if len(got) != 0 {
		t.Fatalf("expected no match for a 2-char code, got %+v", got)
	}
}

func TestRelevanceTokens(t *testing.T) {
	cases := []struct {
		name, code string
		want       []string
	}{
		{"易方达优质精选混合(QDII)", "110011", []string{"易方达优质精选混合(QDII)", "易方达优质精选混合", "易方达优质精选", "110011"}},
		{"招商中证白酒指数C", "161725", []string{"招商中证白酒指数C", "招商中证白酒指数", "招商中证白酒", "161725"}},
		{"贵州茅台", "600519", []string{"贵州茅台", "600519"}},
		{"", "AAPL", []string{"AAPL"}},
		{"A", "X1", nil},
	}
	for _, tc := range cases {
		got := relevanceTokens(domain.Holding{Code: tc.code, Name: tc.name})
		if len(got) != len(tc.want) {
			t.Fatalf("%q/%q: got %v want %v", tc.name, tc.code, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Fatalf("%q/%q: got %v want %v", tc.name, tc.code, got, tc.want)
			}
		}
	}
}

// --- RefreshAll ---

type refreshNewsRepo struct {
	upserted     []domain.NewsItem
	upsertErr    error
	prunedBefore int64
	pruneCalls   int
	pruneErr     error
}

func (f *refreshNewsRepo) Upsert(_ context.Context, items []domain.NewsItem) error {
	f.upserted = append(f.upserted, items...)
	return f.upsertErr
}
func (f *refreshNewsRepo) ListRecent(context.Context, repository.NewsFilter) ([]domain.NewsItem, error) {
	return nil, nil
}
func (f *refreshNewsRepo) Prune(_ context.Context, before int64) (int64, error) {
	f.pruneCalls++
	f.prunedBefore = before
	return 3, f.pruneErr
}

type staticFetcher struct{ result news.FetchResult }

func (f staticFetcher) FetchAll(context.Context) news.FetchResult { return f.result }

func newNewsRefreshService(repo *refreshNewsRepo, result news.FetchResult, now time.Time) *NewsService {
	svc := NewNewsService(NewsServiceArgs{Fetcher: staticFetcher{result: result}, Repo: repo})
	svc.now = func() time.Time { return now }
	return svc
}

func TestRefreshAllStoresItemsAndPrunesByRetention(t *testing.T) {
	repo := &refreshNewsRepo{}
	now := time.Date(2026, 7, 28, 12, 0, 0, 0, time.UTC)
	items := []domain.NewsItem{{ID: "1", Title: "A"}, {ID: "2", Title: "B"}}
	svc := newNewsRefreshService(repo, news.FetchResult{Items: items, Warnings: []string{"sina: timeout"}}, now)

	n, warnings, err := svc.RefreshAll(context.Background())
	if err != nil {
		t.Fatalf("RefreshAll: %v", err)
	}
	if n != 2 {
		t.Fatalf("fetched = %d, want 2", n)
	}
	if len(repo.upserted) != 2 {
		t.Fatalf("stored %d items, want 2", len(repo.upserted))
	}
	// Per-feed problems must reach the caller: a silently half-empty feed looks
	// like a quiet news day.
	if len(warnings) != 1 || warnings[0] != "sina: timeout" {
		t.Fatalf("warnings = %v, want the fetcher's", warnings)
	}
	if repo.pruneCalls != 1 {
		t.Fatalf("prune called %d times, want 1", repo.pruneCalls)
	}
	if want := now.Add(-newsRetention).Unix(); repo.prunedBefore != want {
		t.Fatalf("pruned before %d, want %d (retention %s)", repo.prunedBefore, want, newsRetention)
	}
}

func TestRefreshAllFailsWhenItemsCannotBeStored(t *testing.T) {
	repo := &refreshNewsRepo{upsertErr: errors.New("disk full")}
	svc := newNewsRefreshService(repo, news.FetchResult{
		Items:    []domain.NewsItem{{ID: "1"}},
		Warnings: []string{"w"},
	}, time.Now())

	n, warnings, err := svc.RefreshAll(context.Background())
	if err == nil {
		t.Fatal("a failed store should be reported, not swallowed")
	}
	if n != 0 {
		t.Fatalf("count = %d, want 0 when nothing was stored", n)
	}
	if len(warnings) != 1 {
		t.Fatalf("warnings should survive the error, got %v", warnings)
	}
	if repo.pruneCalls != 0 {
		t.Fatal("nothing should be pruned when the store failed")
	}
}

func TestRefreshAllSurvivesAFailedPrune(t *testing.T) {
	repo := &refreshNewsRepo{pruneErr: errors.New("locked")}
	svc := newNewsRefreshService(repo, news.FetchResult{Items: []domain.NewsItem{{ID: "1"}}}, time.Now())

	n, _, err := svc.RefreshAll(context.Background())
	if err != nil {
		t.Fatalf("housekeeping must not fail the refresh: %v", err)
	}
	if n != 1 {
		t.Fatalf("count = %d, want 1", n)
	}
}

func TestRefreshAllHandlesAnEmptyFeed(t *testing.T) {
	repo := &refreshNewsRepo{}
	svc := newNewsRefreshService(repo, news.FetchResult{}, time.Now())
	n, warnings, err := svc.RefreshAll(context.Background())
	if err != nil || n != 0 || len(warnings) != 0 {
		t.Fatalf("empty feed: n=%d warnings=%v err=%v", n, warnings, err)
	}
	if repo.pruneCalls != 1 {
		t.Fatal("an empty fetch should still prune stale items")
	}
}

// News about a stock in a book you retired months ago is noise on a page whose
// whole value is that everything on it concerns something you hold.
func TestNewsService_ListRelevantSkipsArchivedBooks(t *testing.T) {
	news := &fakeNewsRepo{items: []domain.NewsItem{
		newsItem("a", "贵州茅台三季报", "", 3000),
		newsItem("b", "易方达蓝筹调仓", "", 2000),
	}}
	portfolios := &fakeNewsPortfolios{items: []domain.Portfolio{
		{ID: "p1", Holdings: []domain.Holding{{Code: "600519", Name: "贵州茅台"}}},
		retiredBook("p2", domain.Holding{Code: "005827", Name: "易方达蓝筹"}),
	}}
	svc := NewNewsService(NewsServiceArgs{Repo: news, Portfolios: portfolios})

	got, err := svc.ListRelevant(context.Background(), "u1", 10)
	if err != nil {
		t.Fatalf("ListRelevant: %v", err)
	}
	if len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("a retired book's holding still pulled news: %+v", got)
	}
}

// Asking for one book by id is an explicit request for that book. Archiving it
// must not make its own page go quiet — the filter is about what "全部组合" means,
// not about refusing to answer.
func TestNewsService_ListRelevantForAnArchivedBookStillAnswers(t *testing.T) {
	news := &fakeNewsRepo{items: []domain.NewsItem{newsItem("b", "易方达蓝筹调仓", "", 2000)}}
	portfolios := &fakeNewsPortfolios{items: []domain.Portfolio{
		retiredBook("p2", domain.Holding{Code: "005827", Name: "易方达蓝筹"}),
	}}
	svc := NewNewsService(NewsServiceArgs{Repo: news, Portfolios: portfolios})

	got, err := svc.ListRelevantFor(context.Background(), "u1", "p2", 10)
	if err != nil {
		t.Fatalf("ListRelevantFor: %v", err)
	}
	if len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("an explicitly named book was refused: %+v", got)
	}
}
