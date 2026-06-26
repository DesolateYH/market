package repository

import (
	"context"
	"testing"

	"market-backend/internal/infrastructure/db"
)

func TestUserAIConfigRepo_SetGetIsolation(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	for _, id := range []string{"u1", "u2"} {
		if _, err := conn.ExecContext(ctx, `INSERT INTO app_user (id, name, password_hash, role, created_at, updated_at) VALUES (?, ?, 'h', 'user', 0, 0)`, id, id); err != nil {
			t.Fatal(err)
		}
	}

	repo := NewUserAIConfigRepository(conn)

	if _, ok, err := repo.Get(ctx, "u1"); err != nil || ok {
		t.Fatalf("expected no row for u1, got ok=%v err=%v", ok, err)
	}
	if err := repo.Set(ctx, "u1", []byte(`{"provider":"acp"}`)); err != nil {
		t.Fatal(err)
	}
	raw, ok, err := repo.Get(ctx, "u1")
	if err != nil || !ok {
		t.Fatalf("get u1: ok=%v err=%v", ok, err)
	}
	if string(raw) != `{"provider":"acp"}` {
		t.Fatalf("u1 value = %q", raw)
	}
	if _, ok, _ := repo.Get(ctx, "u2"); ok {
		t.Fatal("u2 must not see u1's config")
	}
	// upsert overwrites
	if err := repo.Set(ctx, "u1", []byte(`{"provider":"openai_compatible"}`)); err != nil {
		t.Fatal(err)
	}
	raw, _, _ = repo.Get(ctx, "u1")
	if string(raw) != `{"provider":"openai_compatible"}` {
		t.Fatalf("u1 after upsert = %q", raw)
	}
}
