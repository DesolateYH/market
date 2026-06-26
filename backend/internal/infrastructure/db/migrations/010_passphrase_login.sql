-- 010_passphrase_login.sql
-- 口令登录改造：去掉 app_user.username（NOT NULL UNIQUE，无法直接 DROP COLUMN），
-- 新增 name 显示名。采用 SQLite 标准表重建（与 007 同模式）。
-- 重建会清空 session（DROP TABLE app_user 时经 FK ON DELETE CASCADE 级联删除），
-- 用户改造后需重新登录一次。迁移在单事务内执行，foreign_keys 行为与 007 一致。
CREATE TABLE app_user_new (
  id            TEXT PRIMARY KEY,
  name          TEXT NOT NULL DEFAULT '',
  password_hash TEXT NOT NULL,
  role          TEXT NOT NULL DEFAULT 'user',
  created_at    INTEGER NOT NULL,
  updated_at    INTEGER NOT NULL
);

INSERT INTO app_user_new (id, name, password_hash, role, created_at, updated_at)
  SELECT id, username, password_hash, role, created_at, updated_at FROM app_user;

DROP TABLE app_user;
ALTER TABLE app_user_new RENAME TO app_user;
