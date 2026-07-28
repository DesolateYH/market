package db

import (
	"context"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
)

// The hot read paths all look like "this user's rows, newest first, first
// page". With an index on (user_id) alone SQLite finds the rows by index and
// then sorts them in a temporary B-tree — every page load re-sorts every row
// the user has ever accumulated. A year of audit entries or a few thousand
// notifications turn a paged list into a full sort.
//
// Likewise the housekeeping deletes filter on a timestamp alone, so an index
// whose first column is something else can't be used at all.
func TestHotQueriesUseAnIndexAndDoNotSort(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()
	if err := Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	for _, tc := range []struct {
		name  string
		query string
		args  int
	}{
		{"notification page", `SELECT id FROM notification WHERE user_id = ? ORDER BY created_at DESC LIMIT 50`, 1},
		{"login event page", `SELECT id FROM login_event WHERE user_id = ? ORDER BY created_at DESC LIMIT 50`, 1},
		{"alert event page", `SELECT id FROM alert_event WHERE user_id = ? ORDER BY fired_at DESC LIMIT 50`, 1},
		{"market cache prune", `DELETE FROM market_data_cache WHERE observed_at < ?`, 1},
		{"session prune", `DELETE FROM session WHERE expires_at < ?`, 1},
		{"login event prune", `DELETE FROM login_event WHERE created_at < ?`, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := queryPlan(t, conn, tc.query, tc.args)
			if strings.Contains(plan, "TEMP B-TREE") {
				t.Errorf("sorts in memory instead of reading an index in order:\n  %s", plan)
			}
			if strings.Contains(plan, "SCAN") {
				t.Errorf("scans the whole table:\n  %s", plan)
			}
		})
	}
}

func queryPlan(t *testing.T, conn *sqlx.DB, query string, argCount int) string {
	t.Helper()
	args := make([]any, argCount)
	for i := range args {
		args[i] = "x"
	}
	rows, err := conn.Query("EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatalf("EXPLAIN: %v", err)
	}
	defer rows.Close()

	var steps []string
	for rows.Next() {
		var id, parent, notUsed int
		var detail string
		if err := rows.Scan(&id, &parent, &notUsed, &detail); err != nil {
			t.Fatalf("scan plan: %v", err)
		}
		steps = append(steps, detail)
	}
	return strings.Join(steps, " | ")
}
