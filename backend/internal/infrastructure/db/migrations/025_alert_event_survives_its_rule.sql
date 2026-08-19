-- 025_alert_event_survives_its_rule.sql
-- Deleting an alert rule cascaded into alert_event and destroyed every record of
-- what that rule had ever fired. The events page is the one history of what the app
-- actually told you and when; a rule replaced by a better one should not take that
-- history with it. This is the same stance the app already takes for portfolios,
-- where archiving exists precisely because deleting destroys the record that
-- justifies keeping the thing.
--
-- rule_id keeps pointing at the rule while it exists, and simply dangles afterwards
-- — the events page already renders a dash for an unresolvable rule, and the CSV
-- export already leaves the column blank rather than inventing a label. rule_name
-- is captured when the event fires so the history stays readable regardless: it is
-- the name the rule had at the time, which is what a record of a past firing should
-- say even if the rule was later renamed.
--
-- Scoping does not depend on the rule: alert_event carries its own user_id
-- (migration 009), so an orphaned event is still only visible to its owner.
--
-- The migrator runs each file in one transaction, where PRAGMA foreign_keys is a
-- no-op, and the copy below only moves rows that already satisfied the old
-- constraint.

CREATE TABLE alert_event_new (
  id TEXT PRIMARY KEY,
  rule_id TEXT NOT NULL,
  rule_name TEXT NOT NULL DEFAULT '',
  portfolio_id TEXT NOT NULL,
  fired_at INTEGER NOT NULL,
  severity TEXT NOT NULL,
  message TEXT NOT NULL,
  observed_value REAL NOT NULL,
  threshold REAL NOT NULL,
  user_id TEXT NOT NULL DEFAULT ''
);

-- Existing rows get the name their rule still has. Where the rule is already gone
-- the name stays empty rather than being guessed at.
INSERT INTO alert_event_new (id, rule_id, rule_name, portfolio_id, fired_at, severity, message, observed_value, threshold, user_id)
SELECT e.id, e.rule_id, COALESCE(r.name, ''), e.portfolio_id, e.fired_at, e.severity, e.message, e.observed_value, e.threshold, e.user_id
FROM alert_event e LEFT JOIN alert_rule r ON r.id = e.rule_id;

DROP TABLE alert_event;
ALTER TABLE alert_event_new RENAME TO alert_event;

CREATE INDEX IF NOT EXISTS idx_alert_event_portfolio_fired ON alert_event(portfolio_id, fired_at DESC);
CREATE INDEX IF NOT EXISTS idx_alert_event_user ON alert_event(user_id);
CREATE INDEX IF NOT EXISTS idx_alert_event_user_fired ON alert_event(user_id, fired_at DESC);
-- New: the per-rule firing counts the alerts page shows, so "which of my rules is
-- screaming" is one indexed scan rather than a walk of the whole history.
CREATE INDEX IF NOT EXISTS idx_alert_event_rule_fired ON alert_event(rule_id, fired_at DESC);
