-- AI 配置按用户化：新建独立表，每个用户一行。app_setting 保持全局，只装
-- source_config / smtp_config / ocr_config。
CREATE TABLE IF NOT EXISTS user_ai_config (
  user_id    TEXT PRIMARY KEY,
  value_json TEXT NOT NULL,
  updated_at INTEGER NOT NULL,
  FOREIGN KEY (user_id) REFERENCES app_user(id) ON DELETE CASCADE
);

-- 把现有全局 ai_config 复制给每个现有用户，保证行为不变。
INSERT OR IGNORE INTO user_ai_config (user_id, value_json, updated_at)
  SELECT u.id, s.value_json, CAST(strftime('%s','now') AS INTEGER)
  FROM app_user u
  CROSS JOIN app_setting s
  WHERE s.key = 'ai_config';

-- 删除遗留的全局 ai_config（已复制到每个用户）。
DELETE FROM app_setting WHERE key = 'ai_config';
