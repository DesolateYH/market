-- A holding has only ever recorded its current amount plus a cost the user typed
-- in by hand. So "这笔到底赚了多少" depends on the user remembering to update a
-- number after every trade, "卖掉的那部分赚了多少" has no answer at all, and a
-- screenshot import wipes the hand-typed cost because the screenshot never had it.
--
-- portfolio_trade is the ledger those answers come from: one row per 买入/卖出/分红,
-- from which cost basis and realized P&L are derived instead of remembered.
--
-- shares is nullable on purpose. Holdings here are amount-based, and a buy-only
-- history yields an exact cost basis from amounts alone, so requiring a share
-- count would block the common case for the sake of the rare one. Shares only
-- become necessary once something is sold — amortizing cost across a partial sale
-- cannot be guessed from cash figures — and the derivation reports that it cannot
-- compute rather than defaulting to zero.
CREATE TABLE IF NOT EXISTS portfolio_trade (
  id           TEXT NOT NULL PRIMARY KEY,
  user_id      TEXT NOT NULL,
  portfolio_id TEXT NOT NULL REFERENCES portfolio(id) ON DELETE CASCADE,
  code         TEXT NOT NULL,
  name         TEXT NOT NULL DEFAULT '',
  side         TEXT NOT NULL,
  trade_date   TEXT NOT NULL,
  amount       REAL NOT NULL,
  shares       REAL,
  fee          REAL NOT NULL DEFAULT 0,
  note         TEXT NOT NULL DEFAULT '',
  -- Milliseconds, unlike every other created_at in this schema, hence the suffix.
  -- This column is the same-day tie-breaker for amortization order: a buy and a
  -- sell on one day amortize differently depending which came first, and the
  -- insertion order is the only evidence of that. At second resolution a CSV
  -- import lands a whole day's rows on the same tick and the order becomes
  -- arbitrary.
  created_at_ms INTEGER NOT NULL
);

-- The read is always "this portfolio's ledger, by day" — newest first for the
-- tab, oldest first for the derivation.
CREATE INDEX IF NOT EXISTS idx_portfolio_trade_ledger
  ON portfolio_trade(portfolio_id, user_id, trade_date, created_at_ms);
