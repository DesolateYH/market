package repository

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// userScopedTables carry a user_id column, which means every account's rows sit
// in the same table as every other account's. A read or write that forgets the
// predicate is not a bug that shows up in testing — it returns *more* data, so
// the page renders, the request succeeds, and only a second account reveals it.
// This app has already shipped that bug once (/api/tasks had no isolation).
var userScopedTables = []string{
	"alert_event", "alert_rule", "analysis_run", "analysis_verdict",
	"analysis_verdict_outcome", "industry_recommendation_run", "notification",
	"portfolio", "portfolio_snapshot", "portfolio_trade", "recommendation_outcome",
	"recommendation_run", "report_template", "scheduled_job", "user_ai_config",
	"watchlist",
}

// scopedByParent are the statements that are safe without the predicate because
// the row's owner is checked one level up. Each entry is a substring of the
// statement and needs a reason, so that adding one is a decision rather than a
// way to silence the test.
var scopedByParent = map[string]string{
	// The id was produced by Create in the same request; no caller supplies it.
	"UPDATE analysis_run SET\n\t\t\tstatus = ?":                               "run lifecycle, id is server-generated",
	"UPDATE analysis_run SET status = ?, completed_at = ?, error_message = ?": "run lifecycle, id is server-generated",
	// Sweeps run without a user: they are maintenance over every account.
	"UPDATE analysis_run SET status = 'failed'":   "startup sweep, deliberately account-wide",
	"DELETE FROM analysis_run WHERE started_at <": "retention sweep, deliberately account-wide",
	// The parent row was already fetched under the account's scope.
	"portfolio_holding":             "child rows, parent portfolio is scoped by the caller",
	"watchlist_item":                "child rows, parent watchlist is scoped by the caller",
	"recommendation_target":         "child rows, parent run is scoped by the caller",
	"recommendation_action":         "child rows, parent run is scoped by the caller",
	"report_run":                    "scoped through its template, which is scoped",
	"job_run":                       "scoped through its scheduled_job, which is scoped",
	"UPDATE recommendation_run SET": "run lifecycle, id is server-generated",
	"UPDATE industry_recommendation_run\n\t\tSET": "run lifecycle, id is server-generated",
	"UPDATE industry_recommendation_run SET":      "run lifecycle, id is server-generated",
	"UPDATE scheduled_job SET last_run_at":        "cron bookkeeping, id comes from the job the scheduler just ran",
	"SELECT trade_date FROM portfolio_snapshot":   "daily sweep over ListAllOwned; no caller supplies the portfolio id",
	"INSERT INTO analysis_verdict_outcome":        "settlement writes by verdict id, which was read under scope",
	"UPDATE analysis_verdict_outcome":             "settlement writes by verdict id, which was read under scope",
	"SELECT verdict_id, entry_trade_date":         "settlement reads by verdict id, which was read under scope",
	"DELETE FROM alert_event WHERE fired_at <":    "retention sweep, deliberately account-wide",
	"DELETE FROM notification WHERE created_at <": "retention sweep, deliberately account-wide",
	"UPDATE portfolio SET user_id":                "one-off ownership backfill for pre-multi-account rows",
	"UPDATE watchlist SET user_id":                "one-off ownership backfill for pre-multi-account rows",
	"UPDATE analysis_run SET user_id":             "one-off ownership backfill for pre-multi-account rows",
	"UPDATE scheduled_job SET user_id":            "one-off ownership backfill for pre-multi-account rows",
	"UPDATE alert_rule SET user_id":               "one-off ownership backfill for pre-multi-account rows",
	"UPDATE alert_event SET user_id":              "one-off ownership backfill for pre-multi-account rows",
	"UPDATE notification SET user_id":             "one-off ownership backfill for pre-multi-account rows",
	"UPDATE report_template SET user_id":          "one-off ownership backfill for pre-multi-account rows",
	"UPDATE recommendation_run SET user_id":       "one-off ownership backfill for pre-multi-account rows",
}

// sqlBlock matches a backtick-quoted string, which is how every statement in
// this package is written.
var sqlBlock = regexp.MustCompile("(?s)`([^`]*)`")

func TestEveryStatementOnAUserOwnedTableIsScoped(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package dir: %v", err)
	}
	var offenders []string
	checked := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		body, err := os.ReadFile(filepath.Join(".", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		// Several scopedByParent keys span a line break, spelled with "\n\t\t".
		// On a checkout with core.autocrlf the file holds "\r\n\t\t" instead, so
		// those entries stopped matching and this test reported two allowlisted
		// lifecycle updates as unscoped writes — a security-shaped failure that
		// depended on the reader's git config. Normalising here keeps the rule
		// about the SQL rather than about the platform.
		for _, match := range sqlBlock.FindAllStringSubmatch(normalizeNewlines(string(body)), -1) {
			statement := match[1]
			if !readsOrWrites(statement) || !touchesUserTable(statement) {
				continue
			}
			checked++
			if strings.Contains(statement, "user_id") || allowed(statement) {
				continue
			}
			offenders = append(offenders, name+": "+firstLine(statement))
		}
	}

	if checked < 30 {
		t.Fatalf("expected the scan to reach the statements, only saw %d — the pattern has drifted", checked)
	}
	if len(offenders) > 0 {
		t.Fatalf("these statements touch a user-owned table without scoping to an account.\n"+
			"Add the predicate, or add an entry to scopedByParent with the reason it is safe:\n  %s",
			strings.Join(offenders, "\n  "))
	}
}

func readsOrWrites(statement string) bool {
	upper := strings.ToUpper(statement)
	for _, verb := range []string{"SELECT ", "UPDATE ", "DELETE FROM "} {
		if strings.Contains(upper, verb) {
			return true
		}
	}
	return false
}

func touchesUserTable(statement string) bool {
	for _, table := range userScopedTables {
		// Word-ish boundary: "portfolio" must not match "portfolio_holding".
		for _, prefix := range []string{"FROM ", "JOIN ", "UPDATE ", "INTO "} {
			if idx := strings.Index(statement, prefix+table); idx >= 0 {
				rest := statement[idx+len(prefix)+len(table):]
				if rest == "" || !isIdentRune(rest[0]) {
					return true
				}
			}
		}
	}
	return false
}

func isIdentRune(b byte) bool {
	return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func allowed(statement string) bool {
	for fragment := range scopedByParent {
		if strings.Contains(statement, fragment) {
			return true
		}
	}
	return false
}

func firstLine(statement string) string {
	trimmed := strings.TrimSpace(statement)
	if idx := strings.IndexByte(trimmed, '\n'); idx >= 0 {
		return strings.TrimSpace(trimmed[:idx])
	}
	return trimmed
}

func normalizeNewlines(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }
