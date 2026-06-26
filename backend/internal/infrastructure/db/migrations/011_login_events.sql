-- 登录/会话审计事件
CREATE TABLE IF NOT EXISTS login_event (
  id          TEXT PRIMARY KEY,
  user_id     TEXT,                 -- 成功/登出有值；失败为 NULL（口令不匹配任何账号）
  event_type  TEXT NOT NULL,        -- 'login_success' | 'login_failure' | 'logout'
  ip          TEXT NOT NULL DEFAULT '',
  user_agent  TEXT NOT NULL DEFAULT '',
  created_at  INTEGER NOT NULL      -- Unix 秒
);
CREATE INDEX IF NOT EXISTS idx_login_event_user    ON login_event(user_id);
CREATE INDEX IF NOT EXISTS idx_login_event_created ON login_event(created_at);
