package repository

import (
	"context"
	"encoding/json"
	"testing"

	"market-backend/internal/infrastructure/db"
)

func newRepoForTest(t *testing.T) *SettingsRepository {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewSettingsRepository(conn)
}

func TestSettingsRepository_GetMissing(t *testing.T) {
	repo := newRepoForTest(t)
	raw, ok, err := repo.Get(context.Background(), "ai_config")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if ok {
		t.Fatalf("expected ok=false for missing key, got value=%s", string(raw))
	}
}

func TestSettingsRepository_SetThenGet(t *testing.T) {
	repo := newRepoForTest(t)
	ctx := context.Background()
	body := json.RawMessage(`{"base_url":"https://api.openai.com/v1","api_key":"k","model_name":"gpt-4o","tushare_token":""}`)
	if err := repo.Set(ctx, "ai_config", body); err != nil {
		t.Fatalf("Set: %v", err)
	}
	raw, ok, err := repo.Get(ctx, "ai_config")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !ok {
		t.Fatal("expected ok=true after Set")
	}
	if string(raw) != string(body) {
		t.Fatalf("round-trip mismatch: got %s", string(raw))
	}
}

func TestSettingsRepository_SetUpserts(t *testing.T) {
	repo := newRepoForTest(t)
	ctx := context.Background()
	if err := repo.Set(ctx, "k", json.RawMessage(`{"v":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := repo.Set(ctx, "k", json.RawMessage(`{"v":2}`)); err != nil {
		t.Fatal(err)
	}
	raw, _, _ := repo.Get(ctx, "k")
	if string(raw) != `{"v":2}` {
		t.Fatalf("expected upserted value, got %s", string(raw))
	}
}

func TestSettingsRepository_GetAll(t *testing.T) {
	repo := newRepoForTest(t)
	ctx := context.Background()
	_ = repo.Set(ctx, "a", json.RawMessage(`1`))
	_ = repo.Set(ctx, "b", json.RawMessage(`"x"`))
	all, err := repo.GetAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(all))
	}
	if string(all["a"]) != "1" || string(all["b"]) != `"x"` {
		t.Fatalf("bad payloads: %v", all)
	}
}
