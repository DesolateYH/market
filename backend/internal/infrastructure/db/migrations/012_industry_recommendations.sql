CREATE TABLE IF NOT EXISTS industry_recommendation_run (
  industry_recommendation_run_id TEXT PRIMARY KEY,
  user_id        TEXT NOT NULL REFERENCES app_user(id) ON DELETE CASCADE,
  industry_key   TEXT NOT NULL,
  industry_label TEXT NOT NULL,
  status         TEXT NOT NULL,
  report_md      TEXT NOT NULL DEFAULT '',
  warnings_json  TEXT NOT NULL DEFAULT '[]',
  created_at     INTEGER NOT NULL,
  completed_at   INTEGER,
  error_message  TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_industry_run_user_created
  ON industry_recommendation_run(user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS industry_recommendation_pick (
  industry_recommendation_run_id TEXT NOT NULL
    REFERENCES industry_recommendation_run(industry_recommendation_run_id) ON DELETE CASCADE,
  code             TEXT NOT NULL,
  name             TEXT NOT NULL DEFAULT '',
  fund_type        TEXT NOT NULL DEFAULT '',
  return_1m        REAL NOT NULL DEFAULT 0,
  return_3m        REAL NOT NULL DEFAULT 0,
  return_6m        REAL NOT NULL DEFAULT 0,
  return_1y        REAL NOT NULL DEFAULT 0,
  manager          TEXT NOT NULL DEFAULT '',
  manager_star     INTEGER NOT NULL DEFAULT 0,
  rank_in_category INTEGER NOT NULL DEFAULT 0,
  category_total   INTEGER NOT NULL DEFAULT 0,
  scale_yi         REAL NOT NULL DEFAULT 0,
  score            REAL NOT NULL DEFAULT 0,
  reason           TEXT NOT NULL DEFAULT '',
  risk_note        TEXT NOT NULL DEFAULT '',
  position         INTEGER NOT NULL,
  PRIMARY KEY (industry_recommendation_run_id, code)
);
