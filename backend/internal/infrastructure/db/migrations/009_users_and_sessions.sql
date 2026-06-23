-- 用户与会话
CREATE TABLE IF NOT EXISTS app_user (
  id            TEXT PRIMARY KEY,
  username      TEXT NOT NULL UNIQUE,
  password_hash TEXT NOT NULL,
  role          TEXT NOT NULL DEFAULT 'user',
  created_at    INTEGER NOT NULL,
  updated_at    INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS session (
  id           TEXT PRIMARY KEY,
  token_hash   TEXT NOT NULL UNIQUE,
  user_id      TEXT NOT NULL REFERENCES app_user(id) ON DELETE CASCADE,
  created_at   INTEGER NOT NULL,
  expires_at   INTEGER NOT NULL,
  last_seen_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_session_user ON session(user_id);
CREATE INDEX IF NOT EXISTS idx_session_expires ON session(expires_at);

-- 顶层业务表归属列（默认 '' 表示"无主"，由启动回填指派）
ALTER TABLE portfolio ADD COLUMN user_id TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_portfolio_user ON portfolio(user_id);

ALTER TABLE watchlist ADD COLUMN user_id TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_watchlist_user ON watchlist(user_id);

ALTER TABLE analysis_run ADD COLUMN user_id TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_analysis_run_user ON analysis_run(user_id);

ALTER TABLE scheduled_job ADD COLUMN user_id TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_scheduled_job_user ON scheduled_job(user_id);

ALTER TABLE alert_rule ADD COLUMN user_id TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_alert_rule_user ON alert_rule(user_id);

ALTER TABLE alert_event ADD COLUMN user_id TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_alert_event_user ON alert_event(user_id);

ALTER TABLE notification ADD COLUMN user_id TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_notification_user ON notification(user_id);

ALTER TABLE report_template ADD COLUMN user_id TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_report_template_user ON report_template(user_id);

ALTER TABLE recommendation_run ADD COLUMN user_id TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_recommendation_run_user ON recommendation_run(user_id);

-- 注意：app_setting 的 user_id 拆分（重建为复合主键 (user_id, key)）推迟到 Plan 2，
-- 与"设置服务作用域化"一并进行，避免 Plan 1 出现 settings 仓储与 schema 不一致的中间态。
