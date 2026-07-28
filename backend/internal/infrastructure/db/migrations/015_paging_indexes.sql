-- The user-scoped lists are all "this user's rows, newest first, first page",
-- but the indexes covered only (user_id): SQLite found the rows by index and
-- then sorted them in a temp B-tree, re-sorting everything the account has
-- accumulated on every page load. Composite indexes let it read in order.
CREATE INDEX IF NOT EXISTS idx_notification_user_created ON notification(user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_login_event_user_created ON login_event(user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_alert_event_user_fired ON alert_event(user_id, fired_at DESC);

-- The housekeeping sweep filters on observed_at alone; the existing index is
-- (code, observed_at), whose leading column it cannot use, so the 12-hourly
-- prune scanned the largest table in the database.
CREATE INDEX IF NOT EXISTS idx_market_cache_observed ON market_data_cache(observed_at);
