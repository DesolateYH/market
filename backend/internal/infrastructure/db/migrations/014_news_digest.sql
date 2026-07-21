CREATE TABLE IF NOT EXISTS news_digest (
  id              TEXT PRIMARY KEY,
  window_from     INTEGER NOT NULL,
  window_to       INTEGER NOT NULL,
  article_count   INTEGER NOT NULL,
  summary_md      TEXT NOT NULL DEFAULT '',
  industries_json TEXT NOT NULL DEFAULT '[]',
  model           TEXT NOT NULL DEFAULT '',
  status          TEXT NOT NULL,
  warnings_json   TEXT NOT NULL DEFAULT '[]',
  error_message   TEXT NOT NULL DEFAULT '',
  created_at      INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_news_digest_created ON news_digest(created_at DESC);
