package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newNewsRepo(t *testing.T) (*NewsRepository, context.Context) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewNewsRepository(conn), context.Background()
}

func mkItem(id, source, category string, publishedAt int64) domain.NewsItem {
	return domain.NewsItem{
		ID: id, Title: "t-" + id, URL: "https://x/" + id,
		SourceKey: source, SourceLabel: source, Category: category,
		PublishedAt: publishedAt, FetchedAt: publishedAt,
	}
}

func TestNewsRepository_UpsertIdempotent(t *testing.T) {
	repo, ctx := newNewsRepo(t)

	items := []domain.NewsItem{mkItem("a", "eastmoney", "要闻", 1000)}
	if err := repo.Upsert(ctx, items); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	// Re-inserting the same ID is a no-op.
	if err := repo.Upsert(ctx, items); err != nil {
		t.Fatalf("Upsert again: %v", err)
	}
	got, err := repo.ListRecent(ctx, NewsFilter{})
	if err != nil {
		t.Fatalf("ListRecent: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 row after idempotent upsert, got %d", len(got))
	}
}

func TestNewsRepository_ListRecentFilterAndOrder(t *testing.T) {
	repo, ctx := newNewsRepo(t)

	_ = repo.Upsert(ctx, []domain.NewsItem{
		mkItem("a", "eastmoney", "要闻", 1000),
		mkItem("b", "sina", "宏观", 3000),
		mkItem("c", "eastmoney", "股市", 2000),
	})

	// Newest first, no filter.
	all, _ := repo.ListRecent(ctx, NewsFilter{})
	if len(all) != 3 || all[0].ID != "b" || all[2].ID != "a" {
		t.Fatalf("unexpected order: %+v", all)
	}

	// Filter by source.
	em, _ := repo.ListRecent(ctx, NewsFilter{Source: "eastmoney"})
	if len(em) != 2 {
		t.Fatalf("expected 2 eastmoney rows, got %d", len(em))
	}

	// Filter by source + category.
	stock, _ := repo.ListRecent(ctx, NewsFilter{Source: "eastmoney", Category: "股市"})
	if len(stock) != 1 || stock[0].ID != "c" {
		t.Fatalf("expected only item c, got %+v", stock)
	}
}

func mkTitled(id, title, summary string, publishedAt int64) domain.NewsItem {
	return domain.NewsItem{
		ID: id, Title: title, Summary: summary, URL: "https://x/" + id,
		SourceKey: "sina", SourceLabel: "新浪", Category: "要闻",
		PublishedAt: publishedAt, FetchedAt: publishedAt,
	}
}

func TestNewsRepository_ListRecentFiltersByKeyword(t *testing.T) {
	repo, ctx := newNewsRepo(t)
	_ = repo.Upsert(ctx, []domain.NewsItem{
		mkTitled("a", "光伏板块大涨", "行业景气回升", 3000),
		mkTitled("b", "Tesla 财报超预期", "美股走强", 2000),
		mkTitled("c", "债市回顾", "多家光伏企业发债", 1000),
	})

	// Title or summary hit, newest first.
	hits, err := repo.ListRecent(ctx, NewsFilter{Keyword: "光伏"})
	if err != nil {
		t.Fatalf("ListRecent: %v", err)
	}
	if len(hits) != 2 || hits[0].ID != "a" || hits[1].ID != "c" {
		t.Fatalf("expected a,c for 光伏, got %+v", hits)
	}

	// ASCII matching ignores case.
	lower, _ := repo.ListRecent(ctx, NewsFilter{Keyword: "tesla"})
	if len(lower) != 1 || lower[0].ID != "b" {
		t.Fatalf("expected b for tesla, got %+v", lower)
	}

	// Keyword combines with the other filters.
	none, _ := repo.ListRecent(ctx, NewsFilter{Keyword: "光伏", Category: "宏观"})
	if len(none) != 0 {
		t.Fatalf("expected no rows for 光伏+宏观, got %+v", none)
	}
}

func TestNewsRepository_ListRecentKeywordEscapesWildcards(t *testing.T) {
	repo, ctx := newNewsRepo(t)
	_ = repo.Upsert(ctx, []domain.NewsItem{
		mkTitled("pct", "涨幅 100% 的基金", "", 3000),
		mkTitled("plain", "涨幅 1000 点", "", 2000),
		mkTitled("under", "A_B 指数调整", "", 1000),
		mkTitled("any", "AXB 指数调整", "", 500),
	})

	// '%' is a literal, not "match anything".
	pct, err := repo.ListRecent(ctx, NewsFilter{Keyword: "100%"})
	if err != nil {
		t.Fatalf("ListRecent: %v", err)
	}
	if len(pct) != 1 || pct[0].ID != "pct" {
		t.Fatalf("expected only the literal 100%% row, got %+v", pct)
	}

	// '_' is a literal, not "match one character".
	under, _ := repo.ListRecent(ctx, NewsFilter{Keyword: "A_B"})
	if len(under) != 1 || under[0].ID != "under" {
		t.Fatalf("expected only the literal A_B row, got %+v", under)
	}
}

func TestNewsRepository_Prune(t *testing.T) {
	repo, ctx := newNewsRepo(t)
	_ = repo.Upsert(ctx, []domain.NewsItem{
		mkItem("old", "sina", "要闻", 1000),
		mkItem("new", "sina", "要闻", 5000),
	})
	n, err := repo.Prune(ctx, 3000)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 pruned, got %d", n)
	}
	left, _ := repo.ListRecent(ctx, NewsFilter{})
	if len(left) != 1 || left[0].ID != "new" {
		t.Fatalf("expected only new item left, got %+v", left)
	}
}
