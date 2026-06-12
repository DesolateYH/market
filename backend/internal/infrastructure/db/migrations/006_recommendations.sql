ALTER TABLE portfolio ADD COLUMN cash_amount REAL NOT NULL DEFAULT 0;
ALTER TABLE portfolio ADD COLUMN risk_profile TEXT NOT NULL DEFAULT 'balanced';

ALTER TABLE portfolio_holding ADD COLUMN cost_amount REAL NOT NULL DEFAULT 0;
ALTER TABLE portfolio_holding ADD COLUMN yesterday_gain REAL NOT NULL DEFAULT 0;
ALTER TABLE portfolio_holding ADD COLUMN holding_gain REAL NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS recommendation_run (
  recommendation_run_id TEXT PRIMARY KEY,
  portfolio_id TEXT NOT NULL REFERENCES portfolio(id) ON DELETE CASCADE,
  triggered_by TEXT NOT NULL,
  status TEXT NOT NULL,
  risk_profile TEXT NOT NULL,
  cash_amount REAL NOT NULL,
  total_asset_amount REAL NOT NULL,
  report_md TEXT NOT NULL DEFAULT '',
  warnings_json TEXT NOT NULL DEFAULT '[]',
  created_at INTEGER NOT NULL,
  completed_at INTEGER,
  executed_at INTEGER,
  error_message TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_recommendation_run_portfolio_created
  ON recommendation_run(portfolio_id, created_at DESC);

CREATE TABLE IF NOT EXISTS recommendation_target (
  recommendation_run_id TEXT NOT NULL REFERENCES recommendation_run(recommendation_run_id) ON DELETE CASCADE,
  code TEXT NOT NULL,
  name TEXT NOT NULL DEFAULT '',
  target_weight REAL NOT NULL,
  reason TEXT NOT NULL DEFAULT '',
  risk_note TEXT NOT NULL DEFAULT '',
  is_new INTEGER NOT NULL DEFAULT 0,
  validated INTEGER NOT NULL DEFAULT 0,
  warning TEXT NOT NULL DEFAULT '',
  position INTEGER NOT NULL,
  PRIMARY KEY (recommendation_run_id, code)
);

CREATE TABLE IF NOT EXISTS recommendation_action (
  recommendation_run_id TEXT NOT NULL REFERENCES recommendation_run(recommendation_run_id) ON DELETE CASCADE,
  action_type TEXT NOT NULL,
  code TEXT NOT NULL,
  name TEXT NOT NULL DEFAULT '',
  amount REAL NOT NULL,
  current_weight REAL NOT NULL,
  target_weight REAL NOT NULL,
  reason TEXT NOT NULL DEFAULT '',
  executable INTEGER NOT NULL DEFAULT 0,
  warning TEXT NOT NULL DEFAULT '',
  position INTEGER NOT NULL,
  PRIMARY KEY (recommendation_run_id, action_type, code)
);
