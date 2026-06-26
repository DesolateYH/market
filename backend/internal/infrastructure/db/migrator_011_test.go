package db

import (
	"context"
	"testing"
)

func TestMigration011CreatesUserAIConfig(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	ctx := context.Background()
	if err := Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	// Table exists with the expected columns.
	cols := tableColumns(t, conn, "user_ai_config")
	for _, c := range []string{"user_id", "value_json", "updated_at"} {
		if !cols[c] {
			t.Fatalf("user_ai_config missing column %q", c)
		}
	}

	// Per-user writable + isolated.
	if _, err := conn.ExecContext(ctx, `INSERT INTO app_user (id, name, password_hash, role, created_at, updated_at) VALUES ('u1','a','h','user',0,0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO user_ai_config (user_id, value_json, updated_at) VALUES ('u1','{"provider":"acp"}',0)`); err != nil {
		t.Fatalf("user_ai_config not writable: %v", err)
	}
	var got string
	if err := conn.GetContext(ctx, &got, `SELECT value_json FROM user_ai_config WHERE user_id='u1'`); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if got != `{"provider":"acp"}` {
		t.Fatalf("value_json = %q", got)
	}

	// FK cascade: deleting the user removes its config.
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `DELETE FROM app_user WHERE id='u1'`); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := conn.GetContext(ctx, &n, `SELECT COUNT(*) FROM user_ai_config WHERE user_id='u1'`); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("expected FK cascade to delete config, found %d rows", n)
	}
}

// TestMigration011BackfillSQL exercises the INSERT...SELECT + DELETE that the
// migration uses to move a legacy global ai_config to every existing user.
func TestMigration011BackfillSQL(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	ctx := context.Background()
	if err := Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	// Simulate a pre-migration state: two users + a legacy global ai_config,
	// and clear the table the migration already created.
	mustExec := func(q string, args ...interface{}) {
		t.Helper()
		if _, err := conn.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("exec %q: %v", q, err)
		}
	}
	mustExec(`DELETE FROM user_ai_config`)
	mustExec(`INSERT INTO app_user (id, name, password_hash, role, created_at, updated_at) VALUES ('u1','a','h','user',0,0)`)
	mustExec(`INSERT INTO app_user (id, name, password_hash, role, created_at, updated_at) VALUES ('u2','b','h','admin',0,0)`)
	mustExec(`INSERT INTO app_setting (key, value_json, updated_at) VALUES ('ai_config','{"provider":"openai_compatible","model_name":"gpt-4o"}',0)`)

	mustExec(`INSERT OR IGNORE INTO user_ai_config (user_id, value_json, updated_at)
		SELECT u.id, s.value_json, 0 FROM app_user u CROSS JOIN app_setting s WHERE s.key = 'ai_config'`)
	mustExec(`DELETE FROM app_setting WHERE key = 'ai_config'`)

	var n int
	if err := conn.GetContext(ctx, &n, `SELECT COUNT(*) FROM user_ai_config`); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("expected 2 backfilled rows, got %d", n)
	}
	if err := conn.GetContext(ctx, &n, `SELECT COUNT(*) FROM app_setting WHERE key='ai_config'`); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("expected global ai_config removed, found %d", n)
	}
}
