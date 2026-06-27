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
