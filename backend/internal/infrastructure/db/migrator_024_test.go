package db

import (
	"context"
	"testing"
)

// The column has to be nullable with no default: every existing book predates it
// and must come back live, not archived.
func TestMigration024LeavesExistingPortfoliosLive(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()
	ctx := context.Background()
	if err := Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	if _, err := conn.ExecContext(ctx,
		`INSERT INTO portfolio (id, user_id, name, description, cash_amount, risk_profile, created_at, updated_at)
		 VALUES ('p1', 'u1', '旧组合', '', 0, 'balanced', 1, 1)`); err != nil {
		t.Fatalf("insert: %v", err)
	}
	var archived *int64
	if err := conn.GetContext(ctx, &archived, `SELECT archived_at FROM portfolio WHERE id = 'p1'`); err != nil {
		t.Fatalf("select: %v", err)
	}
	if archived != nil {
		t.Fatalf("archived_at = %v for a freshly inserted portfolio; must be NULL", *archived)
	}
}
