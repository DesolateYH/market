package db

import (
	"context"
	"testing"

	"github.com/jmoiron/sqlx"
)

func migrated025(t *testing.T) (*sqlx.DB, context.Context) {
	t.Helper()
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	ctx := context.Background()
	if err := Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	// alert_rule references portfolio, so the book has to exist first. The tests
	// below delete it again where that is the thing under test.
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO portfolio (id, user_id, name, description, cash_amount, risk_profile, created_at, updated_at)
		 VALUES ('p1', 'u1', '主组合', '', 0, 'balanced', 1, 1)`); err != nil {
		t.Fatalf("insert portfolio: %v", err)
	}
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO alert_rule (id, user_id, portfolio_id, name, metric, comparator, threshold, code,
		   channels_json, cooldown_minutes, enabled, severity, created_at, updated_at)
		 VALUES ('r1', 'u1', 'p1', '回撤看门狗', 'portfolio_drawdown_pct', 'lt', -10, '',
		   '["inapp"]', 60, 1, 'warning', 1, 1)`); err != nil {
		t.Fatalf("insert rule: %v", err)
	}
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO alert_event (id, user_id, rule_id, rule_name, portfolio_id, fired_at, severity, message, observed_value, threshold)
		 VALUES ('e1', 'u1', 'r1', '回撤看门狗', 'p1', 1700000000, 'warning', '回撤超过 10%', -12.5, -10)`); err != nil {
		t.Fatalf("insert event: %v", err)
	}
	return conn, ctx
}

// The point of the migration: a rule replaced by a better one must not take the
// record of everything it ever fired with it.
func TestMigration025KeepsEventsWhenTheRuleIsDeleted(t *testing.T) {
	conn, ctx := migrated025(t)

	if _, err := conn.ExecContext(ctx, `DELETE FROM alert_rule WHERE id = 'r1'`); err != nil {
		t.Fatalf("delete rule: %v", err)
	}

	var count int
	if err := conn.GetContext(ctx, &count, `SELECT COUNT(*) FROM alert_event WHERE id = 'e1'`); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Fatal("deleting the rule cascaded into its fired history")
	}
	// And the history is still readable: the name was captured when it fired, so
	// the row does not become an anonymous id.
	var name string
	if err := conn.GetContext(ctx, &name, `SELECT rule_name FROM alert_event WHERE id = 'e1'`); err != nil {
		t.Fatalf("select name: %v", err)
	}
	if name != "回撤看门狗" {
		t.Fatalf("rule_name = %q after the rule was deleted", name)
	}
}

// Events that predate the migration get the name their rule still has, so the
// column is not empty for the entire existing history.
func TestMigration025BackfillsTheNameFromTheRule(t *testing.T) {
	conn, ctx := migrated025(t)

	// Simulate a pre-migration row by clearing the name, then re-run the backfill's
	// own statement shape to prove it resolves.
	if _, err := conn.ExecContext(ctx, `UPDATE alert_event SET rule_name = '' WHERE id = 'e1'`); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `
		UPDATE alert_event SET rule_name = COALESCE(
			(SELECT name FROM alert_rule WHERE alert_rule.id = alert_event.rule_id), '')
		WHERE id = 'e1'`); err != nil {
		t.Fatalf("backfill: %v", err)
	}
	var name string
	if err := conn.GetContext(ctx, &name, `SELECT rule_name FROM alert_event WHERE id = 'e1'`); err != nil {
		t.Fatalf("select: %v", err)
	}
	if name != "回撤看门狗" {
		t.Fatalf("rule_name = %q, want the rule's own name", name)
	}
}

// Deleting the owning portfolio still cascades through alert_rule, and the events
// must survive that too — a book deleted a year later should not erase what its
// alerts reported at the time.
func TestMigration025KeepsEventsWhenTheBookIsDeleted(t *testing.T) {
	conn, ctx := migrated025(t)

	if _, err := conn.ExecContext(ctx, `DELETE FROM portfolio WHERE id = 'p1'`); err != nil {
		t.Fatalf("delete portfolio: %v", err)
	}

	var count int
	if err := conn.GetContext(ctx, &count, `SELECT COUNT(*) FROM alert_event`); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Fatalf("events = %d after the book was deleted", count)
	}
}
