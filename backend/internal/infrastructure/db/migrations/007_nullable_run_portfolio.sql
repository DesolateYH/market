-- 007_nullable_run_portfolio.sql
-- Allow analysis_run rows without a portfolio (quick analysis). A NULL foreign
-- key is exempt from FK enforcement in SQLite, so portfolio-less runs are valid.
--
-- The migrator runs each file inside a single transaction (see migrator.go),
-- where PRAGMA foreign_keys=OFF/ON is a no-op. We omit those PRAGMAs: the table
-- rebuild only copies existing rows, all of which already have a valid non-NULL
-- portfolio_id, so the INSERT...SELECT never trips an FK check.

CREATE TABLE analysis_run_new (
  id TEXT PRIMARY KEY,
  portfolio_id TEXT REFERENCES portfolio(id) ON DELETE CASCADE,
  triggered_by TEXT NOT NULL,
  status TEXT NOT NULL,
  started_at INTEGER NOT NULL,
  completed_at INTEGER,
  source_config_json TEXT NOT NULL DEFAULT '{}',
  holdings_json TEXT NOT NULL DEFAULT '[]',
  summary_json TEXT NOT NULL DEFAULT '{}',
  report_md TEXT NOT NULL DEFAULT '',
  warnings_json TEXT NOT NULL DEFAULT '[]',
  source_results_json TEXT NOT NULL DEFAULT '[]',
  data_sources_json TEXT NOT NULL DEFAULT '[]',
  error_message TEXT NOT NULL DEFAULT ''
);

INSERT INTO analysis_run_new SELECT * FROM analysis_run;
DROP TABLE analysis_run;
ALTER TABLE analysis_run_new RENAME TO analysis_run;

CREATE INDEX IF NOT EXISTS idx_analysis_run_portfolio_started
  ON analysis_run(portfolio_id, started_at DESC);
