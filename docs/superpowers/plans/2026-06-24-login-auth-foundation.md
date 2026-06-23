# 登录认证基座（Plan 1 / 共 3）实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 引入用户与会话的数据模型、认证服务、鉴权中间件、管理员初始化与历史数据回填，并提供注册/登录/登出/me/改密接口——让"登录"端到端可用。

**Architecture:** Go + Gin + SQLite，沿用现有 DDD 分层（`domain` → `application` → `infrastructure/repository` → `interfaces/http`）。新增迁移 `009`；新增 `app_user` / `session` 表，并给 9 张顶层业务表加 `user_id` 列、给 `app_setting` 加 `user_id` 并改主键。认证用服务端不透明 token（`Authorization: Bearer`，sha-256 存储），密码用 bcrypt。**本计划只让认证端点可用，不在现有业务路由上强制鉴权**（强制鉴权 + `userID` 贯穿放到 Plan 2，连同其测试一起改），以保证现有测试全程绿色。

**Tech Stack:** Go 1.25、`github.com/jmoiron/sqlx`、`modernc.org/sqlite`、`github.com/google/uuid`、`golang.org/x/crypto/bcrypt`、`gin-gonic/gin`。

参考 spec：`docs/superpowers/specs/2026-06-24-login-multi-user-isolation-design.md`

---

## 关键约定（跨任务一致，先读）

- 管理员固定 ID 常量：`"00000000-0000-0000-0000-000000000001"`。
- 全局设置作用域常量：`"__global__"`。
- 会话 TTL：30 天；`last_seen` 写入节流间隔：1 小时。
- 仓储"是否存在"统一用 `(value, found, error)` 三返回值（对齐既有 `SettingsRepository.Get`），**不**跨层传递 `repository.ErrNotFound`。
- 9 张顶层业务表：`portfolio`、`watchlist`、`analysis_run`、`scheduled_job`、`alert_rule`、`alert_event`、`notification`、`report_template`、`recommendation_run`。
- 所有后端命令在 `backend/` 目录下执行。

---

## Task 1: 迁移 009（用户/会话表 + 归属列 + app_setting 重建）

**Files:**
- Create: `backend/internal/infrastructure/db/migrations/009_users_and_sessions.sql`
- Test: `backend/internal/infrastructure/db/migrator_009_test.go`

- [ ] **Step 1: 写失败测试**

创建 `backend/internal/infrastructure/db/migrator_009_test.go`：

```go
package db

import (
	"context"
	"testing"
)

func tableColumns(t *testing.T, conn interface {
	SelectContext(ctx context.Context, dest interface{}, query string, args ...interface{}) error
}, table string) map[string]bool {
	t.Helper()
	type col struct {
		Name string `db:"name"`
	}
	var cols []col
	if err := conn.SelectContext(context.Background(), &cols, "PRAGMA table_info("+table+")"); err != nil {
		t.Fatalf("PRAGMA table_info(%s): %v", table, err)
	}
	out := map[string]bool{}
	for _, c := range cols {
		out[c.Name] = true
	}
	return out
}

func TestMigration009CreatesUserAndOwnership(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	// app_user / session 表存在且字段齐全
	userCols := tableColumns(t, conn, "app_user")
	for _, c := range []string{"id", "username", "password_hash", "role", "created_at", "updated_at"} {
		if !userCols[c] {
			t.Fatalf("app_user missing column %q", c)
		}
	}
	sessionCols := tableColumns(t, conn, "session")
	for _, c := range []string{"id", "token_hash", "user_id", "created_at", "expires_at", "last_seen_at"} {
		if !sessionCols[c] {
			t.Fatalf("session missing column %q", c)
		}
	}

	// 9 张业务表都加了 user_id
	owned := []string{"portfolio", "watchlist", "analysis_run", "scheduled_job", "alert_rule", "alert_event", "notification", "report_template", "recommendation_run"}
	for _, tbl := range owned {
		if !tableColumns(t, conn, tbl)["user_id"] {
			t.Fatalf("table %q missing user_id column", tbl)
		}
	}

	// app_setting 有 user_id 列
	if !tableColumns(t, conn, "app_setting")["user_id"] {
		t.Fatal("app_setting missing user_id column")
	}
}
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `cd backend && go test ./internal/infrastructure/db/ -run TestMigration009 -v`
Expected: FAIL（`app_user` 不存在 / 缺 `user_id` 列）。

- [ ] **Step 3: 写迁移 SQL**

创建 `backend/internal/infrastructure/db/migrations/009_users_and_sessions.sql`：

```sql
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

-- app_setting 重建：加 user_id，主键改为 (user_id, key)
CREATE TABLE app_setting_new (
  user_id    TEXT NOT NULL DEFAULT '',
  key        TEXT NOT NULL,
  value_json TEXT NOT NULL,
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (user_id, key)
);
INSERT INTO app_setting_new (user_id, key, value_json, updated_at)
  SELECT '', key, value_json, updated_at FROM app_setting;
DROP TABLE app_setting;
ALTER TABLE app_setting_new RENAME TO app_setting;
```

> 说明：迁移整体在单事务里执行（见 `migrator.go` 的 `applyOne`），多语句一次 `Exec` 与既有 `007_nullable_run_portfolio.sql` 的"建新表→拷贝→改名"一致。

- [ ] **Step 4: 运行测试，确认通过**

Run: `cd backend && go test ./internal/infrastructure/db/ -run TestMigration009 -v`
Expected: PASS。

- [ ] **Step 5: 跑全量迁移相关测试，确认未破坏既有迁移**

Run: `cd backend && go test ./internal/infrastructure/db/...`
Expected: PASS。

- [ ] **Step 6: 提交**

```bash
cd backend && git add internal/infrastructure/db/migrations/009_users_and_sessions.sql internal/infrastructure/db/migrator_009_test.go
git commit -m "feat(db): migration 009 — users, sessions, ownership columns"
```

---

## Task 2: 领域类型 user/session（结构、校验、错误）

**Files:**
- Create: `backend/internal/domain/user.go`
- Test: `backend/internal/domain/user_test.go`

- [ ] **Step 1: 写失败测试**

创建 `backend/internal/domain/user_test.go`：

```go
package domain

import (
	"errors"
	"testing"
)

func TestNormalizeUsername(t *testing.T) {
	if got := NormalizeUsername("  Alice  "); got != "alice" {
		t.Fatalf("NormalizeUsername = %q", got)
	}
}

func TestValidateUsername(t *testing.T) {
	if err := ValidateUsername("alice_01"); err != nil {
		t.Fatalf("valid username rejected: %v", err)
	}
	for _, bad := range []string{"ab", "has space", "符号", "a@b", ""} {
		if err := ValidateUsername(bad); !errors.Is(err, ErrInvalidUsername) {
			t.Fatalf("expected ErrInvalidUsername for %q, got %v", bad, err)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	if err := ValidatePassword("longenough"); err != nil {
		t.Fatalf("valid password rejected: %v", err)
	}
	if err := ValidatePassword("short"); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("expected ErrInvalidPassword for short, got %v", err)
	}
	// bcrypt 输入上限 72 字节
	long := make([]byte, 73)
	for i := range long {
		long[i] = 'a'
	}
	if err := ValidatePassword(string(long)); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("expected ErrInvalidPassword for >72 bytes, got %v", err)
	}
}

func TestRoleNormalized(t *testing.T) {
	if RoleAdmin.Normalized() != RoleAdmin {
		t.Fatal("admin should stay admin")
	}
	if Role("garbage").Normalized() != RoleUser {
		t.Fatal("unknown role should normalize to user")
	}
}
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `cd backend && go test ./internal/domain/ -run 'TestNormalizeUsername|TestValidateUsername|TestValidatePassword|TestRoleNormalized' -v`
Expected: FAIL（未定义）。

- [ ] **Step 3: 写实现**

创建 `backend/internal/domain/user.go`：

```go
package domain

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

type Role string

const (
	RoleAdmin Role = "admin"
	RoleUser  Role = "user"
)

// Normalized 把未知角色归一为普通用户。
func (r Role) Normalized() Role {
	if r == RoleAdmin {
		return RoleAdmin
	}
	return RoleUser
}

type User struct {
	ID           string
	Username     string
	PasswordHash string
	Role         Role
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type Session struct {
	ID         string
	TokenHash  string
	UserID     string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastSeenAt time.Time
}

var (
	ErrInvalidUsername    = errors.New("invalid username")
	ErrInvalidPassword    = errors.New("invalid password")
	ErrUsernameTaken      = errors.New("username already taken")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrSessionExpired     = errors.New("session expired")
	ErrSessionNotFound    = errors.New("session not found")
	ErrUserNotFound       = errors.New("user not found")
)

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,32}$`)

// NormalizeUsername 去空白并小写，用于大小写不敏感唯一。
func NormalizeUsername(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func ValidateUsername(raw string) error {
	if !usernamePattern.MatchString(strings.TrimSpace(raw)) {
		return ErrInvalidUsername
	}
	return nil
}

// ValidatePassword 要求 8..72 字节（72 为 bcrypt 输入上限）。
func ValidatePassword(pw string) error {
	if len(pw) < 8 || len(pw) > 72 {
		return ErrInvalidPassword
	}
	return nil
}
```

- [ ] **Step 4: 运行测试，确认通过**

Run: `cd backend && go test ./internal/domain/ -run 'TestNormalizeUsername|TestValidateUsername|TestValidatePassword|TestRoleNormalized' -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
cd backend && git add internal/domain/user.go internal/domain/user_test.go
git commit -m "feat(domain): user/session types, validation, auth errors"
```

---

## Task 3: UserRepository

**Files:**
- Create: `backend/internal/infrastructure/repository/user_repo.go`
- Test: `backend/internal/infrastructure/repository/user_repo_test.go`

- [ ] **Step 1: 写失败测试**

创建 `backend/internal/infrastructure/repository/user_repo_test.go`：

```go
package repository

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newUserRepoForTest(t *testing.T) *UserRepository {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewUserRepository(conn)
}

func TestUserRepository_CreateGetCount(t *testing.T) {
	repo := newUserRepoForTest(t)
	ctx := context.Background()

	if n, err := repo.CountAll(ctx); err != nil || n != 0 {
		t.Fatalf("CountAll empty = %d, %v", n, err)
	}

	u := domain.User{ID: "u1", Username: "Alice", PasswordHash: "h", Role: domain.RoleUser}
	if err := repo.Create(ctx, u); err != nil {
		t.Fatalf("Create: %v", err)
	}

	// GetByUsername 大小写不敏感
	got, found, err := repo.GetByUsername(ctx, "alice")
	if err != nil || !found {
		t.Fatalf("GetByUsername found=%v err=%v", found, err)
	}
	if got.ID != "u1" || got.Username != "alice" || got.Role != domain.RoleUser {
		t.Fatalf("unexpected user: %+v", got)
	}
	if got.CreatedAt.IsZero() {
		t.Fatal("created_at not set")
	}

	gotByID, found, err := repo.GetByID(ctx, "u1")
	if err != nil || !found || gotByID.PasswordHash != "h" {
		t.Fatalf("GetByID = %+v found=%v err=%v", gotByID, found, err)
	}

	if n, err := repo.CountAll(ctx); err != nil || n != 1 {
		t.Fatalf("CountAll = %d, %v", n, err)
	}
}

func TestUserRepository_DuplicateUsername(t *testing.T) {
	repo := newUserRepoForTest(t)
	ctx := context.Background()
	_ = repo.Create(ctx, domain.User{ID: "u1", Username: "bob", PasswordHash: "h", Role: domain.RoleUser})
	err := repo.Create(ctx, domain.User{ID: "u2", Username: "BOB", PasswordHash: "h", Role: domain.RoleUser})
	if !errors.Is(err, domain.ErrUsernameTaken) {
		t.Fatalf("expected ErrUsernameTaken, got %v", err)
	}
}

func TestUserRepository_MissingAndUpdatePassword(t *testing.T) {
	repo := newUserRepoForTest(t)
	ctx := context.Background()
	if _, found, err := repo.GetByID(ctx, "nope"); err != nil || found {
		t.Fatalf("expected not found, got found=%v err=%v", found, err)
	}
	_ = repo.Create(ctx, domain.User{ID: "u1", Username: "carol", PasswordHash: "old", Role: domain.RoleUser})
	if err := repo.UpdatePassword(ctx, "u1", "new"); err != nil {
		t.Fatalf("UpdatePassword: %v", err)
	}
	got, _, _ := repo.GetByID(ctx, "u1")
	if got.PasswordHash != "new" {
		t.Fatalf("password not updated: %q", got.PasswordHash)
	}
}
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run TestUserRepository -v`
Expected: FAIL（`NewUserRepository` 未定义）。

- [ ] **Step 3: 写实现**

创建 `backend/internal/infrastructure/repository/user_repo.go`：

```go
package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

type UserRepository struct {
	db *sqlx.DB
}

func NewUserRepository(conn *sqlx.DB) *UserRepository {
	return &UserRepository{db: conn}
}

type userRow struct {
	ID           string `db:"id"`
	Username     string `db:"username"`
	PasswordHash string `db:"password_hash"`
	Role         string `db:"role"`
	CreatedAt    int64  `db:"created_at"`
	UpdatedAt    int64  `db:"updated_at"`
}

func rowToUser(r userRow) domain.User {
	return domain.User{
		ID:           r.ID,
		Username:     r.Username,
		PasswordHash: r.PasswordHash,
		Role:         domain.Role(r.Role).Normalized(),
		CreatedAt:    time.Unix(r.CreatedAt, 0).UTC(),
		UpdatedAt:    time.Unix(r.UpdatedAt, 0).UTC(),
	}
}

// Create 持久化用户；用户名按小写存储。唯一冲突映射为 domain.ErrUsernameTaken。
func (r *UserRepository) Create(ctx context.Context, u domain.User) error {
	now := time.Now().Unix()
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO app_user (id, username, password_hash, role, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		u.ID, domain.NormalizeUsername(u.Username), u.PasswordHash, string(u.Role.Normalized()), now, now)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return domain.ErrUsernameTaken
		}
		return fmt.Errorf("user create: %w", err)
	}
	return nil
}

func (r *UserRepository) GetByID(ctx context.Context, id string) (domain.User, bool, error) {
	var row userRow
	err := r.db.GetContext(ctx, &row,
		`SELECT id, username, password_hash, role, created_at, updated_at FROM app_user WHERE id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.User{}, false, nil
	}
	if err != nil {
		return domain.User{}, false, fmt.Errorf("user get by id: %w", err)
	}
	return rowToUser(row), true, nil
}

func (r *UserRepository) GetByUsername(ctx context.Context, username string) (domain.User, bool, error) {
	var row userRow
	err := r.db.GetContext(ctx, &row,
		`SELECT id, username, password_hash, role, created_at, updated_at FROM app_user WHERE username = ?`,
		domain.NormalizeUsername(username))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.User{}, false, nil
	}
	if err != nil {
		return domain.User{}, false, fmt.Errorf("user get by username: %w", err)
	}
	return rowToUser(row), true, nil
}

func (r *UserRepository) UpdatePassword(ctx context.Context, id, passwordHash string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE app_user SET password_hash = ?, updated_at = ? WHERE id = ?`,
		passwordHash, time.Now().Unix(), id)
	if err != nil {
		return fmt.Errorf("user update password: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrUserNotFound
	}
	return nil
}

func (r *UserRepository) CountAll(ctx context.Context) (int, error) {
	var n int
	if err := r.db.GetContext(ctx, &n, `SELECT COUNT(*) FROM app_user`); err != nil {
		return 0, fmt.Errorf("user count: %w", err)
	}
	return n, nil
}
```

- [ ] **Step 4: 运行测试，确认通过**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run TestUserRepository -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
cd backend && git add internal/infrastructure/repository/user_repo.go internal/infrastructure/repository/user_repo_test.go
git commit -m "feat(repo): user repository with case-insensitive username"
```

---

## Task 4: SessionRepository

**Files:**
- Create: `backend/internal/infrastructure/repository/session_repo.go`
- Test: `backend/internal/infrastructure/repository/session_repo_test.go`

- [ ] **Step 1: 写失败测试**

创建 `backend/internal/infrastructure/repository/session_repo_test.go`：

```go
package repository

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newSessionRepoForTest(t *testing.T) (*SessionRepository, *UserRepository) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewSessionRepository(conn), NewUserRepository(conn)
}

func TestSessionRepository_CreateGetDelete(t *testing.T) {
	sessions, users := newSessionRepoForTest(t)
	ctx := context.Background()
	if err := users.Create(ctx, domain.User{ID: "u1", Username: "alice", PasswordHash: "h", Role: domain.RoleUser}); err != nil {
		t.Fatalf("user create: %v", err)
	}

	now := time.Now()
	s := domain.Session{
		ID: "s1", TokenHash: "hash-1", UserID: "u1",
		CreatedAt: now, ExpiresAt: now.Add(time.Hour), LastSeenAt: now,
	}
	if err := sessions.Create(ctx, s); err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, found, err := sessions.GetByTokenHash(ctx, "hash-1")
	if err != nil || !found {
		t.Fatalf("GetByTokenHash found=%v err=%v", found, err)
	}
	if got.UserID != "u1" || got.ID != "s1" {
		t.Fatalf("unexpected session: %+v", got)
	}

	if err := sessions.Delete(ctx, "hash-1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, found, _ := sessions.GetByTokenHash(ctx, "hash-1"); found {
		t.Fatal("expected session gone after delete")
	}
}

func TestSessionRepository_TouchAndDeleteExpired(t *testing.T) {
	sessions, users := newSessionRepoForTest(t)
	ctx := context.Background()
	_ = users.Create(ctx, domain.User{ID: "u1", Username: "alice", PasswordHash: "h", Role: domain.RoleUser})

	past := time.Now().Add(-2 * time.Hour)
	_ = sessions.Create(ctx, domain.Session{ID: "expired", TokenHash: "old", UserID: "u1", CreatedAt: past, ExpiresAt: past.Add(time.Hour), LastSeenAt: past})
	future := time.Now().Add(time.Hour)
	_ = sessions.Create(ctx, domain.Session{ID: "live", TokenHash: "fresh", UserID: "u1", CreatedAt: time.Now(), ExpiresAt: future, LastSeenAt: time.Now()})

	// Touch 把 expires/last_seen 往后推
	newExpiry := time.Now().Add(48 * time.Hour)
	if err := sessions.Touch(ctx, "live", time.Now(), newExpiry); err != nil {
		t.Fatalf("Touch: %v", err)
	}
	got, _, _ := sessions.GetByTokenHash(ctx, "fresh")
	if got.ExpiresAt.Unix() != newExpiry.Unix() {
		t.Fatalf("Touch did not update expiry: %v", got.ExpiresAt)
	}

	n, err := sessions.DeleteExpired(ctx, time.Now())
	if err != nil {
		t.Fatalf("DeleteExpired: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 expired deleted, got %d", n)
	}
	if _, found, _ := sessions.GetByTokenHash(ctx, "old"); found {
		t.Fatal("expired session should be gone")
	}
}
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run TestSessionRepository -v`
Expected: FAIL（未定义）。

- [ ] **Step 3: 写实现**

创建 `backend/internal/infrastructure/repository/session_repo.go`：

```go
package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

type SessionRepository struct {
	db *sqlx.DB
}

func NewSessionRepository(conn *sqlx.DB) *SessionRepository {
	return &SessionRepository{db: conn}
}

type sessionRow struct {
	ID         string `db:"id"`
	TokenHash  string `db:"token_hash"`
	UserID     string `db:"user_id"`
	CreatedAt  int64  `db:"created_at"`
	ExpiresAt  int64  `db:"expires_at"`
	LastSeenAt int64  `db:"last_seen_at"`
}

func (r *SessionRepository) Create(ctx context.Context, s domain.Session) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO session (id, token_hash, user_id, created_at, expires_at, last_seen_at) VALUES (?, ?, ?, ?, ?, ?)`,
		s.ID, s.TokenHash, s.UserID, s.CreatedAt.Unix(), s.ExpiresAt.Unix(), s.LastSeenAt.Unix())
	if err != nil {
		return fmt.Errorf("session create: %w", err)
	}
	return nil
}

func (r *SessionRepository) GetByTokenHash(ctx context.Context, tokenHash string) (domain.Session, bool, error) {
	var row sessionRow
	err := r.db.GetContext(ctx, &row,
		`SELECT id, token_hash, user_id, created_at, expires_at, last_seen_at FROM session WHERE token_hash = ?`, tokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Session{}, false, nil
	}
	if err != nil {
		return domain.Session{}, false, fmt.Errorf("session get: %w", err)
	}
	return domain.Session{
		ID:         row.ID,
		TokenHash:  row.TokenHash,
		UserID:     row.UserID,
		CreatedAt:  time.Unix(row.CreatedAt, 0).UTC(),
		ExpiresAt:  time.Unix(row.ExpiresAt, 0).UTC(),
		LastSeenAt: time.Unix(row.LastSeenAt, 0).UTC(),
	}, true, nil
}

func (r *SessionRepository) Touch(ctx context.Context, id string, lastSeen, expiresAt time.Time) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE session SET last_seen_at = ?, expires_at = ? WHERE id = ?`,
		lastSeen.Unix(), expiresAt.Unix(), id)
	if err != nil {
		return fmt.Errorf("session touch: %w", err)
	}
	return nil
}

func (r *SessionRepository) Delete(ctx context.Context, tokenHash string) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM session WHERE token_hash = ?`, tokenHash); err != nil {
		return fmt.Errorf("session delete: %w", err)
	}
	return nil
}

func (r *SessionRepository) DeleteExpired(ctx context.Context, now time.Time) (int64, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM session WHERE expires_at < ?`, now.Unix())
	if err != nil {
		return 0, fmt.Errorf("session delete expired: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}
```

- [ ] **Step 4: 运行测试，确认通过**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run TestSessionRepository -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
cd backend && git add internal/infrastructure/repository/session_repo.go internal/infrastructure/repository/session_repo_test.go
git commit -m "feat(repo): session repository with touch + expiry cleanup"
```

---

## Task 5: AuthService（注册/登录/认证/登出/改密）

**Files:**
- Create: `backend/internal/application/auth_service.go`
- Test: `backend/internal/application/auth_service_test.go`

- [ ] **Step 1: 写失败测试（含内存版 store 假实现）**

创建 `backend/internal/application/auth_service_test.go`：

```go
package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
)

// --- 内存假 store ---

type fakeUserStore struct {
	byID       map[string]domain.User
	byUsername map[string]domain.User
}

func newFakeUserStore() *fakeUserStore {
	return &fakeUserStore{byID: map[string]domain.User{}, byUsername: map[string]domain.User{}}
}

func (f *fakeUserStore) Create(_ context.Context, u domain.User) error {
	key := domain.NormalizeUsername(u.Username)
	if _, ok := f.byUsername[key]; ok {
		return domain.ErrUsernameTaken
	}
	u.Username = key
	u.CreatedAt = time.Now()
	u.UpdatedAt = u.CreatedAt
	f.byID[u.ID] = u
	f.byUsername[key] = u
	return nil
}
func (f *fakeUserStore) GetByID(_ context.Context, id string) (domain.User, bool, error) {
	u, ok := f.byID[id]
	return u, ok, nil
}
func (f *fakeUserStore) GetByUsername(_ context.Context, username string) (domain.User, bool, error) {
	u, ok := f.byUsername[domain.NormalizeUsername(username)]
	return u, ok, nil
}
func (f *fakeUserStore) UpdatePassword(_ context.Context, id, hash string) error {
	u, ok := f.byID[id]
	if !ok {
		return domain.ErrUserNotFound
	}
	u.PasswordHash = hash
	f.byID[id] = u
	f.byUsername[u.Username] = u
	return nil
}
func (f *fakeUserStore) CountAll(_ context.Context) (int, error) { return len(f.byID), nil }

type fakeSessionStore struct {
	byHash map[string]domain.Session
	byID   map[string]domain.Session
}

func newFakeSessionStore() *fakeSessionStore {
	return &fakeSessionStore{byHash: map[string]domain.Session{}, byID: map[string]domain.Session{}}
}
func (f *fakeSessionStore) Create(_ context.Context, s domain.Session) error {
	f.byHash[s.TokenHash] = s
	f.byID[s.ID] = s
	return nil
}
func (f *fakeSessionStore) GetByTokenHash(_ context.Context, h string) (domain.Session, bool, error) {
	s, ok := f.byHash[h]
	return s, ok, nil
}
func (f *fakeSessionStore) Touch(_ context.Context, id string, lastSeen, expiresAt time.Time) error {
	s := f.byID[id]
	s.LastSeenAt = lastSeen
	s.ExpiresAt = expiresAt
	f.byID[id] = s
	f.byHash[s.TokenHash] = s
	return nil
}
func (f *fakeSessionStore) Delete(_ context.Context, h string) error {
	s, ok := f.byHash[h]
	if ok {
		delete(f.byHash, h)
		delete(f.byID, s.ID)
	}
	return nil
}

func newAuthServiceForTest() (*AuthService, *fakeUserStore, *fakeSessionStore) {
	us := newFakeUserStore()
	ss := newFakeSessionStore()
	return NewAuthService(AuthServiceArgs{Users: us, Sessions: ss}), us, ss
}

// --- 测试 ---

func TestAuthService_RegisterThenLogin(t *testing.T) {
	svc, _, _ := newAuthServiceForTest()
	ctx := context.Background()

	user, token, err := svc.Register(ctx, "Alice", "password123")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if user.Username != "alice" || user.Role != domain.RoleUser {
		t.Fatalf("unexpected user: %+v", user)
	}
	if token == "" {
		t.Fatal("expected non-empty token")
	}
	if user.PasswordHash == "password123" || user.PasswordHash == "" {
		t.Fatalf("password should be hashed, got %q", user.PasswordHash)
	}

	authed, err := svc.Authenticate(ctx, token)
	if err != nil {
		t.Fatalf("Authenticate after register: %v", err)
	}
	if authed.ID != user.ID {
		t.Fatalf("authenticate mismatch: %+v", authed)
	}

	_, token2, err := svc.Login(ctx, "alice", "password123")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if token2 == "" || token2 == token {
		t.Fatalf("expected a fresh token on login")
	}
}

func TestAuthService_RegisterValidation(t *testing.T) {
	svc, _, _ := newAuthServiceForTest()
	ctx := context.Background()
	if _, _, err := svc.Register(ctx, "ab", "password123"); !errors.Is(err, domain.ErrInvalidUsername) {
		t.Fatalf("expected ErrInvalidUsername, got %v", err)
	}
	if _, _, err := svc.Register(ctx, "alice", "short"); !errors.Is(err, domain.ErrInvalidPassword) {
		t.Fatalf("expected ErrInvalidPassword, got %v", err)
	}
	_, _, _ = svc.Register(ctx, "alice", "password123")
	if _, _, err := svc.Register(ctx, "ALICE", "password123"); !errors.Is(err, domain.ErrUsernameTaken) {
		t.Fatalf("expected ErrUsernameTaken, got %v", err)
	}
}

func TestAuthService_LoginWrongPassword(t *testing.T) {
	svc, _, _ := newAuthServiceForTest()
	ctx := context.Background()
	_, _, _ = svc.Register(ctx, "alice", "password123")
	if _, _, err := svc.Login(ctx, "alice", "wrongpass"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials for bad password, got %v", err)
	}
	if _, _, err := svc.Login(ctx, "ghost", "password123"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials for unknown user, got %v", err)
	}
}

func TestAuthService_AuthenticateExpired(t *testing.T) {
	svc, us, ss := newAuthServiceForTest()
	ctx := context.Background()
	_ = us.Create(ctx, domain.User{ID: "u1", Username: "alice", PasswordHash: "h", Role: domain.RoleUser})
	// 直接塞一个过期会话；token 原文是 "rawtoken"
	raw := "rawtoken"
	_ = ss.Create(ctx, domain.Session{
		ID: "s1", TokenHash: HashToken(raw), UserID: "u1",
		CreatedAt: time.Now().Add(-48 * time.Hour),
		ExpiresAt: time.Now().Add(-time.Hour),
		LastSeenAt: time.Now().Add(-48 * time.Hour),
	})
	if _, err := svc.Authenticate(ctx, raw); !errors.Is(err, domain.ErrSessionExpired) {
		t.Fatalf("expected ErrSessionExpired, got %v", err)
	}
}

func TestAuthService_LogoutAndChangePassword(t *testing.T) {
	svc, _, _ := newAuthServiceForTest()
	ctx := context.Background()
	user, token, _ := svc.Register(ctx, "alice", "password123")

	if err := svc.Logout(ctx, token); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := svc.Authenticate(ctx, token); !errors.Is(err, domain.ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound after logout, got %v", err)
	}

	if err := svc.ChangePassword(ctx, user.ID, "password123", "newpassword1"); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if _, _, err := svc.Login(ctx, "alice", "newpassword1"); err != nil {
		t.Fatalf("login with new password: %v", err)
	}
	if err := svc.ChangePassword(ctx, user.ID, "wrongold", "anotherone1"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials for wrong old password, got %v", err)
	}
}
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `cd backend && go test ./internal/application/ -run TestAuthService -v`
Expected: FAIL（`NewAuthService` / `HashToken` 未定义）。

- [ ] **Step 3: 写实现**

创建 `backend/internal/application/auth_service.go`：

```go
package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"market-backend/internal/domain"
)

const (
	// BootstrapAdminID 是预置管理员的固定 ID，便于幂等初始化与回填。
	BootstrapAdminID = "00000000-0000-0000-0000-000000000001"

	sessionTTL           = 30 * 24 * time.Hour
	sessionTouchInterval = time.Hour
)

type UserStore interface {
	Create(ctx context.Context, u domain.User) error
	GetByID(ctx context.Context, id string) (domain.User, bool, error)
	GetByUsername(ctx context.Context, username string) (domain.User, bool, error)
	UpdatePassword(ctx context.Context, id, passwordHash string) error
	CountAll(ctx context.Context) (int, error)
}

type SessionStore interface {
	Create(ctx context.Context, s domain.Session) error
	GetByTokenHash(ctx context.Context, tokenHash string) (domain.Session, bool, error)
	Touch(ctx context.Context, id string, lastSeen, expiresAt time.Time) error
	Delete(ctx context.Context, tokenHash string) error
}

type AuthService struct {
	users    UserStore
	sessions SessionStore
}

type AuthServiceArgs struct {
	Users    UserStore
	Sessions SessionStore
}

func NewAuthService(args AuthServiceArgs) *AuthService {
	return &AuthService{users: args.Users, sessions: args.Sessions}
}

// HashToken 返回会话 token 原文的 sha-256 十六进制串（库里只存这个）。
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("auth: token rand: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (s *AuthService) issueSession(ctx context.Context, userID string) (string, error) {
	raw, err := newToken()
	if err != nil {
		return "", err
	}
	now := time.Now()
	sess := domain.Session{
		ID:         uuid.NewString(),
		TokenHash:  HashToken(raw),
		UserID:     userID,
		CreatedAt:  now,
		ExpiresAt:  now.Add(sessionTTL),
		LastSeenAt: now,
	}
	if err := s.sessions.Create(ctx, sess); err != nil {
		return "", err
	}
	return raw, nil
}

// Register 创建普通用户并自动登录，返回用户与会话 token 原文。
func (s *AuthService) Register(ctx context.Context, username, password string) (domain.User, string, error) {
	if err := domain.ValidateUsername(username); err != nil {
		return domain.User{}, "", err
	}
	if err := domain.ValidatePassword(password); err != nil {
		return domain.User{}, "", err
	}
	if _, found, err := s.users.GetByUsername(ctx, username); err != nil {
		return domain.User{}, "", err
	} else if found {
		return domain.User{}, "", domain.ErrUsernameTaken
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return domain.User{}, "", fmt.Errorf("auth: hash password: %w", err)
	}
	user := domain.User{
		ID:           uuid.NewString(),
		Username:     domain.NormalizeUsername(username),
		PasswordHash: string(hash),
		Role:         domain.RoleUser,
	}
	if err := s.users.Create(ctx, user); err != nil {
		return domain.User{}, "", err
	}
	token, err := s.issueSession(ctx, user.ID)
	if err != nil {
		return domain.User{}, "", err
	}
	user.PasswordHash = "" // 不向上层泄漏哈希
	return user, token, nil
}

// Login 校验凭据并签发新会话。
func (s *AuthService) Login(ctx context.Context, username, password string) (domain.User, string, error) {
	user, found, err := s.users.GetByUsername(ctx, username)
	if err != nil {
		return domain.User{}, "", err
	}
	if !found {
		return domain.User{}, "", domain.ErrInvalidCredentials
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return domain.User{}, "", domain.ErrInvalidCredentials
	}
	token, err := s.issueSession(ctx, user.ID)
	if err != nil {
		return domain.User{}, "", err
	}
	user.PasswordHash = ""
	return user, token, nil
}

// Authenticate 用 token 原文换取用户；过期返回 ErrSessionExpired，未知返回 ErrSessionNotFound。
func (s *AuthService) Authenticate(ctx context.Context, rawToken string) (domain.User, error) {
	if rawToken == "" {
		return domain.User{}, domain.ErrSessionNotFound
	}
	hash := HashToken(rawToken)
	sess, found, err := s.sessions.GetByTokenHash(ctx, hash)
	if err != nil {
		return domain.User{}, err
	}
	if !found {
		return domain.User{}, domain.ErrSessionNotFound
	}
	now := time.Now()
	if now.After(sess.ExpiresAt) {
		_ = s.sessions.Delete(ctx, hash)
		return domain.User{}, domain.ErrSessionExpired
	}
	// 写入节流：超过间隔才滑动续期
	if now.Sub(sess.LastSeenAt) > sessionTouchInterval {
		_ = s.sessions.Touch(ctx, sess.ID, now, now.Add(sessionTTL))
	}
	user, found, err := s.users.GetByID(ctx, sess.UserID)
	if err != nil {
		return domain.User{}, err
	}
	if !found {
		return domain.User{}, domain.ErrSessionNotFound
	}
	user.PasswordHash = ""
	return user, nil
}

func (s *AuthService) Logout(ctx context.Context, rawToken string) error {
	return s.sessions.Delete(ctx, HashToken(rawToken))
}

func (s *AuthService) ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	user, found, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if !found {
		return domain.ErrUserNotFound
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(oldPassword)) != nil {
		return domain.ErrInvalidCredentials
	}
	if err := domain.ValidatePassword(newPassword); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("auth: hash password: %w", err)
	}
	return s.users.UpdatePassword(ctx, userID, string(hash))
}
```

- [ ] **Step 4: 运行测试，确认通过**

Run: `cd backend && go test ./internal/application/ -run TestAuthService -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
cd backend && git add internal/application/auth_service.go internal/application/auth_service_test.go
git commit -m "feat(application): auth service — register/login/authenticate/logout/change-password"
```

---

## Task 6: 管理员初始化 + 历史数据回填

**Files:**
- Modify: `backend/internal/application/auth_service.go`（追加 `EnsureAdmin`）
- Create: `backend/internal/infrastructure/repository/ownership_backfill.go`
- Test: `backend/internal/application/auth_bootstrap_test.go`
- Test: `backend/internal/infrastructure/repository/ownership_backfill_test.go`

- [ ] **Step 1: 写失败测试（EnsureAdmin）**

创建 `backend/internal/application/auth_bootstrap_test.go`：

```go
package application

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

func TestEnsureAdmin_CreatesOnceIdempotently(t *testing.T) {
	svc, us, _ := newAuthServiceForTest()
	ctx := context.Background()

	id, err := svc.EnsureAdmin(ctx, AdminBootstrap{Username: "admin", Password: "adminpass1"})
	if err != nil {
		t.Fatalf("EnsureAdmin: %v", err)
	}
	if id != BootstrapAdminID {
		t.Fatalf("expected fixed admin id, got %q", id)
	}
	admin, found, _ := us.GetByID(ctx, BootstrapAdminID)
	if !found || admin.Role != domain.RoleAdmin || admin.Username != "admin" {
		t.Fatalf("admin not created correctly: %+v found=%v", admin, found)
	}

	// 再次调用应是空操作（仍只有 1 个用户）
	if _, err := svc.EnsureAdmin(ctx, AdminBootstrap{Username: "admin", Password: "adminpass1"}); err != nil {
		t.Fatalf("EnsureAdmin second call: %v", err)
	}
	if n, _ := us.CountAll(ctx); n != 1 {
		t.Fatalf("expected 1 user after idempotent ensure, got %d", n)
	}
}

func TestEnsureAdmin_GeneratesPasswordWhenEmpty(t *testing.T) {
	svc, _, _ := newAuthServiceForTest()
	ctx := context.Background()
	id, err := svc.EnsureAdmin(ctx, AdminBootstrap{Username: "admin", Password: ""})
	if err != nil {
		t.Fatalf("EnsureAdmin: %v", err)
	}
	if id != BootstrapAdminID {
		t.Fatalf("unexpected admin id %q", id)
	}
	// 空密码时随机生成，应能登录失败于错误密码、且账号存在
	if _, _, err := svc.Login(ctx, "admin", "definitely-wrong"); err != domain.ErrInvalidCredentials {
		t.Fatalf("expected admin to exist with a real password, got %v", err)
	}
}
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `cd backend && go test ./internal/application/ -run TestEnsureAdmin -v`
Expected: FAIL（`EnsureAdmin` / `AdminBootstrap` 未定义）。

- [ ] **Step 3: 实现 EnsureAdmin**

在 `backend/internal/application/auth_service.go` 文件末尾追加：

```go
// AdminBootstrap 配置预置管理员的初始凭据。
type AdminBootstrap struct {
	Username string
	Password string
}

// EnsureAdmin 幂等地保证固定 ID 的管理员存在，返回其 ID。
// Password 为空时随机生成（调用方负责打印/提示）。返回 generatedPassword 供日志使用。
func (s *AuthService) EnsureAdmin(ctx context.Context, cfg AdminBootstrap) (string, error) {
	if _, found, err := s.users.GetByID(ctx, BootstrapAdminID); err != nil {
		return "", err
	} else if found {
		return BootstrapAdminID, nil
	}

	username := domain.NormalizeUsername(cfg.Username)
	if username == "" {
		username = "admin"
	}
	password := cfg.Password
	if password == "" {
		raw, err := newToken()
		if err != nil {
			return "", err
		}
		password = raw[:16]
		// 调用方（main）会在日志中提示该随机密码；这里用 stdlib log 直接打印。
		bootstrapLog("generated admin password: %s (set ADMIN_PASSWORD to override; please change after first login)", password)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("auth: hash admin password: %w", err)
	}
	admin := domain.User{
		ID:           BootstrapAdminID,
		Username:     username,
		PasswordHash: string(hash),
		Role:         domain.RoleAdmin,
	}
	if err := s.users.Create(ctx, admin); err != nil {
		return "", err
	}
	return BootstrapAdminID, nil
}
```

并在 `auth_service.go` 的 import 区加入 `"log"`，在文件中加一个小助手（放在 `newToken` 之后）：

```go
func bootstrapLog(format string, args ...any) {
	log.Printf("[bootstrap] "+format, args...)
}
```

- [ ] **Step 4: 运行测试，确认通过**

Run: `cd backend && go test ./internal/application/ -run TestEnsureAdmin -v`
Expected: PASS。

- [ ] **Step 5: 写失败测试（回填）**

创建 `backend/internal/infrastructure/repository/ownership_backfill_test.go`：

```go
package repository

import (
	"context"
	"testing"

	"market-backend/internal/infrastructure/db"
)

func TestBackfillOwnership(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	ctx := context.Background()
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	// 预置无主数据
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO portfolio (id, name, description, cash_amount, risk_profile, created_at, updated_at) VALUES ('p1','n','',0,'balanced',1,1)`); err != nil {
		t.Fatalf("seed portfolio: %v", err)
	}
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO app_setting (user_id, key, value_json, updated_at) VALUES ('', 'ai_config', '{}', 1), ('', 'source_config', '{}', 1)`); err != nil {
		t.Fatalf("seed settings: %v", err)
	}

	if err := BackfillOwnership(ctx, conn, "admin-id"); err != nil {
		t.Fatalf("BackfillOwnership: %v", err)
	}

	var pOwner string
	_ = conn.GetContext(ctx, &pOwner, `SELECT user_id FROM portfolio WHERE id='p1'`)
	if pOwner != "admin-id" {
		t.Fatalf("portfolio owner = %q, want admin-id", pOwner)
	}

	var aiScope, srcScope string
	_ = conn.GetContext(ctx, &aiScope, `SELECT user_id FROM app_setting WHERE key='ai_config'`)
	_ = conn.GetContext(ctx, &srcScope, `SELECT user_id FROM app_setting WHERE key='source_config'`)
	if aiScope != "__global__" {
		t.Fatalf("ai_config scope = %q, want __global__", aiScope)
	}
	if srcScope != "admin-id" {
		t.Fatalf("source_config scope = %q, want admin-id", srcScope)
	}

	// 幂等：再次运行不应改变已归属数据
	if err := BackfillOwnership(ctx, conn, "other-id"); err != nil {
		t.Fatalf("BackfillOwnership second: %v", err)
	}
	_ = conn.GetContext(ctx, &pOwner, `SELECT user_id FROM portfolio WHERE id='p1'`)
	if pOwner != "admin-id" {
		t.Fatalf("second run changed owner to %q", pOwner)
	}
}
```

- [ ] **Step 6: 运行测试，确认失败**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run TestBackfillOwnership -v`
Expected: FAIL（`BackfillOwnership` 未定义）。

- [ ] **Step 7: 实现回填**

创建 `backend/internal/infrastructure/repository/ownership_backfill.go`：

```go
package repository

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"
)

// globalSettingScope 是全局（管理员）设置的保留 user_id。
const globalSettingScope = "__global__"

// ownedTables 是需要按用户归属的顶层业务表。
var ownedTables = []string{
	"portfolio",
	"watchlist",
	"analysis_run",
	"scheduled_job",
	"alert_rule",
	"alert_event",
	"notification",
	"report_template",
	"recommendation_run",
}

// globalSettingKeys 是迁移后应归到 __global__ 的基础设施密钥设置。
var globalSettingKeys = []string{"ai_config", "smtp_config", "ocr_config"}

// BackfillOwnership 把所有"无主"（user_id='')业务行指派给 adminID，并把全局密钥
// 设置移到 __global__、把 source_config 移到 adminID。仅影响 user_id='' 的行，故幂等。
func BackfillOwnership(ctx context.Context, db *sqlx.DB, adminID string) error {
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("backfill: begin: %w", err)
	}
	defer tx.Rollback()

	for _, tbl := range ownedTables {
		// 表名来自固定常量，非用户输入，拼接安全。
		if _, err := tx.ExecContext(ctx,
			fmt.Sprintf("UPDATE %s SET user_id = ? WHERE user_id = ''", tbl), adminID); err != nil {
			return fmt.Errorf("backfill %s: %w", tbl, err)
		}
	}

	for _, key := range globalSettingKeys {
		if _, err := tx.ExecContext(ctx,
			`UPDATE app_setting SET user_id = ? WHERE key = ? AND user_id = ''`, globalSettingScope, key); err != nil {
			return fmt.Errorf("backfill setting %s: %w", key, err)
		}
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE app_setting SET user_id = ? WHERE key = 'source_config' AND user_id = ''`, adminID); err != nil {
		return fmt.Errorf("backfill source_config: %w", err)
	}

	return tx.Commit()
}
```

- [ ] **Step 8: 运行测试，确认通过**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run TestBackfillOwnership -v`
Expected: PASS。

- [ ] **Step 9: 提交**

```bash
cd backend && git add internal/application/auth_service.go internal/application/auth_bootstrap_test.go internal/infrastructure/repository/ownership_backfill.go internal/infrastructure/repository/ownership_backfill_test.go
git commit -m "feat(auth): admin bootstrap + ownership backfill"
```

---

## Task 7: HTTP 鉴权中间件 + 认证接口

**Files:**
- Create: `backend/internal/interfaces/http/middleware_auth.go`
- Create: `backend/internal/interfaces/http/handlers_auth.go`
- Test: `backend/internal/interfaces/http/handlers_auth_test.go`

- [ ] **Step 1: 写失败测试**

创建 `backend/internal/interfaces/http/handlers_auth_test.go`：

```go
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/domain"
)

// 内存假 AuthUseCase
type fakeAuth struct {
	registered map[string]string // username -> token
	tokens     map[string]domain.User
}

func newFakeAuth() *fakeAuth {
	return &fakeAuth{registered: map[string]string{}, tokens: map[string]domain.User{}}
}
func (f *fakeAuth) Register(_ context.Context, username, password string) (domain.User, string, error) {
	if err := domain.ValidateUsername(username); err != nil {
		return domain.User{}, "", err
	}
	if err := domain.ValidatePassword(password); err != nil {
		return domain.User{}, "", err
	}
	if _, ok := f.registered[username]; ok {
		return domain.User{}, "", domain.ErrUsernameTaken
	}
	u := domain.User{ID: "id-" + username, Username: username, Role: domain.RoleUser}
	token := "tok-" + username
	f.registered[username] = token
	f.tokens[token] = u
	return u, token, nil
}
func (f *fakeAuth) Login(_ context.Context, username, password string) (domain.User, string, error) {
	tok, ok := f.registered[username]
	if !ok {
		return domain.User{}, "", domain.ErrInvalidCredentials
	}
	return f.tokens[tok], tok, nil
}
func (f *fakeAuth) Authenticate(_ context.Context, token string) (domain.User, error) {
	u, ok := f.tokens[token]
	if !ok {
		return domain.User{}, domain.ErrSessionNotFound
	}
	return u, nil
}
func (f *fakeAuth) Logout(_ context.Context, token string) error {
	delete(f.tokens, token)
	return nil
}
func (f *fakeAuth) ChangePassword(_ context.Context, _ , _, _ string) error { return nil }

func newRouterWithAuth(t *testing.T, auth AuthUseCase) http.Handler {
	t.Helper()
	return NewRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		Auth:             auth,
		AuthHandler:      NewAuthHandler(auth),
		AllowedOrigins:   []string{"*"},
	})
}

func postJSON(t *testing.T, r http.Handler, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestAuthRegisterAndLogin(t *testing.T) {
	r := newRouterWithAuth(t, newFakeAuth())

	rec := postJSON(t, r, "/api/auth/register", "", map[string]string{"username": "alice", "password": "password123"})
	if rec.Code != http.StatusOK {
		t.Fatalf("register status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Token string `json:"token"`
		User  struct {
			Username string `json:"username"`
			Role     string `json:"role"`
		} `json:"user"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Token == "" || resp.User.Username != "alice" || resp.User.Role != "user" {
		t.Fatalf("unexpected register response: %s", rec.Body.String())
	}

	rec = postJSON(t, r, "/api/auth/login", "", map[string]string{"username": "alice", "password": "password123"})
	if rec.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAuthRegisterDuplicateReturns409(t *testing.T) {
	r := newRouterWithAuth(t, newFakeAuth())
	_ = postJSON(t, r, "/api/auth/register", "", map[string]string{"username": "alice", "password": "password123"})
	rec := postJSON(t, r, "/api/auth/register", "", map[string]string{"username": "alice", "password": "password123"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate, got %d", rec.Code)
	}
}

func TestAuthLoginBadCredentialsReturns401(t *testing.T) {
	r := newRouterWithAuth(t, newFakeAuth())
	rec := postJSON(t, r, "/api/auth/login", "", map[string]string{"username": "ghost", "password": "password123"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestProtectedRouteRequiresToken(t *testing.T) {
	r := newRouterWithAuth(t, newFakeAuth())

	// 无 token -> 401
	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// 注册拿 token，再访问 /me -> 200
	reg := postJSON(t, r, "/api/auth/register", "", map[string]string{"username": "alice", "password": "password123"})
	var resp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(reg.Body.Bytes(), &resp)

	req = httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+resp.Token)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with token, got %d body=%s", rec.Code, rec.Body.String())
	}
}
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `cd backend && go test ./internal/interfaces/http/ -run 'TestAuth|TestProtectedRoute' -v`
Expected: FAIL（`AuthUseCase` / `NewAuthHandler` / `RouterArgs.Auth` 未定义）。

- [ ] **Step 3: 写中间件**

创建 `backend/internal/interfaces/http/middleware_auth.go`：

```go
package httpapi

import (
	"context"
	"net/http"
	"strings"

	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

// AuthUseCase 是 HTTP 层依赖的认证用例（由 application.AuthService 实现）。
type AuthUseCase interface {
	Register(ctx context.Context, username, password string) (domain.User, string, error)
	Login(ctx context.Context, username, password string) (domain.User, string, error)
	Authenticate(ctx context.Context, token string) (domain.User, error)
	Logout(ctx context.Context, token string) error
	ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error
}

const (
	ctxUserID   = "auth.userID"
	ctxUserRole = "auth.role"
	ctxUsername = "auth.username"
)

// bearerToken 优先从 Authorization 头取 token；为支持 SSE（EventSource 无法设头），
// 退而从 access_token 查询参数取。
func bearerToken(c *gin.Context) string {
	h := c.GetHeader("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	return c.Query("access_token")
}

// RequireAuth 校验会话并把用户身份写入 gin.Context。
func RequireAuth(auth AuthUseCase) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := bearerToken(c)
		if token == "" {
			writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "missing bearer token")
			c.Abort()
			return
		}
		user, err := auth.Authenticate(c.Request.Context(), token)
		if err != nil {
			writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "invalid or expired session")
			c.Abort()
			return
		}
		c.Set(ctxUserID, user.ID)
		c.Set(ctxUserRole, string(user.Role))
		c.Set(ctxUsername, user.Username)
		c.Next()
	}
}

// RequireAdmin 必须在 RequireAuth 之后使用。
func RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetString(ctxUserRole) != string(domain.RoleAdmin) {
			writeError(c, http.StatusForbidden, "FORBIDDEN", "admin role required")
			c.Abort()
			return
		}
		c.Next()
	}
}

func currentUserID(c *gin.Context) string   { return c.GetString(ctxUserID) }
func currentUsername(c *gin.Context) string { return c.GetString(ctxUsername) }
func currentRole(c *gin.Context) string     { return c.GetString(ctxUserRole) }
```

- [ ] **Step 4: 写认证 handler**

创建 `backend/internal/interfaces/http/handlers_auth.go`：

```go
package httpapi

import (
	"errors"
	"net/http"

	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type AuthHandler struct {
	useCase AuthUseCase
}

func NewAuthHandler(useCase AuthUseCase) AuthHandler {
	return AuthHandler{useCase: useCase}
}

type userResponse struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

func toUserResponse(u domain.User) userResponse {
	return userResponse{ID: u.ID, Username: u.Username, Role: string(u.Role.Normalized())}
}

type authResponse struct {
	User  userResponse `json:"user"`
	Token string       `json:"token"`
}

type credentialsRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h AuthHandler) Register(c *gin.Context) {
	var req credentialsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	user, token, err := h.useCase.Register(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		writeAuthError(c, err)
		return
	}
	c.JSON(http.StatusOK, authResponse{User: toUserResponse(user), Token: token})
}

func (h AuthHandler) Login(c *gin.Context) {
	var req credentialsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	user, token, err := h.useCase.Login(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		writeAuthError(c, err)
		return
	}
	c.JSON(http.StatusOK, authResponse{User: toUserResponse(user), Token: token})
}

// Me 直接用中间件写入 context 的身份，避免再查库。
func (h AuthHandler) Me(c *gin.Context) {
	c.JSON(http.StatusOK, userResponse{
		ID:       currentUserID(c),
		Username: currentUsername(c),
		Role:     currentRole(c),
	})
}

func (h AuthHandler) Logout(c *gin.Context) {
	if err := h.useCase.Logout(c.Request.Context(), bearerToken(c)); err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}

type changePasswordRequest struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

func (h AuthHandler) ChangePassword(c *gin.Context) {
	var req changePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := h.useCase.ChangePassword(c.Request.Context(), currentUserID(c), req.OldPassword, req.NewPassword); err != nil {
		writeAuthError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func writeAuthError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidUsername), errors.Is(err, domain.ErrInvalidPassword):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, domain.ErrUsernameTaken):
		writeError(c, http.StatusConflict, "CONFLICT", err.Error())
	case errors.Is(err, domain.ErrInvalidCredentials):
		writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "用户名或密码错误")
	default:
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
	}
}
```

> 注意：`RouterArgs` 增加 `Auth` 与 `AuthHandler` 字段、路由注册放在 Task 8；本步只让包能编译需要的类型存在。Task 8 完成前该测试仍会因 `RouterArgs` 缺字段而编译失败——这是预期的，Task 8 接上即可。

- [ ] **Step 5: 提交（半成品，Task 8 接线后变绿）**

```bash
cd backend && git add internal/interfaces/http/middleware_auth.go internal/interfaces/http/handlers_auth.go internal/interfaces/http/handlers_auth_test.go
git commit -m "feat(http): auth middleware + handlers (wiring in next task)"
```

---

## Task 8: 路由接线 + main.go 装配 + CORS + 依赖整理

**Files:**
- Modify: `backend/internal/interfaces/http/router.go`
- Modify: `backend/main.go`
- Modify: `backend/go.mod` / `backend/go.sum`（`go mod tidy`）

- [ ] **Step 1: 改 router.go —— 加字段、CORS 头、auth 路由**

在 `RouterArgs` 结构体里新增两个字段（放在 `AllowedOrigins` 之前）：

```go
	TaskHandler            TaskHandler
	Auth                   AuthUseCase
	AuthHandler            AuthHandler
	AllowedOrigins         []string
```

在 CORS 配置的 `AllowHeaders` 列表里加入 `"Authorization"`：

```go
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "X-Request-ID", "Authorization"},
```

在 `api := router.Group("/api")` 块内、`api.Use(requestSizeLimit(1 << 20))` 之后、`api.GET("/health", ...)` 之前，加入认证路由：

```go
		// 公开：注册 / 登录
		api.POST("/auth/register", requireJSONContentType(), args.AuthHandler.Register)
		api.POST("/auth/login", requireJSONContentType(), args.AuthHandler.Login)

		// 需登录：me / 登出 / 改密
		authed := api.Group("")
		authed.Use(RequireAuth(args.Auth))
		authed.GET("/auth/me", args.AuthHandler.Me)
		authed.POST("/auth/logout", args.AuthHandler.Logout)
		authed.POST("/auth/change-password", requireJSONContentType(), args.AuthHandler.ChangePassword)
```

> 说明：本计划**暂不**给现有业务路由加 `RequireAuth`（Plan 2 再加，连同 `userID` 贯穿与各 handler 测试一并更新），以保证现有测试不被 401 打断。

- [ ] **Step 2: 运行 http 包测试，确认 Task 7 的测试变绿**

Run: `cd backend && go test ./internal/interfaces/http/ -run 'TestAuth|TestProtectedRoute' -v`
Expected: PASS。

- [ ] **Step 3: 改 main.go —— 装配认证、初始化管理员、回填**

在 `main.go` 中 `settingsRepo := repository.NewSettingsRepository(conn)` 之前（紧接 `db.Migrate` 成功之后）插入：

```go
	authBootstrapCtx := context.Background()
	userRepo := repository.NewUserRepository(conn)
	sessionRepo := repository.NewSessionRepository(conn)
	authService := application.NewAuthService(application.AuthServiceArgs{
		Users:    userRepo,
		Sessions: sessionRepo,
	})
	adminID, err := authService.EnsureAdmin(authBootstrapCtx, application.AdminBootstrap{
		Username: envOrDefault("ADMIN_USERNAME", "admin"),
		Password: os.Getenv("ADMIN_PASSWORD"),
	})
	if err != nil {
		log.Fatalf("ensure admin: %v", err)
	}
	if err := repository.BackfillOwnership(authBootstrapCtx, conn, adminID); err != nil {
		log.Fatalf("ownership backfill: %v", err)
	}
```

在 `httpapi.NewRouter(httpapi.RouterArgs{...})` 的字段里增加（放在 `TaskHandler:` 之后、`AllowedOrigins:` 之前）：

```go
		Auth:                   authService,
		AuthHandler:            httpapi.NewAuthHandler(authService),
```

- [ ] **Step 4: 整理依赖（bcrypt 转为直接依赖）**

Run: `cd backend && go mod tidy`
Expected: 无报错；`go.mod` 的 `require` 块新增 `golang.org/x/crypto`（不再标 `// indirect`）。

- [ ] **Step 5: 编译并跑全量后端测试**

Run: `cd backend && go build ./... && go test ./...`
Expected: 全部 PASS（既有测试未受影响，因为现有业务路由尚未加鉴权）。

- [ ] **Step 6: 手工冒烟（可选但建议）**

```bash
cd backend && ADMIN_PASSWORD=adminpass1 go run . &
sleep 2
curl -s -X POST localhost:8000/api/auth/login -H 'Content-Type: application/json' -d '{"username":"admin","password":"adminpass1"}'
# 期望返回 {"user":{...,"role":"admin"},"token":"..."}
curl -s localhost:8000/api/auth/me -H "Authorization: Bearer <粘贴上面的 token>"
# 期望返回 admin 的 user 对象
kill %1
```

- [ ] **Step 7: 更新文档（env 说明）**

在 `.env.example` 追加：

```
# 首次启动时创建的管理员账号（仅当用户表为空时生效）
ADMIN_USERNAME=admin
ADMIN_PASSWORD=
```

在 `README.md` 的配置/环境变量章节补一句：`ADMIN_USERNAME` / `ADMIN_PASSWORD` 用于首次启动创建管理员；`ADMIN_PASSWORD` 留空则随机生成并在日志打印一次。

- [ ] **Step 8: 提交**

```bash
cd backend && git add main.go internal/interfaces/http/router.go go.mod go.sum
git -C .. add .env.example README.md
git commit -m "feat(auth): wire auth routes, admin bootstrap, ownership backfill into server"
```

---

## 自检（写完计划后对照 spec）

**1. Spec 覆盖**
- §3.1 新表 → Task 1 ✅
- §3.2 归属列 / §3.3 app_setting 拆分 → Task 1 ✅
- §3.4 管理员初始化 + 回填 → Task 6、Task 8 ✅
- §4.1 领域类型 → Task 2 ✅
- §4.2 仓储 → Task 3、Task 4 ✅
- §4.3 应用层 AuthService → Task 5 ✅
- §4.4 HTTP 接口 + 中间件 → Task 7、Task 8 ✅
- §8 配套（CORS Authorization、env、bcrypt 依赖）→ Task 8 ✅
- **本计划范围外（留给 Plan 2/3）**：现有业务路由强制鉴权、`userID` 贯穿 repo/service/handler、后台任务"代表用户"、设置按角色限制、前端。已在标题与各处显式标注。

**2. 占位符扫描**：无 TBD/TODO；每个代码步骤均为完整可编译代码。

**3. 类型一致性**：
- `(value, found, error)` 三返回值在 repo、store 接口、AuthService、fake 实现中一致。
- `BootstrapAdminID` / `globalSettingScope("__global__")` 常量跨 Task 5/6 一致。
- `AuthUseCase` 接口方法签名与 `AuthService` 公开方法、`fakeAuth` 假实现逐一对应。
- `ownedTables` 9 张表与 spec §3.2 + 迁移 009 完全一致。
- `HashToken` 在 Task 5 定义、Task 5 测试中引用，签名一致。

---

## 执行记录与偏差（2026-06-24 实施时记录）

实施中发现的偏差与修正（均不改变 spec 最终态，仅调整 Plan 1/2 的相位边界）：

1. **`app_setting` 复合主键重建推迟到 Plan 2。** 原计划在迁移 009 重建 `app_setting` 为 `(user_id, key)`，但此时 `settings_repo` 仍用 `ON CONFLICT(key)` 且未作用域化，会产生 schema 与仓储不一致的中间态。故迁移 009 仅建 `app_user`/`session` + 9 张表归属列；`app_setting` 重建 + 作用域化 + 设置回填整体移到 Plan 2，与"设置服务作用域化"一并完成。
2. **`BackfillOwnership` 仅回填 9 张业务表**（移除了 `app_setting` 重分类与 `globalSettingScope`/`globalSettingKeys` 常量）。这些常量将在 Plan 2 引入。
3. **`recommendation_repo` 的 `SELECT *` 改为显式列**（新增 `recommendationRunColumns` 常量）。新增的 `user_id` 列会让 sqlx 扫描 `SELECT *` 报"missing destination"；这是为保持既有读取绿色的最小修正，未涉及 `userID` 逻辑。
4. **`auth_service_test` 的注册哈希断言改为校验存储侧**：返回的 `user` 故意清空 `PasswordHash`（不向上层泄漏），因此改为断言 fake store 中存储的哈希非明文非空。
5. **迁移测试**（`migrator_009_test.go`）移除了对 `app_setting.user_id` 列的断言（已推迟）。

全部 8 个任务完成，`go build ./...`、`go vet ./...`、`go test ./...` 全绿；并通过手工冒烟验证 register/login/me(401)/duplicate(409)/bad-login(401)。

## 执行交接

**Plan 1（认证基座）已实现并合入分支 `feat/login-multi-user`。** Plan 2 需在原范围基础上**额外**承接上面偏差 1/2 留下的 `app_setting` 重建 + 作用域化 + 设置回填。Plan 2（后端 `userID` 贯穿 + 现有路由强制鉴权 + 设置拆分）与 Plan 3（前端）将依据 Plan 1 已落地的签名编写。
