-- The performance curve was built from completed analysis runs, so it only
-- advanced when the user asked an AI to look at the portfolio. A portfolio
-- nobody analysed had no curve at all, and one analysed twice in an afternoon
-- had two points an hour apart.
--
-- portfolio_snapshot records each portfolio's market value once per trading day,
-- independent of analyses, so the curve is a real equity curve. One row per
-- (portfolio, day): re-running on the same day updates that day's value.
CREATE TABLE IF NOT EXISTS portfolio_snapshot (
  id            TEXT NOT NULL PRIMARY KEY,
  user_id       TEXT NOT NULL,
  portfolio_id  TEXT NOT NULL REFERENCES portfolio(id) ON DELETE CASCADE,
  trade_date    TEXT NOT NULL,
  observed_at   INTEGER NOT NULL,
  total_value   REAL NOT NULL,
  cash_amount   REAL NOT NULL,
  holdings_json TEXT NOT NULL DEFAULT '[]'
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_portfolio_snapshot_day
  ON portfolio_snapshot(portfolio_id, trade_date);

-- The read is always "this portfolio's snapshots since T, oldest first".
CREATE INDEX IF NOT EXISTS idx_portfolio_snapshot_series
  ON portfolio_snapshot(portfolio_id, user_id, observed_at);
