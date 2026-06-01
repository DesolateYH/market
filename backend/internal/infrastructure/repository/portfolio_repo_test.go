package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newPortfolioRepoForTest(t *testing.T) *PortfolioRepository {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewPortfolioRepository(conn)
}

func TestPortfolioRepository_CreateGetListUpdateDelete(t *testing.T) {
	repo := newPortfolioRepoForTest(t)
	ctx := context.Background()

	p := domain.Portfolio{
		Name:        "Growth",
		Description: "tech heavy",
		Holdings:    []domain.Holding{{Code: "AAPL", Amount: 1000}, {Code: "MSFT", Amount: 500}},
	}
	id, err := repo.Create(ctx, p)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if id == "" {
		t.Fatal("expected non-empty id")
	}

	got, err := repo.Get(ctx, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "Growth" || got.Description != "tech heavy" {
		t.Fatalf("unexpected fields: %+v", got)
	}
	if len(got.Holdings) != 2 {
		t.Fatalf("expected 2 holdings, got %d", len(got.Holdings))
	}
	// holdings preserve insertion order via position
	if got.Holdings[0].Code != "AAPL" || got.Holdings[1].Code != "MSFT" {
		t.Fatalf("holdings order wrong: %+v", got.Holdings)
	}
	if got.CreatedAt.IsZero() {
		t.Fatal("expected created_at set")
	}

	list, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 || list[0].ID != id {
		t.Fatalf("unexpected list: %+v", list)
	}
	if len(list[0].Holdings) != 2 {
		t.Fatalf("list should hydrate holdings, got %d", len(list[0].Holdings))
	}

	// Update replaces holdings wholesale
	got.Name = "Growth v2"
	got.Holdings = []domain.Holding{{Code: "NVDA", Amount: 2000}}
	if err := repo.Update(ctx, got); err != nil {
		t.Fatalf("Update: %v", err)
	}
	reloaded, _ := repo.Get(ctx, id)
	if reloaded.Name != "Growth v2" {
		t.Fatalf("name not updated: %q", reloaded.Name)
	}
	if len(reloaded.Holdings) != 1 || reloaded.Holdings[0].Code != "NVDA" {
		t.Fatalf("holdings not replaced: %+v", reloaded.Holdings)
	}

	if err := repo.Delete(ctx, id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.Get(ctx, id); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestPortfolioRepository_GetMissing(t *testing.T) {
	repo := newPortfolioRepoForTest(t)
	if _, err := repo.Get(context.Background(), "nope"); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
