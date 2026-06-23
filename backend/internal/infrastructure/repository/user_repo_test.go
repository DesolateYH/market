package repository

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newUserRepoForTest(t *testing.T) *UserRepository {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewUserRepository(conn)
}

func TestUserRepository_CreateGetCount(t *testing.T) {
	repo := newUserRepoForTest(t)
	ctx := context.Background()

	if n, err := repo.CountAll(ctx); err != nil || n != 0 {
		t.Fatalf("CountAll empty = %d, %v", n, err)
	}

	u := domain.User{ID: "u1", Username: "Alice", PasswordHash: "h", Role: domain.RoleUser}
	if err := repo.Create(ctx, u); err != nil {
		t.Fatalf("Create: %v", err)
	}

	// GetByUsername 大小写不敏感
	got, found, err := repo.GetByUsername(ctx, "alice")
	if err != nil || !found {
		t.Fatalf("GetByUsername found=%v err=%v", found, err)
	}
	if got.ID != "u1" || got.Username != "alice" || got.Role != domain.RoleUser {
		t.Fatalf("unexpected user: %+v", got)
	}
	if got.CreatedAt.IsZero() {
		t.Fatal("created_at not set")
	}

	gotByID, found, err := repo.GetByID(ctx, "u1")
	if err != nil || !found || gotByID.PasswordHash != "h" {
		t.Fatalf("GetByID = %+v found=%v err=%v", gotByID, found, err)
	}

	if n, err := repo.CountAll(ctx); err != nil || n != 1 {
		t.Fatalf("CountAll = %d, %v", n, err)
	}
}

func TestUserRepository_DuplicateUsername(t *testing.T) {
	repo := newUserRepoForTest(t)
	ctx := context.Background()
	_ = repo.Create(ctx, domain.User{ID: "u1", Username: "bob", PasswordHash: "h", Role: domain.RoleUser})
	err := repo.Create(ctx, domain.User{ID: "u2", Username: "BOB", PasswordHash: "h", Role: domain.RoleUser})
	if !errors.Is(err, domain.ErrUsernameTaken) {
		t.Fatalf("expected ErrUsernameTaken, got %v", err)
	}
}

func TestUserRepository_MissingAndUpdatePassword(t *testing.T) {
	repo := newUserRepoForTest(t)
	ctx := context.Background()
	if _, found, err := repo.GetByID(ctx, "nope"); err != nil || found {
		t.Fatalf("expected not found, got found=%v err=%v", found, err)
	}
	_ = repo.Create(ctx, domain.User{ID: "u1", Username: "carol", PasswordHash: "old", Role: domain.RoleUser})
	if err := repo.UpdatePassword(ctx, "u1", "new"); err != nil {
		t.Fatalf("UpdatePassword: %v", err)
	}
	got, _, _ := repo.GetByID(ctx, "u1")
	if got.PasswordHash != "new" {
		t.Fatalf("password not updated: %q", got.PasswordHash)
	}
}
