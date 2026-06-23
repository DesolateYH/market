# 登录系统与多用户数据隔离 — 设计文档

- **日期**: 2026-06-24
- **状态**: 已与用户确认，待转实现计划
- **目标**: 为目前的单用户工具引入"登录系统 + 不同登录拥有各自的数据"（多租户数据隔离）。

## 1. 背景与现状

当前应用是一个股票/基金组合分析工具：

- **后端**: Go + Gin，SQLite，DDD 分层（`domain` → `application` → `infrastructure/repository` → `interfaces/http`），顺序编号的 SQL 迁移（现为 `001`–`008`）。
- **前端**: React + Vite + React Router（`createBrowserRouter`）+ TanStack Query；每个 api 模块各自 `axios.create`（约 12 个独立实例），均无拦截器、无鉴权头。
- **现状**: 完全单用户。所有数据（`portfolio`、`watchlist`、`analysis_run`、`scheduled_job`、`alert_rule`、`alert_event`、`notification`、`report_template`、`report_run`、`recommendation_run`，以及全局键值表 `app_setting`）都没有归属。`main.go` 注释亦称其为 "single-user local tool"。

## 2. 关键决策（已确认）

| 维度 | 决策 |
|---|---|
| 使用场景 | 小范围信任的人（家人/朋友）共用一个部署，不面向公网；威胁模型较弱，但密码需正规哈希。 |
| 注册方式 | 开放自助注册（新账号即普通用户 `role=user`）。 |
| 设置划分 | 基础设施密钥（`ai_config` / `smtp_config` / `ocr_config`）**全局共享、仅管理员可改**；偏好（`source_config`）**每用户独立**；其余业务数据全部每用户独立。 |
| 存量数据 | 迁移到一个预置的 `admin` 账号（该账号同时拥有管理员角色）。 |
| 角色 | 轻量两级：`admin` / `user`。仅 `admin` 能编辑全局密钥。 |
| 鉴权机制 | **服务端不透明会话 token**，经 `Authorization: Bearer` 头传递；密码用 **bcrypt**。 |
| 数据隔离方式 | **显式 `userID`** 贯穿 service → repository，每条 owned-table 查询强制 `WHERE user_id = ?`。 |

### 2.1 为什么选这两条架构主线

- **Bearer token + 服务端会话表**：相比 HttpOnly cookie，无需 `AllowCredentials`、固定 origin、SameSite、`withCredentials` 等跨 `:5173`↔`:8000` 的额外处理，只需给 CORS 加 `Authorization` 允许头即可；相比无状态 JWT，服务端会话可真正登出/吊销。token 存 `localStorage` 有 XSS 风险，对"小范围信任"场景可接受。
- **显式 `userID`**：相比把 `userID` 藏进 `context.Context` 的隐式做法，显式参数有编译期安全、贴合本仓库显式依赖注入风格、最难发生跨租户泄漏；代价是仓储签名改动较多（可接受）。

## 3. 数据模型与迁移

### 3.1 新增表（迁移 `009_users_and_sessions.sql`，纯结构）

```sql
CREATE TABLE IF NOT EXISTS app_user (
  id            TEXT PRIMARY KEY,            -- uuid
  username      TEXT NOT NULL UNIQUE,        -- 大小写不敏感唯一（存小写）
  password_hash TEXT NOT NULL,               -- bcrypt
  role          TEXT NOT NULL DEFAULT 'user',-- 'admin' | 'user'
  created_at    INTEGER NOT NULL,
  updated_at    INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS session (
  id           TEXT PRIMARY KEY,             -- uuid（内部）
  token_hash   TEXT NOT NULL UNIQUE,         -- sha-256(随机 bearer token)，绝不存原文
  user_id      TEXT NOT NULL REFERENCES app_user(id) ON DELETE CASCADE,
  created_at   INTEGER NOT NULL,
  expires_at   INTEGER NOT NULL,             -- 滑动过期，约 30 天
  last_seen_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_session_user ON session(user_id);
CREATE INDEX IF NOT EXISTS idx_session_expires ON session(expires_at);
```

### 3.2 归属列

给以下**顶层**业务表各加 `user_id TEXT NOT NULL DEFAULT ''` 并建 `user_id` 索引：

`portfolio`、`watchlist`、`analysis_run`、`scheduled_job`、`alert_rule`、`alert_event`、`notification`、`report_template`、`recommendation_run`。

**子表不加 `user_id`**，仅通过已归属的父表访问（不会泄漏）：
`portfolio_holding`、`watchlist_item`、`job_run`、`report_run`、`recommendation_target`、`recommendation_action`。

**保持全局/共享（不变）**：`market_data_cache`、`schema_migration`。

### 3.3 `app_setting` 拆分

加 `user_id` 列，主键改为 `(user_id, key)`：

- 基础设施密钥（`ai_config`、`smtp_config`、`ocr_config`）放在保留作用域 `'__global__'`（仅管理员写）。
- `source_config` 改为每用户独立（以真实 `user_id` 为键，无则回落默认值）。

> SQLite 改主键需走"建新表→拷贝→改名"模式（参考既有 `007_nullable_run_portfolio.sql` 的做法）。

### 3.4 管理员初始化 + 历史数据回填

放在 `main.go` 中 `db.Migrate` 之后的 Go 步骤（让 bcrypt 留在 Go、且**幂等**）：

1. 若 `app_user` 为空，创建管理员：用户名取 `ADMIN_USERNAME`（默认 `admin`），密码取 `ADMIN_PASSWORD`（未设则随机生成、在日志打印一次并附"请尽快修改"警告），`role='admin'`。
2. 回填所有顶层业务表：`user_id = '' → <adminID>`。
3. 重新归类设置：把 `ai_config`/`smtp_config`/`ocr_config` 行移到 `'__global__'`；把现有 `source_config` 行移到 `<adminID>`。

幂等含义：再次启动时若 admin 已存在、且无 `user_id=''` 的残留行，则三步均为空操作。

## 4. 后端认证层

### 4.1 领域层 `internal/domain/user.go`

- `User{ ID, Username, PasswordHash, Role, CreatedAt, UpdatedAt }`；`Role` 常量 `RoleAdmin="admin"` / `RoleUser="user"`。
- `Session{ ID, TokenHash, UserID, CreatedAt, ExpiresAt, LastSeenAt }`。
- 校验：用户名长度/字符白名单、密码最小长度（≥8）；相关领域错误（如 `ErrUsernameTaken`、`ErrInvalidCredentials`）。

### 4.2 仓储层

- `repository/user_repo.go` — `UserRepository`：`Create`、`GetByID`、`GetByUsername`(小写匹配)、`UpdatePassword`、`CountAll`。
- `repository/session_repo.go` — `SessionRepository`：`Create`、`GetByTokenHash`、`Touch`(滑动续期 + `last_seen`)、`Delete`(登出)、`DeleteExpired`(清理)。

### 4.3 应用层 `internal/application/auth_service.go`

`AuthService`（依赖 `Users`、`Sessions`）：

- `Register(ctx, username, password) → (User, token)`：bcrypt 哈希，`role=user`，用户名不区分大小写去重；注册即自动登录。
- `Login(ctx, username, password) → (User, token)`：校验 bcrypt → 建会话 → 返回**原始 token（仅此一次）**。
- `Authenticate(ctx, rawToken) → User`：按 `sha256(token)` 查会话、校验未过期、滑动续期，供中间件使用。
- `Logout(ctx, token)`、`ChangePassword(ctx, userID, old, new)`。
- `EnsureAdmin(...)`：3.4 的启动初始化逻辑。
- Token 生成：`crypto/rand` 32 字节 → base64url；库里只存 `sha-256`。

### 4.4 HTTP 层 `internal/interfaces/http/handlers_auth.go` + 中间件

**公开接口**：

- `POST /api/auth/register` → `{username, password}` → `{user, token}`
- `POST /api/auth/login` → `{username, password}` → `{user, token}`

**需登录**：

- `POST /api/auth/logout`
- `GET /api/auth/me`（前端启动水合当前用户）
- `POST /api/auth/change-password`

**中间件**：

- `RequireAuth`：读 `Authorization: Bearer <token>` → `Authenticate` → 把 `userID`、`role` 写入 `gin.Context`；失败 401。
- `RequireAdmin`：校验 `role==admin`，否则 403；用于全局密钥写接口。
- 统一辅助 `currentUserID(c)`。

**安全要点**（贴合"小范围信任"）：

- bcrypt 默认 cost；登录失败统一返回"用户名或密码错误"（防枚举）。
- 滑动过期约 30 天；`last_seen` 写入做节流（超过阈值才更新），避免每请求写库。
- 过期会话：认证时惰性拒绝 + 启动时 `DeleteExpired` 清一次。
- `/api/auth/login`、`/register` 在现有 60/min 之外可加更严限流，防暴力破解。

## 5. 数据归属贯穿业务层与后台任务

### 5.1 统一仓储归属模式

所有顶层业务 repo 一致：

- 插入：写入 `user_id`。
- 读/改/删：每条查询带 `AND user_id = ?`；按 id 取不到或属于他人一律返回 `ErrNotFound`（他人无法探知 id 是否存在）。
- 子表仍只经由已归属的父表访问。

### 5.2 服务层签名加 `userID`

在 service 边界显式传入（符合现有显式依赖风格）。涉及：
`PortfolioManagementService`、`AnalysisOrchestrator`、`RecommendationService`、`WatchlistService`、`AlertService`、`NotificationService`、`PerformanceService`、`DashboardService`、`ReportService`、`ScheduleService`。

（`PortfolioImportService` 只做 OCR + 结构化、不落库，无需 `userID`，但使用下文的全局密钥。）

### 5.3 HTTP handler

每个 handler 用 `currentUserID(c)` 取用户后传入 service；`analysis_run` / `recommendation_run` / `report_run` 落库时写入该 `user_id`。

### 5.4 后台任务的"代表用户"机制

后台无 HTTP 用户上下文，故由数据自带归属决定 actor：

- **调度任务**：`scheduled_job` 带 `user_id`；触发时把 `job.UserID` 作为 actor 传入 orchestrator / recommendation / report 调用。
- **告警评估**：`alert_rule` 带 `user_id`；`RefreshAndEvaluate` 以规则所属用户为 actor。
- **异步任务**（quick-analyze / 组合分析 / 推荐的 `/async`）：HTTP 入队时捕获 `userID` 存进 task spec，worker 以该用户身份执行并落库。
- **完成通知**：`main.go` 的 `OnTerminal` 回调改为向**任务所属用户**派发（task view 增 `UserID` 字段，`NotificationService.Dispatch` 带 `userID`）。

### 5.5 设置服务拆分

- `GetAIConfig` / `GetSMTPConfig` / `GetOCRConfig` → 读 `'__global__'` 作用域，**不需 userID**；供后台服务、邮件、OCR 导入直接使用。
- `GetSourceConfig(userID)` / `UpdateSourceConfig(userID)` → 每用户独立；分析时 orchestrator 用 actor 的 `userID` 取其 `source_config`（调度分析用 `job.UserID`，回落默认值）。
- `PUT /api/settings` 中 ai/smtp/ocr 部分挂 `RequireAdmin`；`source_config` 部分任何登录用户可改自己的。

### 5.6 保持全局/共享

`market_data_cache`、行情查询接口 `GET /api/assets/quote`、`/api/fund/info`（仍需登录，但数据不分用户）。

## 6. 前端

### 6.1 收敛为共享 axios 客户端（顺手改进）

新建 `lib/http.ts` 导出统一配置的实例：

- 请求拦截器：从 token 持有器注入 `Authorization: Bearer <token>`。
- 响应拦截器：遇 `401` → 清本地 token + 触发跳转登录。
- 现有 12 个 api 模块改为 `import { client } from './http'`，不再各自 `axios.create`。

> 必须共享工厂：`axios.create` 的实例不继承全局拦截器；否则要在 12 个实例上重复加拦截器。

### 6.2 登录态管理 `components/auth-provider.tsx` + `auth-context.ts`

仿现有 theme / task-center provider 风格：

- 持有 `{ user, token, status }`；token 存 `localStorage`（键 `market.authToken`），同步给 `http.ts` 的 token 持有器。
- 启动若有 token → 调 `GET /api/auth/me` 水合；401 则清空。水合期间显示加载态，避免闪烁。
- 登出：调 `/auth/logout` → 清 token + `queryClient.clear()`（清掉上个用户缓存）→ 跳 `/login`。

### 6.3 接口与页面

- `lib/auth-api.ts`：`login`、`register`、`logout`、`getMe`、`changePassword`。
- 新页面 `pages/LoginPage.tsx`、`pages/RegisterPage.tsx`：表单 → 成功写入登录态 → 跳转原目标路由。

### 6.4 路由守卫 `router.tsx`

- 新增**公开**路由 `/login`、`/register`（在 `AppLayout` 之外）。
- 受保护路由用 `RequireAuth` 包住 `AppLayout`：无有效会话 → 重定向 `/login` 并带上原路径（`?redirect=`）。

### 6.5 顶栏用户菜单 `layouts/AppLayout.tsx`

- 显示当前用户名 + 下拉：「修改密码」「退出登录」。

### 6.6 设置页按角色显隐 `pages/SettingsPage.tsx`

- AI / SMTP / OCR（全局密钥）区块仅 `admin` 可见可改；普通用户看到自己的 `source_config` 偏好。依据登录态 `user.role`。

### 6.7 特殊点：SSE 任务流 `/api/tasks/stream`

`EventSource` 无法设自定义请求头，故该接口认证改为接受 `?access_token=<token>` 查询参数（后端该路由从 header **或** query 取 token）。其余接口仍走 Bearer header。

## 7. 测试策略

### 7.1 后端 — 新增测试

- `domain/user_test.go`：用户名/密码校验、角色。
- `repository/user_repo_test.go`、`session_repo_test.go`：CRUD、按 token_hash 查询、过期与 `DeleteExpired`、用户名大小写不敏感唯一。
- `application/auth_service_test.go`：注册（去重 + 哈希）、登录（错密码→统一错误）、`Authenticate`（有效/过期/未知 token、滑动续期）、登出、改密、`EnsureAdmin` 幂等 + 回填。
- HTTP：`handlers_auth_test.go`（各接口正反路径）+ 中间件测试（`RequireAuth` 401、`RequireAdmin` 403）。
- 迁移/初始化测试：预置"无主"行（`user_id=''`）+ 现有设置 → 跑迁移 + `EnsureAdmin` → 断言归属落到 admin、ai/smtp/ocr 移到 `__global__`、`source_config` 移到 admin。

### 7.2 后端 — 现有测试影响

- 每个业务 repo 测试先建用户、传 `userID`；新增**跨用户隔离**用例（用户 B 取/改/删用户 A 的行 → `ErrNotFound`），作为一等安全测试。
- service / handler 测试统一加 `userID`；提供测试助手 `seedUserWithSession(t, role)` + 设置 `Authorization` 头（或直接注入 gin context）。
- `router_test.go`：受保护路由无 token → 401；`/auth/*` 公开。

### 7.3 前端 — 测试

- 现有 api 测试当前 mock `axios.create`；收敛到 `lib/http.ts` 后改为统一 mock 共享 client（集中一处）。
- 新增：`auth-api.test.ts`、`auth-provider.test.tsx`（水合 / 401 清理 / 登出清缓存）、`LoginPage`/`RegisterPage` 表单与跳转、路由守卫未登录跳转、`SettingsPage` 角色显隐、http 拦截器（注入头 + 401 登出）。

### 7.4 纪律

沿用仓库重测试风格，按 TDD 推进；显式 `userID` 会让编译器逐个暴露调用点，便于"改一处补一处测试"。跨租户隔离是安全关键不变量，必须有对应测试。

## 8. 配套改动与影响面

- 环境变量新增：`ADMIN_USERNAME`、`ADMIN_PASSWORD`（、可选 `SESSION_TTL`）；更新 `.env.example`、`README.md`。
- CORS `AllowHeaders` 增加 `Authorization`。
- 依赖：`golang.org/x/crypto/bcrypt`（如未引入需 `go get`）。
- 规模较大：几乎触及所有 repo/service/handler + 前端基础设施。

### 8.1 实现顺序建议（详细计划交给后续 writing-plans）

1. 迁移 `009` + 领域/`user`、`session` 仓储 + `AuthService` + 中间件 + `EnsureAdmin` 初始化 → 登录可用。
2. 按业务纵切逐个加 `userID`（组合 → 自选 → 分析运行 → 推荐 → 告警 → 通知 → 性能 → 仪表盘 → 报告 → 调度），改一处补一处测试 + 隔离测试。
3. 后台任务/通知的"代表用户"机制。
4. 设置拆分（全局密钥 vs 每用户 `source_config`，角色限制）。
5. 前端共享 client + 登录态 + 路由守卫 + 登录/注册页 + 用户菜单。
6. 设置页角色显隐 + SSE token 查询参数。

## 9. 非目标（YAGNI）

- 不做密码找回/邮箱验证/双因素。
- 不做管理员后台的用户管理 UI（开放自助注册已满足；如需可后续迭代）。
- 不做组织/团队/共享组合等多人协作语义（数据严格按个人隔离）。
- 不做 OAuth/SSO（仅预留 `role` 字段，不实现）。
