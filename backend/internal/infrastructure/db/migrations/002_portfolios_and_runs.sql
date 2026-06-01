CREATE TABLE IF NOT EXISTS portfolio (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS portfolio_holding (
  portfolio_id TEXT NOT NULL REFERENCES portfolio(id) ON DELETE CASCADE,
  code TEXT NOT NULL,
  amount REAL NOT NULL,
  position INTEGER NOT NULL,
  PRIMARY KEY (portfolio_id, code)
);

CREATE TABLE IF NOT EXISTS watchlist (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS watchlist_item (
  watchlist_id TEXT NOT NULL REFERENCES watchlist(id) ON DELETE CASCADE,
  code TEXT NOT NULL,
  note TEXT NOT NULL DEFAULT '',
  position INTEGER NOT NULL,
  PRIMARY KEY (watchlist_id, code)
);

CREATE TABLE IF NOT EXISTS analysis_run (
  id TEXT PRIMARY KEY,
  portfolio_id TEXT NOT NULL REFERENCES portfolio(id) ON DELETE CASCADE,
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
CREATE INDEX IF NOT EXISTS idx_analysis_run_portfolio_started
  ON analysis_run(portfolio_id, started_at DESC);

CREATE TABLE IF NOT EXISTS market_data_cache (
  code TEXT NOT NULL,
  observed_at INTEGER NOT NULL,
  source TEXT NOT NULL DEFAULT '',
  quote_json TEXT NOT NULL,
  PRIMARY KEY (code, observed_at)
);
CREATE INDEX IF NOT EXISTS idx_market_cache_code_time
  ON market_data_cache(code, observed_at DESC);
