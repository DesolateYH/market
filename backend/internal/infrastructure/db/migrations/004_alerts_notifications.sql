CREATE TABLE IF NOT EXISTS alert_rule (
  id TEXT PRIMARY KEY,
  portfolio_id TEXT NOT NULL REFERENCES portfolio(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  metric TEXT NOT NULL,                 -- holding_price_abs | holding_price_pct | portfolio_price_pct
  comparator TEXT NOT NULL,             -- gt | lt
  threshold REAL NOT NULL,
  code TEXT NOT NULL DEFAULT '',        -- required for holding_* metrics; '' for portfolio_*
  severity TEXT NOT NULL DEFAULT 'warning',
  channels_json TEXT NOT NULL DEFAULT '["inapp"]',
  cooldown_minutes INTEGER NOT NULL DEFAULT 60,
  enabled INTEGER NOT NULL DEFAULT 1,
  last_triggered_at INTEGER,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_alert_rule_portfolio ON alert_rule(portfolio_id);

CREATE TABLE IF NOT EXISTS alert_event (
  id TEXT PRIMARY KEY,
  rule_id TEXT NOT NULL REFERENCES alert_rule(id) ON DELETE CASCADE,
  portfolio_id TEXT NOT NULL,
  fired_at INTEGER NOT NULL,
  severity TEXT NOT NULL,
  message TEXT NOT NULL,
  observed_value REAL NOT NULL,
  threshold REAL NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_alert_event_portfolio_fired ON alert_event(portfolio_id, fired_at DESC);

CREATE TABLE IF NOT EXISTS notification (
  id TEXT PRIMARY KEY,
  kind TEXT NOT NULL,                   -- alert | system
  severity TEXT NOT NULL,
  title TEXT NOT NULL,
  body_md TEXT NOT NULL,
  payload_json TEXT NOT NULL DEFAULT '{}',
  read_at INTEGER,
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_notification_created ON notification(created_at DESC);
