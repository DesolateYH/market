package application

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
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
