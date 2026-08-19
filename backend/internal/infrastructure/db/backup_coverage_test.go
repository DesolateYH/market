package db

import (
	"context"
	"fmt"
	"testing"
)

// backupCoverage is every table that carries a user_id, with what the backup does
// about it. The list mirrors backupEnvelope in
// internal/interfaces/http/handlers_backup.go.
//
// The reason this is a schema-driven test and not a comment: the backup claimed for
// months to hold "everything the signed-in user owns" while missing the report
// templates and the schedules, and nothing failed. A new user-owned table is
// invisible to a backup until someone restores onto a fresh box and finds the gap,
// which is the worst possible moment. Adding one now means writing a line here and
// deciding which side it falls on.
var backupCoverage = map[string]string{
	// In the backup: authored configuration.
	"portfolio":       "in backup",
	"portfolio_trade": "in backup",
	"watchlist":       "in backup",
	"alert_rule":      "in backup",
	"report_template": "in backup",
	"scheduled_job":   "in backup",

	// Out: generated history. Reproducible from the configuration above, and
	// including it would make a backup file a database dump under a smaller name.
	"alert_event":                 "generated: what the rules reported",
	"analysis_run":                "generated: AI analysis history",
	"analysis_verdict":            "generated: extracted from an analysis run",
	"analysis_verdict_outcome":    "generated: scored from market data after the fact",
	"recommendation_run":          "generated: AI rebalance history",
	"recommendation_outcome":      "generated: scored after the fact",
	"industry_recommendation_run": "generated: AI sector-pick history",
	"portfolio_snapshot":          "generated: recorded daily from live quotes",
	"notification":                "generated: an inbox, not a setting",

	// Out: this deployment's own state, which must not travel in a file.
	"login_event": "audit trail of this deployment, not of the account",
	"session":     "live credentials — restoring them would hand out valid logins",
	// Deliberate and important: the config holds an API key. A backup file gets
	// mailed around and dropped in cloud storage; a credential must not ride along.
	"user_ai_config": "holds an API key — never leaves the server in a file",
}

// TestBackupCoversEveryUserOwnedTable reads the schema and insists every table with
// a user_id has been considered.
func TestBackupCoversEveryUserOwnedTable(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()
	ctx := context.Background()
	if err := Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	var tables []string
	if err := conn.SelectContext(ctx, &tables,
		`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`); err != nil {
		t.Fatalf("list tables: %v", err)
	}

	owned := map[string]bool{}
	for _, table := range tables {
		var columns []string
		// Table names come from sqlite_master, not from input.
		if err := conn.SelectContext(ctx, &columns,
			fmt.Sprintf(`SELECT name FROM pragma_table_info('%s')`, table)); err != nil {
			t.Fatalf("columns of %s: %v", table, err)
		}
		for _, column := range columns {
			if column == "user_id" {
				owned[table] = true
			}
		}
	}
	if len(owned) < 15 {
		t.Fatalf("only %d user-owned tables found; the scan has drifted from the schema", len(owned))
	}

	for table := range owned {
		if _, decided := backupCoverage[table]; !decided {
			t.Errorf("%s carries a user_id and the backup has no position on it. Either add it to "+
				"backupEnvelope, or list it here with the reason it stays out — a user-owned table "+
				"nobody decided about is one that goes missing on a restore.", table)
		}
	}
	for table := range backupCoverage {
		if !owned[table] {
			t.Errorf("%s is listed here but no longer carries a user_id; if it was renamed or dropped, "+
				"update this list so it keeps meaning something", table)
		}
	}
}

// The one entry worth its own test: an API key must never travel in a file a user
// mails to themselves or drops in cloud storage.
func TestBackupNeverCarriesTheAIConfig(t *testing.T) {
	if got := backupCoverage["user_ai_config"]; got == "in backup" {
		t.Fatal("the AI config holds an API key and must not be exportable")
	}
}
