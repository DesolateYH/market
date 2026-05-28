package db

import (
	"context"
	"testing"
)

func TestMigrateAppliesPendingThenIdempotent(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	ctx := context.Background()
	if err := Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate first call: %v", err)
	}

	var count int
	if err := conn.GetContext(ctx, &count, "SELECT COUNT(*) FROM schema_migration"); err != nil {
		t.Fatalf("count schema_migration: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 migration applied, got %d", count)
	}

	// Idempotent second run.
	if err := Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate second call: %v", err)
	}
	if err := conn.GetContext(ctx, &count, "SELECT COUNT(*) FROM schema_migration"); err != nil {
		t.Fatalf("count after rerun: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 migration after rerun, got %d", count)
	}

	// app_setting exists.
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO app_setting (key, value_json, updated_at) VALUES (?, ?, ?)`,
		"x", `{"v":1}`, 0,
	); err != nil {
		t.Fatalf("insert app_setting: %v", err)
	}
}
