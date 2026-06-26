package db

import (
	"context"
	"testing"
)

func tableColumns(t *testing.T, conn interface {
	SelectContext(ctx context.Context, dest interface{}, query string, args ...interface{}) error
}, table string) map[string]bool {
	t.Helper()
	// table comes from a fixed constant list (not user input), so interpolation is safe.
	var names []string
	if err := conn.SelectContext(context.Background(), &names, "SELECT name FROM pragma_table_info('"+table+"')"); err != nil {
		t.Fatalf("pragma_table_info(%s): %v", table, err)
	}
	out := map[string]bool{}
	for _, n := range names {
		out[n] = true
	}
	return out
}

func TestMigration009CreatesUserAndOwnership(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	// app_user / session 表存在且字段齐全。
	// 注意：migration 010 把 username 重建为 name（口令登录改造）。
	userCols := tableColumns(t, conn, "app_user")
	for _, c := range []string{"id", "name", "password_hash", "role", "created_at", "updated_at"} {
		if !userCols[c] {
			t.Fatalf("app_user missing column %q", c)
		}
	}
	if userCols["username"] {
		t.Fatalf("app_user should no longer have username column after migration 010")
	}
	sessionCols := tableColumns(t, conn, "session")
	for _, c := range []string{"id", "token_hash", "user_id", "created_at", "expires_at", "last_seen_at"} {
		if !sessionCols[c] {
			t.Fatalf("session missing column %q", c)
		}
	}

	// 9 张业务表都加了 user_id
	owned := []string{"portfolio", "watchlist", "analysis_run", "scheduled_job", "alert_rule", "alert_event", "notification", "report_template", "recommendation_run"}
	for _, tbl := range owned {
		if !tableColumns(t, conn, tbl)["user_id"] {
			t.Fatalf("table %q missing user_id column", tbl)
		}
	}

	// app_setting 的 user_id 拆分推迟到 Plan 2；此处不做断言。
}
