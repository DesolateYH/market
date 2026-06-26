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

func TestUserRepository_CreateGetListCount(t *testing.T) {
	repo := newUserRepoForTest(t)
	ctx := context.Background()

	if n, err := repo.CountAll(ctx); err != nil || n != 0 {
		t.Fatalf("CountAll empty = %d, %v", n, err)
	}
	u := domain.User{ID: "u1", Name: "老王", PasswordHash: "h", Role: domain.RoleUser}
	if err := repo.Create(ctx, u); err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, found, err := repo.GetByID(ctx, "u1")
	if err != nil || !found {
		t.Fatalf("GetByID found=%v err=%v", found, err)
	}
	if got.Name != "老王" || got.Role != domain.RoleUser || got.PasswordHash != "h" {
		t.Fatalf("unexpected user: %+v", got)
	}
	if got.CreatedAt.IsZero() {
		t.Fatal("created_at not set")
	}
	all, err := repo.ListAll(ctx)
	if err != nil || len(all) != 1 || all[0].ID != "u1" || all[0].PasswordHash != "h" {
		t.Fatalf("ListAll = %+v err=%v", all, err)
	}
	if n, _ := repo.CountAll(ctx); n != 1 {
		t.Fatalf("CountAll = %d", n)
	}
}

func TestUserRepository_UpdateProfileAndPassword(t *testing.T) {
	repo := newUserRepoForTest(t)
	ctx := context.Background()
	_ = repo.Create(ctx, domain.User{ID: "u1", Name: "旧名", PasswordHash: "old", Role: domain.RoleUser})
	if err := repo.UpdateProfile(ctx, "u1", "新名", domain.RoleAdmin); err != nil {
		t.Fatalf("UpdateProfile: %v", err)
	}
	got, _, _ := repo.GetByID(ctx, "u1")
	if got.Name != "新名" || got.Role != domain.RoleAdmin {
		t.Fatalf("profile not updated: %+v", got)
	}
	if err := repo.UpdatePassword(ctx, "u1", "new"); err != nil {
		t.Fatalf("UpdatePassword: %v", err)
	}
	got, _, _ = repo.GetByID(ctx, "u1")
	if got.PasswordHash != "new" {
		t.Fatalf("password not updated: %q", got.PasswordHash)
	}
	if err := repo.UpdateProfile(ctx, "missing", "x", domain.RoleUser); !errors.Is(err, domain.ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}
}

func TestUserRepository_DeleteCascadesOwnedData(t *testing.T) {
	repo := newUserRepoForTest(t)
	ctx := context.Background()
	_ = repo.Create(ctx, domain.User{ID: "u1", Name: "甲", PasswordHash: "h", Role: domain.RoleUser})
	if _, err := repo.db.ExecContext(ctx,
		`INSERT INTO portfolio (id, name, created_at, updated_at, user_id) VALUES ('p1','组合',0,0,'u1')`); err != nil {
		t.Fatalf("seed portfolio: %v", err)
	}
	if _, err := repo.db.ExecContext(ctx,
		`INSERT INTO session (id, token_hash, user_id, created_at, expires_at, last_seen_at) VALUES ('s1','th','u1',0,0,0)`); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	if err := repo.Delete(ctx, "u1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, found, _ := repo.GetByID(ctx, "u1"); found {
		t.Fatal("user should be gone")
	}
	var pc, sc int
	_ = repo.db.GetContext(ctx, &pc, `SELECT COUNT(*) FROM portfolio WHERE user_id='u1'`)
	_ = repo.db.GetContext(ctx, &sc, `SELECT COUNT(*) FROM session WHERE user_id='u1'`)
	if pc != 0 || sc != 0 {
		t.Fatalf("owned data not purged: portfolio=%d session=%d", pc, sc)
	}
	if err := repo.Delete(ctx, "u1"); !errors.Is(err, domain.ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound on second delete, got %v", err)
	}
}
