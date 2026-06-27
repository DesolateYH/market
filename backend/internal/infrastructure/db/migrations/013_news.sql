CREATE TABLE IF NOT EXISTS news_item (
  news_item_id TEXT PRIMARY KEY,         -- sha1 of the article URL (de-dup key)
  title        TEXT NOT NULL,
  summary      TEXT NOT NULL DEFAULT '',
  url          TEXT NOT NULL,
  source_key   TEXT NOT NULL,
  source_label TEXT NOT NULL,
  category     TEXT NOT NULL,
  published_at INTEGER NOT NULL,
  fetched_at   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_news_published ON news_item(published_at DESC);
CREATE INDEX IF NOT EXISTS idx_news_source_cat ON news_item(source_key, category, published_at DESC);
