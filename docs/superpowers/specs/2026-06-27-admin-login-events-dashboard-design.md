# 管理员访问记录看板（登录/会话审计）设计

日期：2026-06-27

## 背景与目标

管理员希望在后台看到"不同用户的访问请求"。经澄清，本期范围聚焦于**登录/会话事件**：记录每个用户的登录成功、登出，以及无法归属到具体账号的登录失败尝试，并在一个**仅管理员可见**的看板里以可筛选的明细列表呈现。

本系统采用**口令登录**（只输口令、没有用户名），因此：
- 登录**成功**能明确归属到某个用户；
- 登录**失败**时口令不匹配任何账号，**无法归属到具体用户**，只能记录"有一次失败尝试 + IP + 时间"。

## 范围

In scope：
- 记录三类事件：`login_success`、`login_failure`、`logout`。
- 看板：可按用户筛选的登录明细列表，字段含时间、用户、事件类型、IP、设备(User-Agent)；失败尝试可通过"仅失败尝试"开关单独查看。
- 数据**永久保留**（暂不做定时清理）。
- 仅 `admin` 角色可访问看板与对应 API。

Out of scope（YAGNI，本期不做）：
- 通用 HTTP API 全量审计日志（非仅登录）。
- 聚合统计/趋势图、概览卡片。
- 安全告警（失败次数阈值、陌生 IP 检测等）。
- 日志保留/清理策略、导出 CSV。
- 记录登录失败时尝试的口令明文（安全底线，永不记录）。

## 架构决策

**在 application 层的 `AuthService` 里记录事件（方案 A）**，而非用 gin 中间件拦截。
理由：service 自身清楚事件语义（成功/失败/登出、是哪个用户），完全贴合现有 clean architecture（domain / application / infrastructure-repository / interfaces-http，repo-per-entity）。中间件方案拿不到"是哪个用户"，且要靠解析请求体/响应码猜测语义，不可靠。

写审计是**旁路**：事件写入失败**不阻断**登录/登出主流程（只记应用日志）。

## 第 1 节：数据模型

新增 migration `backend/internal/infrastructure/db/migrations/011_login_events.sql`：

```sql
CREATE TABLE IF NOT EXISTS login_event (
  id          TEXT PRIMARY KEY,
  user_id     TEXT,                 -- 成功/登出有值；失败为 NULL（口令不匹配任何账号）
  event_type  TEXT NOT NULL,        -- 'login_success' | 'login_failure' | 'logout'
  ip          TEXT NOT NULL DEFAULT '',
  user_agent  TEXT NOT NULL DEFAULT '',
  created_at  INTEGER NOT NULL      -- Unix 秒，沿用现有时间戳风格
);
CREATE INDEX IF NOT EXISTS idx_login_event_user    ON login_event(user_id);
CREATE INDEX IF NOT EXISTS idx_login_event_created ON login_event(created_at);
```

要点：
- `user_id` **可空**：失败尝试归不到人就是 `NULL`，展示时用 `LEFT JOIN app_user` 带出用户名。
- **不**加外键 `ON DELETE CASCADE`：审计记录在账号删除后仍需保留，`user_id` 仅作软引用 + LEFT JOIN。
- 绝不存口令明文。

domain 层新增 `backend/internal/domain/login_event.go`：

```go
type LoginEventType string
const (
    LoginSuccess LoginEventType = "login_success"
    LoginFailure LoginEventType = "login_failure"
    Logout       LoginEventType = "logout"
)

type LoginEvent struct {
    ID        string
    UserID    string    // 失败时为空字符串
    EventType LoginEventType
    IP        string
    UserAgent string
    CreatedAt time.Time
}
```

## 第 2 节：后端层

### 仓储 `repository/login_event_repo.go`

沿用 repo-per-entity 风格：

```go
type LoginEventRepo struct { db *sql.DB }

func (r *LoginEventRepo) Append(ctx context.Context, e domain.LoginEvent) error
func (r *LoginEventRepo) List(ctx context.Context, f LoginEventFilter) ([]LoginEventRow, int, error)
```

`LoginEventFilter`：
- `UserID *string`：按用户筛选。
- `OnlyFailures bool`：仅查 `event_type = 'login_failure'`（即 `user_id IS NULL` 的失败尝试）。
- `From, To *time.Time`：时间范围，均可选。
- `Limit, Offset int`：分页。

`List` 返回**带用户名的行**（`LEFT JOIN app_user ON login_event.user_id = app_user.id`，带出 `user_name`，失败时为 NULL）以及匹配总数（供前端分页）。`LoginEventRow` = `domain.LoginEvent` + `UserName *string`。

域模型 ↔ DB 列转换约定：`domain.LoginEvent.UserID` 为 `string`（失败时空串），`Append` 写库时把空串映射为 `NULL`，`List`/读库时把 `NULL` 映射回空串；handler 序列化 JSON 时空串再映射为 `userId: null`。

### `AuthService` 改造

引入轻量上下文结构，避免 IP/UA 散落成多个参数：

```go
type LoginContext struct { IP, UserAgent string }
```

新增可选事件记录器依赖（接口）：

```go
type LoginEventSink interface {
    Append(ctx context.Context, e domain.LoginEvent) error
}
```

`AuthServiceArgs` 增加 `Events LoginEventSink` 字段。若为 nil 则跳过写入（保持现有测试可平滑过渡）。

改动三处登录路径（写入失败仅记应用日志，不阻断主流程）：
- `Login(ctx, passphrase, meta LoginContext)`：
  - 口令命中 → 签发会话后写 `login_success`（带 user_id、IP、UA）。
  - 全部不匹配 → 在返回 `ErrInvalidCredentials` 前写 `login_failure`（user_id 为空）。
- `Logout(ctx, rawToken, meta LoginContext)`：删除 session **前**先 `GetByTokenHash` 拿到 `UserID`，再写 `logout`，然后删除。（当前 `Logout` 仅有 token，必须先查出用户。）

### HTTP 层

`AuthUseCase` 接口的 `Login`/`Logout` 增加 `LoginContext` 参数；`handlers_auth.go` 提取并传入：
- **IP**：系统部署在 nginx 之后，优先取 `X-Forwarded-For` 的第一个 IP；取不到再退回 `c.ClientIP()`。
- **User-Agent**：`c.Request.UserAgent()`。

### 看板 API（仅 admin）

新增 `handlers_login_events.go`：

```
GET /api/login-events?user_id=&only_failures=&from=&to=&limit=&offset=
```

返回 `{ items: [...], total: N }`。挂在 `RequireAdmin()` 分组下（与 `/api/accounts` 一致），复用现有管理员鉴权。`RouterArgs` 增加对应 handler 与 use case 字段并在 `router.go` 接线。

## 第 3 节：前端看板

沿用现有 `pages/*Page.tsx` + `lib/*-api.ts` + admin nav 门控模式。

### API 客户端 `lib/login-events-api.ts`

```ts
export interface LoginEvent {
  id: string
  userId: string | null
  userName: string | null   // 后端 LEFT JOIN 带出；失败尝试为 null
  eventType: 'login_success' | 'login_failure' | 'logout'
  ip: string
  userAgent: string
  createdAt: string
}
listLoginEvents(params: {
  userId?: string; onlyFailures?: boolean;
  from?: string; to?: string; limit: number; offset: number
}): Promise<{ items: LoginEvent[]; total: number }>
```

### 页面 `pages/LoginEventsPage.tsx`

一张可筛选的明细表：
- **筛选栏**：用户下拉（复用 `accounts-api` 拉账号列表）、"仅失败尝试"开关、时间范围（可选）。
- **表格列**：时间 | 用户（失败显示"未知/匿名"灰字）| 事件类型（成功=绿、失败=红、登出=灰的小徽章）| IP | 设备(User-Agent，过长截断 + 悬浮显示全文)。
- **分页**：基于后端返回的 `total`，沿用现有列表页分页写法。

### 导航接入 `layouts/AppLayout.tsx`

在现有 admin 门控行追加一项（仅 `user?.role === 'admin'` 可见）：

```ts
...(user?.role === 'admin' ? [
  { to: '/accounts', label: '账号管理', icon: Users },
  { to: '/login-events', label: '访问记录', icon: Activity },   // 新增
] : []),
```

路由在现有路由表加 `/login-events`，放在需登录区域。菜单名「访问记录」，页面标题「登录访问记录」。

## 测试

- 后端：
  - `login_event_repo_test.go`：Append + List（按用户筛选、仅失败、时间范围、分页、LEFT JOIN 用户名）。
  - `auth_service_test.go`：三类事件写入正确（成功带 user_id、失败 user_id 为空、登出先查用户再删）；事件写入失败不阻断主流程。
  - `handlers_login_events_test.go` / `router_test.go`：`GET /api/login-events` 仅 admin 可访问、参数解析、响应结构。
  - `handlers_auth_test.go`：IP（X-Forwarded-For 优先）与 UA 正确传入。
- 前端：
  - `LoginEventsPage.test.tsx`：渲染列表、用户筛选、"仅失败尝试"开关、分页交互。
  - `AppLayout.test.tsx`：admin 可见「访问记录」、普通用户不可见。

## 错误处理

- 审计写入失败：仅记应用日志，不影响登录/登出/鉴权主流程。
- 看板 API：非 admin 返回 403（复用 `RequireAdmin`）；参数非法返回 400。

## 数据流

1. 用户提交口令 → `AuthHandler.Login` 提取 IP/UA → `AuthService.Login` 比对口令 → 命中签发会话并写 `login_success`，未命中写 `login_failure` → 响应。
2. 用户登出 → `AuthHandler.Logout` 提取 IP/UA → `AuthService.Logout` 先查 session 拿 userID、写 `logout`、再删 session → 响应。
3. 管理员打开看板 → 前端 `listLoginEvents` → `GET /api/login-events`（RequireAdmin）→ `LoginEventRepo.List`（LEFT JOIN app_user）→ 返回带用户名的明细 + total → 表格渲染。
