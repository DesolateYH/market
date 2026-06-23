package repository

import (
	"context"
	"testing"

	"market-backend/internal/infrastructure/db"
)

func TestBackfillOwnership(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	ctx := context.Background()
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	// 预置无主数据（user_id 默认 ''）
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO portfolio (id, name, description, cash_amount, risk_profile, created_at, updated_at) VALUES ('p1','n','',0,'balanced',1,1)`); err != nil {
		t.Fatalf("seed portfolio: %v", err)
	}
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO watchlist (id, name, created_at, updated_at) VALUES ('w1','wl',1,1)`); err != nil {
		t.Fatalf("seed watchlist: %v", err)
	}

	if err := BackfillOwnership(ctx, conn, "admin-id"); err != nil {
		t.Fatalf("BackfillOwnership: %v", err)
	}

	var pOwner, wOwner string
	_ = conn.GetContext(ctx, &pOwner, `SELECT user_id FROM portfolio WHERE id='p1'`)
	_ = conn.GetContext(ctx, &wOwner, `SELECT user_id FROM watchlist WHERE id='w1'`)
	if pOwner != "admin-id" {
		t.Fatalf("portfolio owner = %q, want admin-id", pOwner)
	}
	if wOwner != "admin-id" {
		t.Fatalf("watchlist owner = %q, want admin-id", wOwner)
	}

	// 幂等：再次运行不应改变已归属数据
	if err := BackfillOwnership(ctx, conn, "other-id"); err != nil {
		t.Fatalf("BackfillOwnership second: %v", err)
	}
	_ = conn.GetContext(ctx, &pOwner, `SELECT user_id FROM portfolio WHERE id='p1'`)
	if pOwner != "admin-id" {
		t.Fatalf("second run changed owner to %q", pOwner)
	}
}
