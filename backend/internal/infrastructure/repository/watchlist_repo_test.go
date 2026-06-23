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
	const userID = "u1"

	id, err := repo.Create(ctx, userID, domain.Watchlist{
		Name:  "Semis",
		Items: []domain.WatchlistItem{{Code: "NVDA", Note: "ai"}, {Code: "TSM", Note: ""}},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := repo.Get(ctx, userID, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "Semis" || len(got.Items) != 2 {
		t.Fatalf("unexpected: %+v", got)
	}
	if got.Items[0].Code != "NVDA" || got.Items[0].Note != "ai" {
		t.Fatalf("item order/content wrong: %+v", got.Items)
	}

	list, err := repo.List(ctx, userID)
	if err != nil || len(list) != 1 {
		t.Fatalf("List: %v len=%d", err, len(list))
	}

	got.Name = "Semiconductors"
	got.Items = []domain.WatchlistItem{{Code: "AMD", Note: ""}}
	if err := repo.Update(ctx, userID, got); err != nil {
		t.Fatalf("Update: %v", err)
	}
	reloaded, _ := repo.Get(ctx, userID, id)
	if reloaded.Name != "Semiconductors" || len(reloaded.Items) != 1 || reloaded.Items[0].Code != "AMD" {
		t.Fatalf("update wrong: %+v", reloaded)
	}

	if err := repo.Delete(ctx, userID, id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.Get(ctx, userID, id); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestWatchlistRepository_CrossUserIsolation(t *testing.T) {
	repo := newWatchlistRepoForTest(t)
	ctx := context.Background()

	id, err := repo.Create(ctx, "userA", domain.Watchlist{
		Name:  "A's list",
		Items: []domain.WatchlistItem{{Code: "NVDA", Note: "ai"}},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, err := repo.Get(ctx, "userB", id); err != ErrNotFound {
		t.Fatalf("Get as userB: expected ErrNotFound, got %v", err)
	}
	if err := repo.Update(ctx, "userB", domain.Watchlist{ID: id, Name: "hijack"}); err != ErrNotFound {
		t.Fatalf("Update as userB: expected ErrNotFound, got %v", err)
	}
	if err := repo.Delete(ctx, "userB", id); err != ErrNotFound {
		t.Fatalf("Delete as userB: expected ErrNotFound, got %v", err)
	}
	listB, err := repo.List(ctx, "userB")
	if err != nil {
		t.Fatalf("List as userB: %v", err)
	}
	if len(listB) != 0 {
		t.Fatalf("expected empty list for userB, got %d", len(listB))
	}
	got, err := repo.Get(ctx, "userA", id)
	if err != nil {
		t.Fatalf("Get as userA: %v", err)
	}
	if got.Name != "A's list" {
		t.Fatalf("userA's watchlist was mutated: %+v", got)
	}
}
