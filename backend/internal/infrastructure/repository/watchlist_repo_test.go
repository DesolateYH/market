package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newWatchlistRepoForTest(t *testing.T) *WatchlistRepository {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewWatchlistRepository(conn)
}

func TestWatchlistRepository_CRUD(t *testing.T) {
	repo := newWatchlistRepoForTest(t)
	ctx := context.Background()

	id, err := repo.Create(ctx, domain.Watchlist{
		Name:  "Semis",
		Items: []domain.WatchlistItem{{Code: "NVDA", Note: "ai"}, {Code: "TSM", Note: ""}},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := repo.Get(ctx, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "Semis" || len(got.Items) != 2 {
		t.Fatalf("unexpected: %+v", got)
	}
	if got.Items[0].Code != "NVDA" || got.Items[0].Note != "ai" {
		t.Fatalf("item order/content wrong: %+v", got.Items)
	}

	list, err := repo.List(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("List: %v len=%d", err, len(list))
	}

	got.Name = "Semiconductors"
	got.Items = []domain.WatchlistItem{{Code: "AMD", Note: ""}}
	if err := repo.Update(ctx, got); err != nil {
		t.Fatalf("Update: %v", err)
	}
	reloaded, _ := repo.Get(ctx, id)
	if reloaded.Name != "Semiconductors" || len(reloaded.Items) != 1 || reloaded.Items[0].Code != "AMD" {
		t.Fatalf("update wrong: %+v", reloaded)
	}

	if err := repo.Delete(ctx, id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.Get(ctx, id); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
