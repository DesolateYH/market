package db

import (
	"context"
	"testing"
)

func TestMigrateCreatesIndustryTables(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	if err := Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	for _, table := range []string{"industry_recommendation_run", "industry_recommendation_pick"} {
		var n int
		if err := conn.GetContext(context.Background(), &n,
			"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table); err != nil {
			t.Fatalf("check %s: %v", table, err)
		}
		if n != 1 {
			t.Fatalf("expected table %s, got %d", table, n)
		}
	}
}
