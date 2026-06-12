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
	if count < 1 {
		t.Fatalf("expected at least 1 migration applied, got %d", count)
	}

	// The initial migration must be recorded (robust to additional migrations).
	var initApplied int
	if err := conn.GetContext(ctx, &initApplied,
		"SELECT COUNT(*) FROM schema_migration WHERE version = ?", "001_init"); err != nil {
		t.Fatalf("check 001_init: %v", err)
	}
	if initApplied != 1 {
		t.Fatalf("expected 001_init recorded exactly once, got %d", initApplied)
	}

	// Idempotent second run: applied-migration count must not change.
	if err := Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate second call: %v", err)
	}
	var countAfter int
	if err := conn.GetContext(ctx, &countAfter, "SELECT COUNT(*) FROM schema_migration"); err != nil {
		t.Fatalf("count after rerun: %v", err)
	}
	if countAfter != count {
		t.Fatalf("expected idempotent rerun (count %d), got %d", count, countAfter)
	}

	// app_setting exists.
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO app_setting (key, value_json, updated_at) VALUES (?, ?, ?)`,
		"x", `{"v":1}`, 0,
	); err != nil {
		t.Fatalf("insert app_setting: %v", err)
	}

	var recommendationTables int
	if err := conn.GetContext(ctx, &recommendationTables,
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'recommendation_run'"); err != nil {
		t.Fatalf("check recommendation_run table: %v", err)
	}
	if recommendationTables != 1 {
		t.Fatalf("expected recommendation_run table, got %d", recommendationTables)
	}
}
