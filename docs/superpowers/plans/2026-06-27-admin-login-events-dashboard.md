# 管理员访问记录看板（登录/会话审计）Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 给管理员增加一个仅 admin 可见的「访问记录」看板，记录并展示每个用户的登录成功、登出，以及无法归属账号的登录失败尝试。

**Architecture:** 在 application 层的 `AuthService` 里旁路记录三类登录事件（写入失败不阻断主流程），落库到新表 `login_event`；新增仅 admin 的 `GET /api/login-events` 读取接口（LEFT JOIN `app_user` 带出用户名）；前端新增一张可按用户/仅失败/时间范围筛选的分页明细表，挂在 admin 门控导航下。

**Tech Stack:** Go + gin + sqlx + SQLite（migrations 走 embed.FS 自动发现）；React + TypeScript + react-query + react-router；后端 `testing`，前端 vitest + testing-library。

参考 spec：`docs/superpowers/specs/2026-06-27-admin-login-events-dashboard-design.md`

---

## File Structure

**后端新建：**
- `backend/internal/infrastructure/db/migrations/011_login_events.sql` — 建 `login_event` 表
- `backend/internal/domain/login_event.go` — `LoginEvent` 实体 + `LoginEventType` 常量
- `backend/internal/infrastructure/repository/login_event_repo.go` — `LoginEventRepository`（Append / List）
- `backend/internal/infrastructure/repository/login_event_repo_test.go`
- `backend/internal/interfaces/http/handlers_login_events.go` — `GET /api/login-events` handler
- `backend/internal/interfaces/http/handlers_login_events_test.go`

**后端修改：**
- `backend/internal/application/auth_service.go` — `LoginContext`、`LoginEventSink`、`AuthServiceArgs.Events`、`Login`/`Logout` 签名加 meta 并写事件
- `backend/internal/application/auth_service_test.go` — 适配新签名 + 事件断言
- `backend/internal/interfaces/http/middleware_auth.go` — `AuthUseCase` 接口 `Login`/`Logout` 签名加 `application.LoginContext`
- `backend/internal/interfaces/http/handlers_auth.go` — 提取 IP/UA 传入
- `backend/internal/interfaces/http/handlers_auth_test.go` — 适配
- `backend/internal/interfaces/http/testauth_test.go` — `testAuth` 适配新签名
- `backend/internal/interfaces/http/router.go` — `RouterArgs` 加字段 + 路由
- `backend/main.go` — 接线 `LoginEventRepository` 进 `AuthService` 与新 handler

**前端新建：**
- `frontend/src/lib/login-events-api.ts`
- `frontend/src/pages/LoginEventsPage.tsx`
- `frontend/src/pages/LoginEventsPage.test.tsx`

**前端修改：**
- `frontend/src/router.tsx` — 加 `/login-events` 路由
- `frontend/src/layouts/AppLayout.tsx` — admin 导航加「访问记录」
- `frontend/src/layouts/AppLayout.test.tsx` — 断言可见性

---

## Task 1: 数据库迁移与领域模型

**Files:**
- Create: `backend/internal/infrastructure/db/migrations/011_login_events.sql`
- Create: `backend/internal/domain/login_event.go`
- Test: `backend/internal/domain/login_event_test.go`

- [ ] **Step 1: 写迁移文件**

Create `backend/internal/infrastructure/db/migrations/011_login_events.sql`:

```sql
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
```

- [ ] **Step 2: 写领域模型 + 失败测试**

Create `backend/internal/domain/login_event.go`:

```go
package domain

import "time"

type LoginEventType string

const (
	LoginSuccess LoginEventType = "login_success"
	LoginFailure LoginEventType = "login_failure"
	Logout       LoginEventType = "logout"
)

// LoginEvent 是一次登录/登出/失败尝试的审计记录。
// 登录失败无法归属账号时 UserID 为空字符串。
type LoginEvent struct {
	ID        string
	UserID    string
	EventType LoginEventType
	IP        string
	UserAgent string
	CreatedAt time.Time
}
```

Create `backend/internal/domain/login_event_test.go`:

```go
package domain

import "testing"

func TestLoginEventTypeValues(t *testing.T) {
	cases := map[LoginEventType]string{
		LoginSuccess: "login_success",
		LoginFailure: "login_failure",
		Logout:       "logout",
	}
	for got, want := range cases {
		if string(got) != want {
			t.Fatalf("LoginEventType = %q, want %q", got, want)
		}
	}
}
```

- [ ] **Step 3: 跑测试，确认通过**

Run: `cd backend && go test ./internal/domain/ -run TestLoginEventTypeValues -v`
Expected: PASS

- [ ] **Step 4: 提交**

```bash
cd backend && git add internal/infrastructure/db/migrations/011_login_events.sql internal/domain/login_event.go internal/domain/login_event_test.go
git commit -m "feat(audit): login_event migration and domain model"
```

---

## Task 2: LoginEventRepository

**Files:**
- Create: `backend/internal/infrastructure/repository/login_event_repo.go`
- Test: `backend/internal/infrastructure/repository/login_event_repo_test.go`

参考现有 `session_repo.go`（sqlx、Unix 秒时间戳）。注意 `app_user` 的用户名列名是 `username`。

- [ ] **Step 1: 写失败测试**

先看一个现有 repo 测试如何拿到 `*sqlx.DB`（建表方式）：

Run: `cd backend && sed -n '1,40p' internal/infrastructure/repository/session_repo_test.go`
Expected: 看到测试用 helper（通常 `newTestDB(t)` 之类）打开内存库并跑迁移。

Create `backend/internal/infrastructure/repository/login_event_repo_test.go`（把 `newTestDB` 换成该文件里实际使用的 helper 名）:

```go
package repository

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func seedUser(t *testing.T, repo *LoginEventRepository, id, username string) {
	t.Helper()
	_, err := repo.db.Exec(
		`INSERT INTO app_user (id, username, password_hash, role, created_at, updated_at) VALUES (?, ?, 'x', 'user', 0, 0)`,
		id, username)
	if err != nil {
		t.Fatalf("seed user: %v", err)
	}
}

func TestLoginEventRepository_AppendAndList(t *testing.T) {
	db := newTestDB(t)
	repo := NewLoginEventRepository(db)
	ctx := context.Background()
	seedUser(t, repo, "u-1", "alice")

	base := time.Unix(1_000, 0).UTC()
	events := []domain.LoginEvent{
		{ID: "e1", UserID: "u-1", EventType: domain.LoginSuccess, IP: "1.1.1.1", UserAgent: "ua1", CreatedAt: base},
		{ID: "e2", UserID: "u-1", EventType: domain.Logout, IP: "1.1.1.1", UserAgent: "ua1", CreatedAt: base.Add(time.Minute)},
		{ID: "e3", UserID: "", EventType: domain.LoginFailure, IP: "2.2.2.2", UserAgent: "ua2", CreatedAt: base.Add(2 * time.Minute)},
	}
	for _, e := range events {
		if err := repo.Append(ctx, e); err != nil {
			t.Fatalf("append %s: %v", e.ID, err)
		}
	}

	// 全部，按时间倒序
	rows, total, err := repo.List(ctx, LoginEventFilter{Limit: 10})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if total != 3 {
		t.Fatalf("total = %d, want 3", total)
	}
	if rows[0].Event.ID != "e3" {
		t.Fatalf("first row = %s, want e3 (newest first)", rows[0].Event.ID)
	}
	// 失败事件 user_id 空、用户名 nil
	if rows[0].Event.UserID != "" || rows[0].UserName != nil {
		t.Fatalf("failure row should have empty user, got userID=%q name=%v", rows[0].Event.UserID, rows[0].UserName)
	}
	// 成功事件带出用户名
	var success LoginEventRow
	for _, r := range rows {
		if r.Event.ID == "e1" {
			success = r
		}
	}
	if success.UserName == nil || *success.UserName != "alice" {
		t.Fatalf("success row username = %v, want alice", success.UserName)
	}
}

func TestLoginEventRepository_Filters(t *testing.T) {
	db := newTestDB(t)
	repo := NewLoginEventRepository(db)
	ctx := context.Background()
	seedUser(t, repo, "u-1", "alice")
	seedUser(t, repo, "u-2", "bob")

	base := time.Unix(1_000, 0).UTC()
	_ = repo.Append(ctx, domain.LoginEvent{ID: "a", UserID: "u-1", EventType: domain.LoginSuccess, CreatedAt: base})
	_ = repo.Append(ctx, domain.LoginEvent{ID: "b", UserID: "u-2", EventType: domain.LoginSuccess, CreatedAt: base.Add(time.Minute)})
	_ = repo.Append(ctx, domain.LoginEvent{ID: "c", UserID: "", EventType: domain.LoginFailure, CreatedAt: base.Add(2 * time.Minute)})

	// 按用户筛选
	u1 := "u-1"
	rows, total, err := repo.List(ctx, LoginEventFilter{UserID: &u1, Limit: 10})
	if err != nil || total != 1 || len(rows) != 1 || rows[0].Event.ID != "a" {
		t.Fatalf("by user: total=%d rows=%d err=%v", total, len(rows), err)
	}

	// 仅失败
	rows, total, err = repo.List(ctx, LoginEventFilter{OnlyFailures: true, Limit: 10})
	if err != nil || total != 1 || rows[0].Event.ID != "c" {
		t.Fatalf("only failures: total=%d err=%v", total, err)
	}

	// 时间范围（只取最早一分钟内）
	to := base.Add(30 * time.Second)
	rows, total, err = repo.List(ctx, LoginEventFilter{To: &to, Limit: 10})
	if err != nil || total != 1 || rows[0].Event.ID != "a" {
		t.Fatalf("time range: total=%d err=%v", total, err)
	}

	// 分页
	rows, total, err = repo.List(ctx, LoginEventFilter{Limit: 1, Offset: 1})
	if err != nil || total != 3 || len(rows) != 1 || rows[0].Event.ID != "b" {
		t.Fatalf("paging: total=%d rows=%d err=%v", total, len(rows), err)
	}
}
```

- [ ] **Step 2: 跑测试，确认编译失败**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run TestLoginEventRepository -v`
Expected: FAIL（`undefined: NewLoginEventRepository` 等）

- [ ] **Step 3: 写实现**

Create `backend/internal/infrastructure/repository/login_event_repo.go`:

```go
package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

type LoginEventRepository struct {
	db *sqlx.DB
}

func NewLoginEventRepository(conn *sqlx.DB) *LoginEventRepository {
	return &LoginEventRepository{db: conn}
}

// LoginEventFilter 描述列表查询条件，全部为可选（零值表示不过滤）。
type LoginEventFilter struct {
	UserID       *string
	OnlyFailures bool
	From         *time.Time
	To           *time.Time
	Limit        int
	Offset       int
}

// LoginEventRow 是一条带用户名的审计记录；UserName 在失败/账号已删时为 nil。
type LoginEventRow struct {
	Event    domain.LoginEvent
	UserName *string
}

type loginEventRow struct {
	ID        string         `db:"id"`
	UserID    sql.NullString `db:"user_id"`
	EventType string         `db:"event_type"`
	IP        string         `db:"ip"`
	UserAgent string         `db:"user_agent"`
	CreatedAt int64          `db:"created_at"`
	UserName  sql.NullString `db:"user_name"`
}

func (r *LoginEventRepository) Append(ctx context.Context, e domain.LoginEvent) error {
	var userID interface{}
	if e.UserID != "" {
		userID = e.UserID
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO login_event (id, user_id, event_type, ip, user_agent, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		e.ID, userID, string(e.EventType), e.IP, e.UserAgent, e.CreatedAt.Unix())
	if err != nil {
		return fmt.Errorf("login_event append: %w", err)
	}
	return nil
}

func (r *LoginEventRepository) List(ctx context.Context, f LoginEventFilter) ([]LoginEventRow, int, error) {
	var where []string
	var args []interface{}
	if f.UserID != nil {
		where = append(where, "le.user_id = ?")
		args = append(args, *f.UserID)
	}
	if f.OnlyFailures {
		where = append(where, "le.event_type = ?")
		args = append(args, string(domain.LoginFailure))
	}
	if f.From != nil {
		where = append(where, "le.created_at >= ?")
		args = append(args, f.From.Unix())
	}
	if f.To != nil {
		where = append(where, "le.created_at <= ?")
		args = append(args, f.To.Unix())
	}
	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := r.db.GetContext(ctx, &total, `SELECT COUNT(*) FROM login_event le`+clause, args...); err != nil {
		return nil, 0, fmt.Errorf("login_event count: %w", err)
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	pageArgs := append(append([]interface{}{}, args...), limit, f.Offset)
	var rows []loginEventRow
	q := `SELECT le.id, le.user_id, le.event_type, le.ip, le.user_agent, le.created_at, u.username AS user_name
		FROM login_event le
		LEFT JOIN app_user u ON le.user_id = u.id` + clause +
		` ORDER BY le.created_at DESC, le.id DESC LIMIT ? OFFSET ?`
	if err := r.db.SelectContext(ctx, &rows, q, pageArgs...); err != nil {
		return nil, 0, fmt.Errorf("login_event list: %w", err)
	}

	out := make([]LoginEventRow, 0, len(rows))
	for _, row := range rows {
		item := LoginEventRow{
			Event: domain.LoginEvent{
				ID:        row.ID,
				UserID:    row.UserID.String, // NULL -> ""
				EventType: domain.LoginEventType(row.EventType),
				IP:        row.IP,
				UserAgent: row.UserAgent,
				CreatedAt: time.Unix(row.CreatedAt, 0).UTC(),
			},
		}
		if row.UserName.Valid {
			name := row.UserName.String
			item.UserName = &name
		}
		out = append(out, item)
	}
	return out, total, nil
}
```

- [ ] **Step 4: 跑测试，确认通过**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run TestLoginEventRepository -v`
Expected: PASS（两个测试都过）

如果 `newTestDB` 不是实际 helper 名，按 Step 1 看到的真实名替换后重跑。

- [ ] **Step 5: 提交**

```bash
cd backend && git add internal/infrastructure/repository/login_event_repo.go internal/infrastructure/repository/login_event_repo_test.go
git commit -m "feat(audit): LoginEventRepository with filtered listing"
```

---

## Task 3: AuthService 记录登录事件

**Files:**
- Modify: `backend/internal/application/auth_service.go`
- Modify: `backend/internal/application/auth_service_test.go`

`AuthService.Login`/`Logout` 增加 `LoginContext` 参数并旁路写事件。事件写入失败不阻断主流程。`Logout` 需先查 session 拿到 UserID 再删。

- [ ] **Step 1: 改测试 helper 与新增事件断言测试**

先在 `auth_service_test.go` 顶部加一个内存事件 sink 和带 sink 的构造 helper。在 `newAuthServiceForTest` 附近添加：

```go
type fakeEventSink struct {
	events []domain.LoginEvent
	err    error
}

func (f *fakeEventSink) Append(_ context.Context, e domain.LoginEvent) error {
	if f.err != nil {
		return f.err
	}
	f.events = append(f.events, e)
	return nil
}

func newAuthServiceWithSink() (*AuthService, *fakeUserStore, *fakeEventSink) {
	us := newFakeUserStore()
	ss := newFakeSessionStore()
	sink := &fakeEventSink{}
	svc := NewAuthService(AuthServiceArgs{Users: us, Sessions: ss, Events: sink})
	return svc, us, sink
}
```

然后把 `auth_service_test.go` 里所有 `svc.Login(ctx, pass)` 调用改为 `svc.Login(ctx, pass, LoginContext{})`，所有 `svc.Logout(ctx, token)` 改为 `svc.Logout(ctx, token, LoginContext{})`。

新增事件断言测试：

```go
func TestAuthService_RecordsLoginEvents(t *testing.T) {
	svc, us, sink := newAuthServiceWithSink()
	ctx := context.Background()
	seedPassphraseUser(t, us, "u-1", "alice", "correct-horse")

	// 成功
	_, token, err := svc.Login(ctx, "correct-horse", LoginContext{IP: "1.1.1.1", UserAgent: "ua"})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	// 失败
	if _, _, err := svc.Login(ctx, "wrong", LoginContext{IP: "2.2.2.2"}); err == nil {
		t.Fatal("expected login failure")
	}
	// 登出
	if err := svc.Logout(ctx, token, LoginContext{IP: "1.1.1.1"}); err != nil {
		t.Fatalf("logout: %v", err)
	}

	if len(sink.events) != 3 {
		t.Fatalf("got %d events, want 3", len(sink.events))
	}
	if sink.events[0].EventType != domain.LoginSuccess || sink.events[0].UserID != "u-1" || sink.events[0].IP != "1.1.1.1" {
		t.Fatalf("success event wrong: %+v", sink.events[0])
	}
	if sink.events[1].EventType != domain.LoginFailure || sink.events[1].UserID != "" {
		t.Fatalf("failure event wrong: %+v", sink.events[1])
	}
	if sink.events[2].EventType != domain.Logout || sink.events[2].UserID != "u-1" {
		t.Fatalf("logout event wrong: %+v", sink.events[2])
	}
}

func TestAuthService_EventSinkFailureDoesNotBlockLogin(t *testing.T) {
	us := newFakeUserStore()
	ss := newFakeSessionStore()
	sink := &fakeEventSink{err: errSinkBoom}
	svc := NewAuthService(AuthServiceArgs{Users: us, Sessions: ss, Events: sink})
	seedPassphraseUser(t, us, "u-1", "alice", "correct-horse")

	if _, _, err := svc.Login(context.Background(), "correct-horse", LoginContext{}); err != nil {
		t.Fatalf("login must succeed despite sink failure, got %v", err)
	}
}

var errSinkBoom = errors.New("sink boom")
```

注意：
- 顶部 import 需含 `"errors"`（若未引入）。
- `seedPassphraseUser` 用现有测试里创建带 bcrypt 口令用户的方式；若没有这样的 helper，用现有测试中已存在的创建用户写法替换（参考同文件 `TestAuthService_LoginByPassphrase` 如何往 `fakeUserStore` 塞带哈希口令的用户），保持口令为 "correct-horse"。

- [ ] **Step 2: 跑测试，确认编译失败**

Run: `cd backend && go test ./internal/application/ -run TestAuthService -v`
Expected: FAIL（`AuthServiceArgs` 无 `Events` 字段、`Login`/`Logout` 参数数量不符）

- [ ] **Step 3: 改 `auth_service.go`**

在 `auth_service.go` 顶部类型区加：

```go
// LoginContext 携带 HTTP 层提取的请求元数据，供审计记录使用。
type LoginContext struct {
	IP        string
	UserAgent string
}

// LoginEventSink 旁路接收登录审计事件（由 repository.LoginEventRepository 实现）。
type LoginEventSink interface {
	Append(ctx context.Context, e domain.LoginEvent) error
}
```

给 `AuthService` 与 `AuthServiceArgs` 加字段，并在构造里赋值：

```go
type AuthService struct {
	users    UserStore
	sessions SessionStore
	events   LoginEventSink
}

type AuthServiceArgs struct {
	Users    UserStore
	Sessions SessionStore
	Events   LoginEventSink // 可选；nil 表示不记录
}

func NewAuthService(args AuthServiceArgs) *AuthService {
	return &AuthService{users: args.Users, sessions: args.Sessions, events: args.Events}
}
```

加一个旁路写入 helper（写失败只打日志、不阻断）：

```go
func (s *AuthService) recordEvent(ctx context.Context, userID string, t domain.LoginEventType, meta LoginContext) {
	if s.events == nil {
		return
	}
	e := domain.LoginEvent{
		ID:        uuid.NewString(),
		UserID:    userID,
		EventType: t,
		IP:        meta.IP,
		UserAgent: meta.UserAgent,
		CreatedAt: time.Now(),
	}
	if err := s.events.Append(ctx, e); err != nil {
		log.Printf("auth: record login event %s: %v", t, err)
	}
}
```

在文件 import 区加 `"log"`。

改 `Login` 签名与逻辑：

```go
func (s *AuthService) Login(ctx context.Context, passphrase string, meta LoginContext) (domain.User, string, error) {
	accounts, err := s.users.ListAll(ctx)
	if err != nil {
		return domain.User{}, "", err
	}
	for _, a := range accounts {
		if bcrypt.CompareHashAndPassword([]byte(a.PasswordHash), []byte(passphrase)) == nil {
			token, err := s.issueSession(ctx, a.ID)
			if err != nil {
				return domain.User{}, "", err
			}
			s.recordEvent(ctx, a.ID, domain.LoginSuccess, meta)
			a.PasswordHash = ""
			return a, token, nil
		}
	}
	s.recordEvent(ctx, "", domain.LoginFailure, meta)
	return domain.User{}, "", domain.ErrInvalidCredentials
}
```

改 `Logout` 签名与逻辑（先查用户再删）：

```go
func (s *AuthService) Logout(ctx context.Context, rawToken string, meta LoginContext) error {
	hash := HashToken(rawToken)
	if sess, found, err := s.sessions.GetByTokenHash(ctx, hash); err == nil && found {
		s.recordEvent(ctx, sess.UserID, domain.Logout, meta)
	}
	return s.sessions.Delete(ctx, hash)
}
```

- [ ] **Step 4: 跑测试，确认通过**

Run: `cd backend && go test ./internal/application/ -run TestAuthService -v`
Expected: PASS（含新增两个事件测试）

- [ ] **Step 5: 提交**

```bash
cd backend && git add internal/application/auth_service.go internal/application/auth_service_test.go
git commit -m "feat(audit): AuthService records login/logout/failure events"
```

---

## Task 4: HTTP 认证层提取 IP/UA 并适配接口

**Files:**
- Modify: `backend/internal/interfaces/http/middleware_auth.go`
- Modify: `backend/internal/interfaces/http/handlers_auth.go`
- Modify: `backend/internal/interfaces/http/testauth_test.go`
- Modify: `backend/internal/interfaces/http/handlers_auth_test.go`

- [ ] **Step 1: 改 `AuthUseCase` 接口签名**

In `middleware_auth.go`，把接口里 `Login`/`Logout` 改为带 `application.LoginContext`：

```go
type AuthUseCase interface {
	Login(ctx context.Context, passphrase string, meta application.LoginContext) (domain.User, string, error)
	Authenticate(ctx context.Context, token string) (domain.User, error)
	Logout(ctx context.Context, token string, meta application.LoginContext) error
	ChangePassphrase(ctx context.Context, userID, oldPassphrase, newPassphrase string) error
}
```

在该文件 import 区加 `"market-backend/internal/application"`。

- [ ] **Step 2: 改 `handlers_auth.go` 提取 IP/UA**

在文件加一个 helper 并在 `Login`/`Logout` 调用处传入。import 区加 `"strings"` 与 `"market-backend/internal/application"`。

```go
// clientMeta 从请求提取审计元数据：IP 优先取 X-Forwarded-For 首段（部署在 nginx 之后），否则退回 ClientIP。
func clientMeta(c *gin.Context) application.LoginContext {
	ip := ""
	if xff := c.GetHeader("X-Forwarded-For"); xff != "" {
		ip = strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	if ip == "" {
		ip = c.ClientIP()
	}
	return application.LoginContext{IP: ip, UserAgent: c.Request.UserAgent()}
}
```

把 `Login` 里的调用改为：

```go
	user, token, err := h.useCase.Login(c.Request.Context(), req.Passphrase, clientMeta(c))
```

把 `Logout` 里的调用改为：

```go
	if err := h.useCase.Logout(c.Request.Context(), bearerToken(c), clientMeta(c)); err != nil {
```

- [ ] **Step 3: 改 `testauth_test.go` 适配签名**

```go
func (a *testAuth) Login(_ context.Context, _ string, _ application.LoginContext) (domain.User, string, error) {
	return a.user, testToken, nil
}
func (a *testAuth) Logout(_ context.Context, _ string, _ application.LoginContext) error { return nil }
```

import 区加 `"market-backend/internal/application"`。

- [ ] **Step 4: 改 `handlers_auth_test.go` 并加 IP/UA 断言**

把该文件里所有对 mock 的 `Login`/`Logout` 实现与调用适配新签名。若文件里有手写的 fake AuthUseCase，给其 `Login`/`Logout` 加 `application.LoginContext` 参数并记录下来，新增一个断言：发送带 `X-Forwarded-For: 9.9.9.9, 10.0.0.1` 的登录请求后，fake 收到的 `meta.IP == "9.9.9.9"`。示例（按该文件实际 fake 结构调整字段名）：

```go
func TestAuthHandler_Login_CapturesForwardedIP(t *testing.T) {
	fake := &fakeAuthUseCase{user: domain.User{ID: "u-1", Name: "alice", Role: domain.RoleUser}, token: "tok"}
	r := newTestRouter(RouterArgs{Auth: fake, AuthHandler: NewAuthHandler(fake)})

	body := `{"passphrase":"correct-horse"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", "9.9.9.9, 10.0.0.1")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	if fake.lastMeta.IP != "9.9.9.9" {
		t.Fatalf("captured IP = %q, want 9.9.9.9", fake.lastMeta.IP)
	}
}
```

若该文件还没有 `fakeAuthUseCase`，新增一个最小实现（含 `lastMeta application.LoginContext` 字段，在 `Login` 里赋值 `f.lastMeta = meta`）。所需 import：`"net/http"`、`"net/http/httptest"`、`"strings"`、`"market-backend/internal/application"`、`"market-backend/internal/domain"`。

- [ ] **Step 5: 跑测试，确认通过**

Run: `cd backend && go test ./internal/interfaces/http/ -run 'TestAuthHandler|TestAuth' -v`
Expected: PASS

- [ ] **Step 6: 提交**

```bash
cd backend && git add internal/interfaces/http/middleware_auth.go internal/interfaces/http/handlers_auth.go internal/interfaces/http/testauth_test.go internal/interfaces/http/handlers_auth_test.go
git commit -m "feat(audit): capture client IP/UA on login and logout"
```

---

## Task 5: 看板读取接口 GET /api/login-events

**Files:**
- Create: `backend/internal/interfaces/http/handlers_login_events.go`
- Modify: `backend/internal/interfaces/http/router.go`
- Test: `backend/internal/interfaces/http/handlers_login_events_test.go`

- [ ] **Step 1: 写失败测试**

Create `backend/internal/interfaces/http/handlers_login_events_test.go`:

```go
package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeLoginEventReader struct {
	rows       []repository.LoginEventRow
	total      int
	lastFilter repository.LoginEventFilter
}

func (f *fakeLoginEventReader) List(_ context.Context, flt repository.LoginEventFilter) ([]repository.LoginEventRow, int, error) {
	f.lastFilter = flt
	return f.rows, f.total, nil
}

func TestLoginEventsHandler_ListAdminOnly(t *testing.T) {
	name := "alice"
	reader := &fakeLoginEventReader{
		total: 1,
		rows: []repository.LoginEventRow{{
			Event: domain.LoginEvent{
				ID: "e1", UserID: "u-1", EventType: domain.LoginSuccess,
				IP: "1.1.1.1", UserAgent: "ua", CreatedAt: time.Unix(1000, 0).UTC(),
			},
			UserName: &name,
		}},
	}

	// 管理员可访问
	adminAuth := newTestAuth("admin-1", "admin")
	r := newTestRouter(RouterArgs{
		Auth: adminAuth, AuthHandler: NewAuthHandler(adminAuth),
		LoginEventHandler: NewLoginEventHandler(reader),
	})
	req := httptest.NewRequest(http.MethodGet, "/api/login-events?only_failures=true&limit=10", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("admin status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Items []struct {
			ID        string  `json:"id"`
			UserID    *string `json:"userId"`
			UserName  *string `json:"userName"`
			EventType string  `json:"eventType"`
		} `json:"items"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.Total != 1 || len(resp.Items) != 1 || resp.Items[0].EventType != "login_success" {
		t.Fatalf("unexpected resp: %+v", resp)
	}
	if !reader.lastFilter.OnlyFailures {
		t.Fatalf("only_failures not parsed into filter")
	}

	// 普通用户被拒
	userAuth := newTestAuth("u-2", "user")
	r2 := newTestRouter(RouterArgs{
		Auth: userAuth, AuthHandler: NewAuthHandler(userAuth),
		LoginEventHandler: NewLoginEventHandler(reader),
	})
	req2 := httptest.NewRequest(http.MethodGet, "/api/login-events", nil)
	w2 := httptest.NewRecorder()
	r2.ServeHTTP(w2, req2)
	if w2.Code != http.StatusForbidden {
		t.Fatalf("non-admin status = %d, want 403", w2.Code)
	}
}
```

- [ ] **Step 2: 跑测试，确认编译失败**

Run: `cd backend && go test ./internal/interfaces/http/ -run TestLoginEventsHandler -v`
Expected: FAIL（`NewLoginEventHandler`、`RouterArgs.LoginEventHandler` 未定义）

- [ ] **Step 3: 写 handler**

Create `backend/internal/interfaces/http/handlers_login_events.go`:

```go
package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

// LoginEventReader 由 repository.LoginEventRepository 实现。
type LoginEventReader interface {
	List(ctx context.Context, f repository.LoginEventFilter) ([]repository.LoginEventRow, int, error)
}

type LoginEventHandler struct {
	reader LoginEventReader
}

func NewLoginEventHandler(reader LoginEventReader) LoginEventHandler {
	return LoginEventHandler{reader: reader}
}

type loginEventResponse struct {
	ID        string  `json:"id"`
	UserID    *string `json:"userId"`
	UserName  *string `json:"userName"`
	EventType string  `json:"eventType"`
	IP        string  `json:"ip"`
	UserAgent string  `json:"userAgent"`
	CreatedAt string  `json:"createdAt"`
}

func (h LoginEventHandler) List(c *gin.Context) {
	f := repository.LoginEventFilter{
		Limit:  atoiDefault(c.Query("limit"), 50),
		Offset: atoiDefault(c.Query("offset"), 0),
	}
	if v := c.Query("user_id"); v != "" {
		f.UserID = &v
	}
	if c.Query("only_failures") == "true" {
		f.OnlyFailures = true
	}
	if t, ok := parseUnixOrRFC3339(c.Query("from")); ok {
		f.From = &t
	}
	if t, ok := parseUnixOrRFC3339(c.Query("to")); ok {
		f.To = &t
	}

	rows, total, err := h.reader.List(c.Request.Context(), f)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	items := make([]loginEventResponse, 0, len(rows))
	for _, row := range rows {
		resp := loginEventResponse{
			ID:        row.Event.ID,
			UserName:  row.UserName,
			EventType: string(row.Event.EventType),
			IP:        row.Event.IP,
			UserAgent: row.Event.UserAgent,
			CreatedAt: row.Event.CreatedAt.UTC().Format(time.RFC3339),
		}
		if row.Event.UserID != "" {
			uid := row.Event.UserID
			resp.UserID = &uid
		}
		items = append(items, resp)
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

func atoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

// parseUnixOrRFC3339 接受 Unix 秒或 RFC3339 字符串。
func parseUnixOrRFC3339(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return time.Unix(n, 0).UTC(), true
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC(), true
	}
	return time.Time{}, false
}
```

- [ ] **Step 4: 接线路由 `router.go`**

在 `RouterArgs` struct 加字段（放在 `AccountHandler` 附近）：

```go
	LoginEventHandler      LoginEventHandler
```

在 `accounts` 管理员分组之后、`api.POST("/portfolio-imports/screenshot", ...)` 之前，新增同样受 `RequireAdmin()` 保护的路由分组：

```go
		// 访问记录（仅管理员）
		loginEvents := api.Group("/login-events")
		loginEvents.Use(RequireAdmin())
		loginEvents.GET("", args.LoginEventHandler.List)
```

- [ ] **Step 5: 跑测试，确认通过**

Run: `cd backend && go test ./internal/interfaces/http/ -run TestLoginEventsHandler -v`
Expected: PASS

- [ ] **Step 6: 提交**

```bash
cd backend && git add internal/interfaces/http/handlers_login_events.go internal/interfaces/http/handlers_login_events_test.go internal/interfaces/http/router.go
git commit -m "feat(audit): admin-only GET /api/login-events endpoint"
```

---

## Task 6: main.go 接线

**Files:**
- Modify: `backend/main.go`

- [ ] **Step 1: 构造 repo 并注入 AuthService**

把 `sessionRepo := repository.NewSessionRepository(conn)` 之后、`authService := ...` 之前加：

```go
	loginEventRepo := repository.NewLoginEventRepository(conn)
```

把 `AuthServiceArgs` 加上 `Events`：

```go
	authService := application.NewAuthService(application.AuthServiceArgs{
		Users:    userRepo,
		Sessions: sessionRepo,
		Events:   loginEventRepo,
	})
```

- [ ] **Step 2: 注入 handler 到 router**

在 `httpapi.NewRouter(httpapi.RouterArgs{...})` 里 `AccountHandler:` 那行下方加：

```go
		LoginEventHandler:      httpapi.NewLoginEventHandler(loginEventRepo),
```

- [ ] **Step 3: 编译并跑全量后端测试**

Run: `cd backend && go build ./... && go test ./...`
Expected: 全部 PASS

- [ ] **Step 4: 提交**

```bash
cd backend && git add main.go
git commit -m "feat(audit): wire login event repo and handler into app"
```

---

## Task 7: 前端 API 客户端

**Files:**
- Create: `frontend/src/lib/login-events-api.ts`

参考 `frontend/src/lib/accounts-api.ts`（`createClient`、`/api` 前缀已在 client 内）。

- [ ] **Step 1: 写客户端**

Create `frontend/src/lib/login-events-api.ts`:

```ts
import { createClient } from './http'

export type LoginEventType = 'login_success' | 'login_failure' | 'logout'

export type LoginEvent = {
  id: string
  userId: string | null
  userName: string | null
  eventType: LoginEventType
  ip: string
  userAgent: string
  createdAt: string
}

export type ListLoginEventsParams = {
  userId?: string
  onlyFailures?: boolean
  from?: string
  to?: string
  limit: number
  offset: number
}

const client = createClient(15_000)

export async function listLoginEvents(
  params: ListLoginEventsParams,
): Promise<{ items: LoginEvent[]; total: number }> {
  const query: Record<string, string> = {
    limit: String(params.limit),
    offset: String(params.offset),
  }
  if (params.userId) query.user_id = params.userId
  if (params.onlyFailures) query.only_failures = 'true'
  if (params.from) query.from = params.from
  if (params.to) query.to = params.to
  const res = await client.get<{ items: LoginEvent[]; total: number }>('/login-events', {
    params: query,
  })
  return res.data
}
```

如果 `createClient` 返回的对象 `get` 不支持 `{ params }` 选项，改为手动拼 query string：
`'/login-events?' + new URLSearchParams(query).toString()`。先看一眼 `http.ts` 确认：Run `sed -n '1,60p' frontend/src/lib/http.ts`。

- [ ] **Step 2: 类型检查**

Run: `cd frontend && npx tsc --noEmit`
Expected: 无错误

- [ ] **Step 3: 提交**

```bash
cd frontend && git add src/lib/login-events-api.ts
git commit -m "feat(audit): login events API client"
```

---

## Task 8: 前端看板页 + 路由 + 导航

**Files:**
- Create: `frontend/src/pages/LoginEventsPage.tsx`
- Test: `frontend/src/pages/LoginEventsPage.test.tsx`
- Modify: `frontend/src/router.tsx`
- Modify: `frontend/src/layouts/AppLayout.tsx`
- Modify: `frontend/src/layouts/AppLayout.test.tsx`

- [ ] **Step 1: 写页面测试（失败）**

Create `frontend/src/pages/LoginEventsPage.test.tsx`（参考 `AccountsPage.test.tsx` 的渲染/mock 写法；下方按其实际使用的 provider 包装方式调整）:

```tsx
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { LoginEventsPage } from './LoginEventsPage'
import * as api from '@/lib/login-events-api'

vi.mock('@/lib/login-events-api')
vi.mock('@/lib/accounts-api', () => ({
  listAccounts: vi.fn().mockResolvedValue([{ id: 'u-1', name: 'alice', role: 'user' }]),
}))

function renderPage() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <LoginEventsPage />
    </QueryClientProvider>,
  )
}

describe('LoginEventsPage', () => {
  beforeEach(() => {
    vi.mocked(api.listLoginEvents).mockResolvedValue({
      items: [
        {
          id: 'e1', userId: 'u-1', userName: 'alice', eventType: 'login_success',
          ip: '1.1.1.1', userAgent: 'ua', createdAt: '2026-06-27T00:00:00Z',
        },
        {
          id: 'e2', userId: null, userName: null, eventType: 'login_failure',
          ip: '2.2.2.2', userAgent: 'ua2', createdAt: '2026-06-27T00:01:00Z',
        },
      ],
      total: 2,
    })
  })

  it('renders events with username and anonymous failure', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('alice')).toBeInTheDocument())
    expect(screen.getByText('1.1.1.1')).toBeInTheDocument()
    // 失败尝试无用户名，展示匿名占位
    expect(screen.getByText('匿名')).toBeInTheDocument()
  })
})
```

- [ ] **Step 2: 跑测试，确认失败**

Run: `cd frontend && npx vitest run src/pages/LoginEventsPage.test.tsx`
Expected: FAIL（找不到 `LoginEventsPage`）

- [ ] **Step 3: 写页面**

Create `frontend/src/pages/LoginEventsPage.tsx`:

```tsx
import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { listLoginEvents, type LoginEventType } from '@/lib/login-events-api'
import { listAccounts } from '@/lib/accounts-api'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'

const PAGE_SIZE = 50

const TYPE_LABEL: Record<LoginEventType, string> = {
  login_success: '登录成功',
  login_failure: '登录失败',
  logout: '登出',
}

const TYPE_CLASS: Record<LoginEventType, string> = {
  login_success: 'text-green-600',
  login_failure: 'text-red-600',
  logout: 'text-muted-foreground',
}

export function LoginEventsPage() {
  const [userId, setUserId] = useState('')
  const [onlyFailures, setOnlyFailures] = useState(false)
  const [page, setPage] = useState(0)

  const { data: accounts } = useQuery({ queryKey: ['accounts'], queryFn: listAccounts })
  const { data } = useQuery({
    queryKey: ['login-events', userId, onlyFailures, page],
    queryFn: () =>
      listLoginEvents({
        userId: userId || undefined,
        onlyFailures: onlyFailures || undefined,
        limit: PAGE_SIZE,
        offset: page * PAGE_SIZE,
      }),
  })

  const items = data?.items ?? []
  const total = data?.total ?? 0
  const maxPage = Math.max(0, Math.ceil(total / PAGE_SIZE) - 1)

  return (
    <div className="space-y-4">
      <h1 className="text-2xl font-semibold">登录访问记录</h1>

      <Card>
        <CardHeader>
          <CardTitle>筛选</CardTitle>
        </CardHeader>
        <CardContent className="flex flex-wrap items-center gap-4">
          <label className="flex items-center gap-2 text-sm">
            用户
            <select
              className="rounded-md border bg-background px-2 py-1"
              value={userId}
              onChange={(e) => {
                setUserId(e.target.value)
                setPage(0)
              }}
            >
              <option value="">全部</option>
              {accounts?.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                </option>
              ))}
            </select>
          </label>
          <label className="flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              checked={onlyFailures}
              onChange={(e) => {
                setOnlyFailures(e.target.checked)
                setPage(0)
              }}
            />
            仅失败尝试
          </label>
        </CardContent>
      </Card>

      <Card>
        <CardContent className="overflow-x-auto p-0">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b text-left text-muted-foreground">
                <th className="px-4 py-2">时间</th>
                <th className="px-4 py-2">用户</th>
                <th className="px-4 py-2">事件</th>
                <th className="px-4 py-2">IP</th>
                <th className="px-4 py-2">设备</th>
              </tr>
            </thead>
            <tbody>
              {items.map((e) => (
                <tr key={e.id} className="border-b">
                  <td className="px-4 py-2 whitespace-nowrap">
                    {new Date(e.createdAt).toLocaleString()}
                  </td>
                  <td className="px-4 py-2">
                    {e.userName ?? <span className="text-muted-foreground">匿名</span>}
                  </td>
                  <td className={`px-4 py-2 ${TYPE_CLASS[e.eventType]}`}>
                    {TYPE_LABEL[e.eventType]}
                  </td>
                  <td className="px-4 py-2">{e.ip}</td>
                  <td className="max-w-xs truncate px-4 py-2" title={e.userAgent}>
                    {e.userAgent}
                  </td>
                </tr>
              ))}
              {items.length === 0 && (
                <tr>
                  <td colSpan={5} className="px-4 py-6 text-center text-muted-foreground">
                    暂无记录
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </CardContent>
      </Card>

      <div className="flex items-center justify-between text-sm">
        <span className="text-muted-foreground">共 {total} 条</span>
        <div className="flex items-center gap-2">
          <Button variant="outline" disabled={page <= 0} onClick={() => setPage((p) => p - 1)}>
            上一页
          </Button>
          <span>
            {page + 1} / {maxPage + 1}
          </span>
          <Button variant="outline" disabled={page >= maxPage} onClick={() => setPage((p) => p + 1)}>
            下一页
          </Button>
        </div>
      </div>
    </div>
  )
}
```

- [ ] **Step 4: 跑页面测试，确认通过**

Run: `cd frontend && npx vitest run src/pages/LoginEventsPage.test.tsx`
Expected: PASS

- [ ] **Step 5: 注册路由**

In `frontend/src/router.tsx`，import 区加：

```ts
import { LoginEventsPage } from '@/pages/LoginEventsPage'
```

在 `{ path: 'accounts', element: <AccountsPage /> },` 下方加：

```ts
      { path: 'login-events', element: <LoginEventsPage /> },
```

- [ ] **Step 6: 加导航项并断言可见性**

In `frontend/src/layouts/AppLayout.tsx`，import 的 lucide 图标列表里加 `Activity`（与现有 `Users` 同处）。把 admin 门控行改为：

```tsx
    ...(user?.role === 'admin'
      ? [
          { to: '/accounts', label: '账号管理', icon: Users },
          { to: '/login-events', label: '访问记录', icon: Activity },
        ]
      : []),
```

In `frontend/src/layouts/AppLayout.test.tsx`，参考现有「账号管理」可见性测试，新增/扩展断言：admin 渲染时出现「访问记录」，普通用户不出现。示例断言行（嵌入现有 admin 测试用例）：

```tsx
expect(screen.getByText('访问记录')).toBeInTheDocument()
```

以及在普通用户用例中：

```tsx
expect(screen.queryByText('访问记录')).not.toBeInTheDocument()
```

- [ ] **Step 7: 跑前端相关测试 + 类型检查**

Run: `cd frontend && npx vitest run src/pages/LoginEventsPage.test.tsx src/layouts/AppLayout.test.tsx && npx tsc --noEmit`
Expected: PASS，无类型错误

- [ ] **Step 8: 提交**

```bash
cd frontend && git add src/pages/LoginEventsPage.tsx src/pages/LoginEventsPage.test.tsx src/router.tsx src/layouts/AppLayout.tsx src/layouts/AppLayout.test.tsx
git commit -m "feat(audit): login events dashboard page, route and nav"
```

---

## Task 9: 全量验证

- [ ] **Step 1: 后端全量测试**

Run: `cd backend && go build ./... && go test ./...`
Expected: 全部 PASS

- [ ] **Step 2: 前端全量测试 + 构建**

Run: `cd frontend && npx vitest run && npm run build`
Expected: 全部 PASS，构建成功

- [ ] **Step 3: 手动冒烟（可选）**

启动后端 + 前端，用 admin 登录、登出、再用错误口令登录一次；打开「访问记录」确认能看到三条记录、失败那条显示「匿名」、IP/时间正确。普通用户登录确认看不到「访问记录」菜单、直接访问 `/api/login-events` 返回 403。

---

## Self-Review 记录

- **Spec 覆盖**：数据模型(Task 1) / 仓储(Task 2) / AuthService 旁路记录三类事件(Task 3) / IP(X-Forwarded-For 优先)+UA 提取(Task 4) / 仅 admin 读取接口(Task 5) / 接线(Task 6) / 前端 API(Task 7) / 看板页+筛选+分页+导航门控(Task 8) / 验证(Task 9)。永久保留 = 不实现清理，已隐含覆盖。
- **类型一致**：`LoginContext`、`LoginEventSink`、`LoginEventFilter`、`LoginEventRow`、`NewLoginEventRepository`、`NewLoginEventHandler`、`RouterArgs.LoginEventHandler`、前端 `listLoginEvents`/`LoginEvent` 全程一致。
- **无占位符**：每个改动步骤均含完整代码或精确改法。少数处（`newTestDB` helper 名、`http.ts` 的 query 用法、`handlers_auth_test.go` 既有 fake 结构、`AppLayout.test.tsx` 既有用例结构）已注明先查证再套用的具体命令，因这些依赖现有文件实际形态。
