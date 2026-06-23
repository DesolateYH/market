# 后端多用户数据隔离（Plan 2 / 共 3）实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把 `userID` 贯穿所有业务 repo/service/handler，对现有业务路由强制鉴权，并让后台任务（异步任务/调度/告警/通知）以"数据所属用户"身份运行——实现"不同登录拥有各自数据"。

**Architecture:** 沿用 Plan 1 已落地的认证基座（`RequireAuth`/`currentUserID`、`AuthService`、9 张表已具备 `user_id` 列且已回填到管理员）。本计划为**纯代码改动**（无新迁移）：repo 层每条查询加 `WHERE user_id = ?` 并在写入时落 `user_id`；service 层方法签名增加 `userID string`；handler 用 `currentUserID(c)` 取出并下传；后台任务把"代表用户"通过 task spec / scheduled_job.user_id 携带。

**Tech Stack:** Go 1.25、gin、sqlx、modernc sqlite。后端命令均在 `backend/` 目录执行。

参考：
- spec：`docs/superpowers/specs/2026-06-24-login-multi-user-isolation-design.md`（§5）
- Plan 1：`docs/superpowers/plans/2026-06-24-login-auth-foundation.md`

---

## 范围与非范围

**本计划做：**
- 强制鉴权：除 `/api/health`、`/api/auth/register`、`/api/auth/login` 外，所有 `/api` 路由走 `RequireAuth`。
- 9 个业务纵切按用户隔离：portfolio、watchlist、analysis_run、recommendation、alert（+alert_event）、notification、report（template+run）、performance、dashboard。
- 后台任务"代表用户"：异步 task、调度 job、告警评估、完成通知。

**本计划不做（留给后续）：**
- **Plan 2.5（设置拆分）**：`app_setting` 复合主键重建（迁移 010）、设置服务作用域化、全局密钥 `RequireAdmin`、`source_config` 每用户独立。**本计划期间设置保持全局共享**（任何登录用户可读写），这是可接受的中间态（属配置非业务数据，且与"密钥共享"决策一致）。
- **Plan 3**：前端。

---

## 通用配方（Scoping Recipe，全程一致，先读）

每个业务纵切按下面三层统一改造：

**Repo 层**（在 `internal/infrastructure/repository/<x>_repo.go`）：
- `Create(ctx, userID, ...)`：`INSERT ... (user_id, ...) VALUES (?, ...)` 落 `user_id`。
- `Get/Update/Delete(ctx, userID, id ...)`：`WHERE id = ? AND user_id = ?`；`Update/Delete` 的 `RowsAffected()==0` → `ErrNotFound`；`Get` 的 `sql.ErrNoRows` → `ErrNotFound`。
- `List(ctx, userID)`：`WHERE user_id = ?`。
- "按 portfolio" 的列表（如 analysis_run/recommendation/alert by portfolio）：查询加 `AND user_id = ?`（纵深防御，避免越权读他人 portfolio 的子数据）。

**Service 层**（在 `internal/application/<x>_service.go`）：
- 在 `ctx` 之后新增 `userID string` 参数，原样下传给 repo。
- 接口（`PortfolioRepo`/`WatchlistRepo`/… 这些定义在 application 包里的 store 接口）同步加 `userID`。

**Handler 层**（在 `internal/interfaces/http/handlers_<x>.go`）：
- 方法体首行取 `uid := currentUserID(c)`（`currentUserID` 来自 Plan 1 的 `middleware_auth.go`）。
- 把 `uid` 作为第一个业务参数传给 service。
- handler 依赖的 `UseCase` 接口同步加 `userID`。

**测试**：
- repo 测试：每用例先 `seedUser`（直接 INSERT 一行 app_user 或用现成 id 即可，因 repo 不校验外键存在性，user_id 只是字符串过滤），断言**跨用户隔离**（用户 B `Get/Update/Delete/List` 拿不到用户 A 的行）。
- service 测试：透传 `userID`。
- handler 测试：经 `RequireAuth`，需带 token —— 用 Task 1 引入的 `newAuthedRouter`/`authReq` 助手。

> 注：`user_id` 列已由 Plan 1 的迁移 009 添加（默认 `''`）。repo 测试里 INSERT 业务行时显式给 `user_id`，或经新版 repo 方法写入。

---

## Task 1: 强制鉴权 + handler 测试鉴权助手

让所有业务路由走 `RequireAuth`，并提供统一的"带鉴权请求"测试助手，更新现有 handler 测试。

**Files:**
- Modify: `backend/internal/interfaces/http/router.go`
- Create: `backend/internal/interfaces/http/testauth_test.go`
- Modify: 现有所有 `handlers_*_test.go`（构造 router 处加 `Auth`/`AuthHandler`，请求加 Authorization 头）

- [ ] **Step 1: 写鉴权测试助手**

创建 `backend/internal/interfaces/http/testauth_test.go`：

```go
package httpapi

import (
	"context"

	"market-backend/internal/domain"
)

// testAuth 是 handler 测试用的最小 AuthUseCase：固定 token "test-token" 映射到给定用户。
type testAuth struct {
	user domain.User
}

func newTestAuth(userID, role string) *testAuth {
	return &testAuth{user: domain.User{ID: userID, Username: userID, Role: domain.Role(role)}}
}

const testToken = "test-token"

func (a *testAuth) Register(_ context.Context, _, _ string) (domain.User, string, error) {
	return a.user, testToken, nil
}
func (a *testAuth) Login(_ context.Context, _, _ string) (domain.User, string, error) {
	return a.user, testToken, nil
}
func (a *testAuth) Authenticate(_ context.Context, token string) (domain.User, error) {
	if token != testToken {
		return domain.User{}, domain.ErrSessionNotFound
	}
	return a.user, nil
}
func (a *testAuth) Logout(_ context.Context, _ string) error                 { return nil }
func (a *testAuth) ChangePassword(_ context.Context, _, _, _ string) error   { return nil }
```

- [ ] **Step 2: 在 router.go 把业务路由收拢到 RequireAuth 组**

把 `api := router.Group("/api")` 块改为：公开路由（health + auth/register + auth/login）留在 `api`；其余全部放进 `secure := api.Group(""); secure.Use(RequireAuth(args.Auth))`，并把后续所有 `api.GET/POST/...` 改成 `secure.GET/POST/...`（包括 screenshot 上传、settings、portfolios、watchlists、schedules、alerts、notifications、performance、dashboard、reports、tasks、assets/quote、fund/info、analyze 等）。`auth/me`、`auth/logout`、`auth/change-password` 已在 Plan 1 的 `authed` 组，可合并进 `secure`。

最终骨架（节选，注意把原有所有业务路由迁到 `secure`）：

```go
	api := router.Group("/api")
	{
		// 公开
		api.GET("/health", handler.Health)
		api.POST("/auth/register", requireJSONContentType(), args.AuthHandler.Register)
		api.POST("/auth/login", requireJSONContentType(), args.AuthHandler.Login)

		// 需登录：其余全部
		secure := api.Group("")
		secure.Use(RequireAuth(args.Auth))

		secure.POST("/portfolio-imports/screenshot", requestSizeLimit(8<<20), args.PortfolioImportHandler.UploadScreenshot)
		secure.Use(requestSizeLimit(1 << 20))

		secure.GET("/auth/me", args.AuthHandler.Me)
		secure.POST("/auth/logout", args.AuthHandler.Logout)
		secure.POST("/auth/change-password", requireJSONContentType(), args.AuthHandler.ChangePassword)

		secure.GET("/assets/quote", handler.GetQuote)
		secure.GET("/fund/info", handler.GetQuote)
		secure.POST("/portfolio/analyze", requireJSONContentType(), handler.AnalyzePortfolio)
		secure.POST("/analyze", requireJSONContentType(), handler.AnalyzePortfolio)
		secure.GET("/settings", settings.Get)
		secure.PUT("/settings", requireJSONContentType(), settings.Put)
		// …（把原 api.* 的其余业务路由全部改为 secure.*，逐行迁移，保持路径与 handler 不变）…
	}
```

> 注意：`requestSizeLimit(1<<20)` 用 `secure.Use(...)` 只对其后注册的 `secure` 路由生效；screenshot 路由在它之前单独注册 8MB 限制，顺序与原文件保持一致。

- [ ] **Step 3: 更新所有现有 handler 测试以带鉴权**

对每个现有 `handlers_*_test.go` 中构造 `NewRouter(RouterArgs{...})` 的地方，补 `Auth: newTestAuth("u-test", "admin")` 与 `AuthHandler: NewAuthHandler(newTestAuth("u-test","admin"))`；并给所有 `httptest.NewRequest(...)` 加 `req.Header.Set("Authorization", "Bearer "+testToken)`。建议在每个测试文件内加一个本地 `do(req)` 包装或直接在请求构造后 set 头。受影响文件（来自现状）：`handlers_settings_test.go`、`handlers_portfolio_test.go`、`handlers_recommendation_test.go`、`handlers_report_test.go`、`handlers_schedule_test.go`、`handlers_performance_test.go`、`handlers_alert_test.go`、`handlers_task_test.go`、`handlers_watchlist_test.go`、`handlers_portfolio_import_test.go`、`router_test.go`。

> `handlers_auth_test.go` 已自带 `Auth`/`AuthHandler`，无需改。

- [ ] **Step 4: 给 router 加"未登录 401"用例**

在 `router_test.go` 追加：

```go
func TestSecureRouteRejectsNoToken(t *testing.T) {
	r := NewRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		Auth:             newTestAuth("u-test", "user"),
		AuthHandler:      NewAuthHandler(newTestAuth("u-test", "user")),
		AllowedOrigins:   []string{"*"},
	})
	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}
}
```

- [ ] **Step 5: 运行 http 包测试，全绿**

Run: `cd backend && go test ./internal/interfaces/http/ 2>&1 | tail -5`
Expected: PASS（所有现有 handler 测试已带 token；新增 401 用例通过）。

- [ ] **Step 6: 提交**

```bash
cd backend && git add internal/interfaces/http/
git commit -m "feat(http): enforce RequireAuth on all business routes + test auth helper"
```

---

## Task 2: Portfolio 纵切

**Files:**
- Modify: `internal/infrastructure/repository/portfolio_repo.go`
- Modify: `internal/application/portfolio_management_service.go`
- Modify: `internal/interfaces/http/handlers_portfolio.go`
- Modify: 对应 `_test.go`

- [ ] **Step 1: repo 加 userID（写失败测试先）**

在 `portfolio_repo_test.go` 增加隔离用例：

```go
func TestPortfolioRepository_UserIsolation(t *testing.T) {
	repo := newPortfolioRepoForTest(t)
	ctx := context.Background()
	idA, _ := repo.Create(ctx, "userA", domain.Portfolio{Name: "A", RiskProfile: domain.RiskProfileBalanced})
	if _, err := repo.Get(ctx, "userB", idA); err != ErrNotFound {
		t.Fatalf("user B should not read A's portfolio, got %v", err)
	}
	listB, _ := repo.List(ctx, "userB")
	if len(listB) != 0 {
		t.Fatalf("user B list should be empty, got %d", len(listB))
	}
	if err := repo.Delete(ctx, "userB", idA); err != ErrNotFound {
		t.Fatalf("user B delete A should be ErrNotFound, got %v", err)
	}
}
```

并把现有 `portfolio_repo_test.go` 里所有 `repo.Create/Get/List/Update/Delete` 调用补上 userID 参数（用例内统一用 `"u1"`）。

- [ ] **Step 2: 运行，确认失败**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run TestPortfolioRepository 2>&1 | tail -5`
Expected: 编译失败（方法签名不匹配）。

- [ ] **Step 3: 改 repo 实现**

`portfolio_repo.go`：
- `Create(ctx context.Context, userID string, p domain.Portfolio) (string, error)`：INSERT 加 `user_id` 列与值。
  ```go
  `INSERT INTO portfolio (id, user_id, name, description, cash_amount, risk_profile, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
  id, userID, p.Name, p.Description, p.CashAmount, string(p.RiskProfile.Normalized()), now, now,
  ```
- `Get(ctx, userID, id)`：`... FROM portfolio WHERE id = ? AND user_id = ?`，参数 `id, userID`。
- `List(ctx, userID)`：`... FROM portfolio WHERE user_id = ? ORDER BY created_at DESC`，参数 `userID`。
- `Update(ctx, userID, p)`：`UPDATE portfolio SET ... WHERE id = ? AND user_id = ?`，参数末尾 `p.ID, userID`；`RowsAffected==0 → ErrNotFound`（保留原逻辑）。
- `Delete(ctx, userID, id)`：`DELETE FROM portfolio WHERE id = ? AND user_id = ?`，参数 `id, userID`。
- 同步更新 application 包 `PortfolioRepo` 接口（在 `portfolio_management_service.go`）、`portfolio_management_service.go` 的 5 个方法、`AnalysisOrchestrator`/`RecommendationService`/`ReportService`/`DashboardService`/`AlertService` 里对 `PortfolioRepo` 的接口定义与调用（这些服务也引用 portfolio repo —— 见 Task 11 与各自纵切；本步先让 repo + management service + 其接口编译通过，其余调用点在各自 Task 修）。

> 由于多个服务各自定义了 `PortfolioRepo` 接口并调用 `Get/List`，改 repo 签名会波及它们。本步连带把这些接口定义与调用点都加上 userID（编译器会逐个报错指引）。`AnalysisOrchestrator` 里加载 portfolio 用的是分析所属用户（见 Task 11 的 userID 来源）。

- [ ] **Step 4: 改 service**

`portfolio_management_service.go`：5 个方法签名 `(ctx, userID, ...)`，下传 repo。`PortfolioRepo` 接口同步。

- [ ] **Step 5: 改 handler**

`handlers_portfolio.go`：`PortfolioManagementUseCase` 接口 5 个方法加 `userID`；各 handler 体首行 `uid := currentUserID(c)` 并传入。`List/Create/Get/Update/Delete` 都改。`Analyze`/`ListRuns`/`GetRun`/`DeleteRun` 走 analysis 接口（Task 4 处理）。

- [ ] **Step 6: 更新 handler 测试**（fake use-case 接口加 userID；断言传入的 uid == "u-test"）。

- [ ] **Step 7: 跑 repo+application+http 包，全绿**

Run: `cd backend && go build ./... && go test ./internal/infrastructure/repository/ ./internal/application/ ./internal/interfaces/http/ 2>&1 | tail -8`
Expected: PASS。

- [ ] **Step 8: 提交**

```bash
cd backend && git add -A && git commit -m "feat(scope): per-user portfolio (repo/service/handler)"
```

---

## Task 3: Watchlist 纵切

与 Task 2 同构。

**Files:** `watchlist_repo.go`、`watchlist_service.go`（含 `WatchlistRepo` 接口）、`handlers_watchlist.go`（含 `WatchlistUseCase` 接口）、对应测试。

- [ ] **Step 1: 写隔离测试**（仿 Task 2 Step 1，针对 watchlist）：

```go
func TestWatchlistRepository_UserIsolation(t *testing.T) {
	repo := newWatchlistRepoForTest(t)
	ctx := context.Background()
	idA, _ := repo.Create(ctx, "userA", domain.Watchlist{Name: "A"})
	if _, err := repo.Get(ctx, "userB", idA); err != ErrNotFound {
		t.Fatalf("user B should not read A's watchlist, got %v", err)
	}
	if l, _ := repo.List(ctx, "userB"); len(l) != 0 {
		t.Fatalf("user B list should be empty, got %d", len(l))
	}
}
```

并给现有 watchlist repo 测试补 userID。

- [ ] **Step 2: 运行确认失败**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run TestWatchlistRepository 2>&1 | tail -5`
Expected: 编译失败。

- [ ] **Step 3: 改 repo**：
- `Create(ctx, userID, w)`：`INSERT INTO watchlist (id, user_id, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`。
- `Get(ctx, userID, id)`：`WHERE id = ? AND user_id = ?`。
- `List(ctx, userID)`：`WHERE user_id = ? ORDER BY created_at DESC`。
- `Update(ctx, userID, w)`：`UPDATE watchlist SET name=?, updated_at=? WHERE id=? AND user_id=?`；0 行 → `ErrNotFound`。
- `Delete(ctx, userID, id)`：`WHERE id=? AND user_id=?`。

- [ ] **Step 4: 改 service**：`watchlist_service.go` 5 方法 + `WatchlistRepo` 接口加 userID。

- [ ] **Step 5: 改 handler**：`handlers_watchlist.go` + `WatchlistUseCase` 接口加 userID，体内 `uid := currentUserID(c)`。

- [ ] **Step 6: 更新测试**（含隔离断言）。

- [ ] **Step 7: 跑包，全绿**

Run: `cd backend && go build ./... && go test ./internal/infrastructure/repository/ ./internal/application/ ./internal/interfaces/http/ 2>&1 | tail -6`
Expected: PASS。

- [ ] **Step 8: 提交**

```bash
cd backend && git add -A && git commit -m "feat(scope): per-user watchlist (repo/service/handler)"
```

---

## Task 4: Analysis run（历史）纵切

`analysis_run` 表已有 `user_id`。改 repo 读写、orchestrator 落库带 userID、handler 历史读取带 userID。

**Files:** `analysis_run_repo.go`、`analysis_orchestrator.go`、`handlers_portfolio.go`(ListRuns/GetRun/DeleteRun 经 `AnalysisHistoryReader`)、`performance_service.go`(读 ListCompletedHoldings)、测试。

- [ ] **Step 1: 写隔离测试**（`analysis_run_repo_test.go`）：创建两个用户的 run，断言 `Get(userB, idA)==ErrNotFound`、`ListByPortfolio(userB, pid)` 为空。给现有测试补 userID。

- [ ] **Step 2: 运行确认失败。**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run 'TestAnalysisRun' 2>&1 | tail -5`

- [ ] **Step 3: 改 repo**：
- `Create(ctx, userID, portfolioID, trigger)` / `CreateQuick(ctx, userID, trigger)`：INSERT 落 `user_id`。
- `Complete`/`Fail`：仅按 id 更新即可（id 是主键，已隐含归属）；可加 `AND user_id = ?` 作纵深防御但需把 userID 传入 —— 为减小改动，`Complete/Fail` 保持按 id（runID 由本用户的 Create 产生，无越权风险）。
- `Get(ctx, userID, id)`：`WHERE id = ? AND user_id = ?` → 取不到 `ErrNotFound`。
- `ListByPortfolio(ctx, userID, portfolioID, limit)`：`WHERE portfolio_id = ? AND user_id = ?`。
- `Delete(ctx, userID, id)`：`WHERE id = ? AND user_id = ?`。
- `GetLatestCompleted(ctx, userID, portfolioID)`、`ListCompletedHoldings(ctx, userID, portfolioID, since)`：加 `AND user_id = ?`。

- [ ] **Step 4: 改 orchestrator**：`RunAndPersist(ctx, userID, portfolioID, trigger, onProgress...)`、`RunQuickAndPersist(ctx, userID, command, onProgress...)`；内部 `runs.Create/CreateQuick/Complete/Fail`、`portfolios.Get` 都带 userID。`AnalysisRunRepo`/`PortfolioRepo` 接口同步。

- [ ] **Step 5: 改 performance_service**：`Series(ctx, userID, portfolioID, rng)`、`MaxDrawdownPct(ctx, userID, portfolioID)`；`PerformanceSnapshotSource` 接口加 userID。

- [ ] **Step 6: 改 handler**：`handlers_portfolio.go` 的 `AnalysisUseCase`（RunAndPersist）、`AnalysisHistoryReader`（ListByPortfolio/Get/Delete）接口加 userID；`Analyze/ListRuns/GetRun/DeleteRun` 体内取 `uid` 下传。`handlers_performance.go` 的 `PerformanceUseCase.Series` 加 userID。

- [ ] **Step 7: 更新测试。**

- [ ] **Step 8: 跑包全绿 + 提交**

Run: `cd backend && go build ./... && go test ./internal/infrastructure/repository/ ./internal/application/ ./internal/interfaces/http/ 2>&1 | tail -6`
```bash
cd backend && git add -A && git commit -m "feat(scope): per-user analysis runs + performance"
```

---

## Task 5: Recommendation 纵切

**Files:** `recommendation_repo.go`、`recommendation_service.go`、`handlers_recommendation.go`、测试。

- [ ] **Step 1: 隔离测试**（创建两个用户的 run，断言 `Get(userB,idA)==ErrNotFound`、`ListByPortfolio(userB,pid)` 空）。补现有测试 userID。

- [ ] **Step 2: 运行确认失败。**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run 'TestRecommendation' 2>&1 | tail -5`

- [ ] **Step 3: 改 repo**：
- `Create(ctx, userID, portfolioID, trigger)`：INSERT 落 `user_id`。
- `Get(ctx, userID, id)`：列查询加 `AND user_id = ?` → `ErrNotFound`。
- `ListByPortfolio(ctx, userID, portfolioID, limit)`：`WHERE portfolio_id = ? AND user_id = ?`。
- `Complete/Fail`：按 id（同 analysis）。
- `MarkExecuted(ctx, userID, id, portfolio)`：portfolio 更新 `WHERE id=? AND user_id=?`；recommendation 更新按 id + status。

- [ ] **Step 4: 改 service**：`Generate(ctx, userID, args)`、`ListByPortfolio(ctx, userID, ...)`、`Get(ctx, userID, id)`、`Execute(ctx, userID, id)`；内部 `portfolios.Get`、`runs.*` 带 userID。`RecommendationRepo`/`PortfolioRepo` 接口同步。

- [ ] **Step 5: 改 handler**：`RecommendationUseCase` 4 方法加 userID；体内取 `uid`。

- [ ] **Step 6: 更新测试。**

- [ ] **Step 7: 跑包全绿 + 提交**

```bash
cd backend && go build ./... && go test ./internal/infrastructure/repository/ ./internal/application/ ./internal/interfaces/http/ 2>&1 | tail -6
git add -A && git commit -m "feat(scope): per-user recommendations"
```

---

## Task 6: Alert（+alert_event）纵切

**Files:** `alert_repo.go`、`alert_service.go`、`handlers_alert.go`、测试。

- [ ] **Step 1: 隔离测试**（创建 userA 的 rule，断言 `GetRule(userB,id)==ErrNotFound`、`ListRules(userB,"")` 空）。补现有测试 userID。

- [ ] **Step 2: 运行确认失败。**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run 'TestAlert' 2>&1 | tail -5`

- [ ] **Step 3: 改 repo**（`alert_rule` 与 `alert_event` 均已有 `user_id`）：
- `CreateRule(ctx, userID, rule)`：INSERT 落 `user_id`。
- `GetRule(ctx, userID, id)`：`WHERE id=? AND user_id=?`。
- `ListRules(ctx, userID)`：`WHERE user_id=?`。
- `ListRulesByPortfolio(ctx, userID, portfolioID)` / `ListEnabledByPortfolio(ctx, userID, portfolioID)`：加 `AND user_id=?`。
- `UpdateRule(ctx, userID, rule)` / `DeleteRule(ctx, userID, id)` / `MarkTriggered(ctx, userID, id, firedAt)`：`WHERE ... AND user_id=?`。
- `CreateEvent(ctx, userID, ev)`：INSERT 落 `user_id`。
- `ListEventsByPortfolio(ctx, userID, portfolioID, limit)`：加 `AND user_id=?`。

- [ ] **Step 4: 改 service**：`AlertServiceArgs.Alerts`(AlertRepo 接口) 全部加 userID；`CreateRule/GetRule/ListRules/UpdateRule/DeleteRule/ListEvents/TestRule/EvaluatePortfolio/RefreshAndEvaluate` 加 `userID`。`PortfolioRepo` 调用带 userID。
  - 关键：`RefreshAndEvaluate(ctx, userID, portfolioID)` 与 `EvaluatePortfolio(ctx, userID, portfolioID)` 的 userID 来自调度 job 的 `UserID`（见 Task 11）。

- [ ] **Step 5: 改 handler**：`AlertUseCase` 全部方法加 userID；体内取 `uid`。`List`/`ListEvents` 仍读 `c.Query("portfolio_id")` 作为附加过滤。

- [ ] **Step 6: 更新测试。**

- [ ] **Step 7: 跑包全绿 + 提交**

```bash
cd backend && go build ./... && go test ./internal/infrastructure/repository/ ./internal/application/ ./internal/interfaces/http/ 2>&1 | tail -6
git add -A && git commit -m "feat(scope): per-user alerts + events"
```

---

## Task 7: Notification 纵切

**Files:** `notification_repo.go`、`notification_service.go`、`handlers_notification.go`、测试。

- [ ] **Step 1: 隔离测试**（userA dispatch 一条，断言 `List(userB,...)` 空、`UnreadCount(userB)==0`）。补现有测试 userID。

- [ ] **Step 2: 运行确认失败。**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run 'TestNotification' 2>&1 | tail -5`

- [ ] **Step 3: 改 repo**（`notification` 已有 `user_id`）：
- `Create(ctx, userID, n)`：INSERT 落 `user_id`。
- `List(ctx, userID, unreadOnly, limit)`：`WHERE user_id=? [AND read_at IS NULL]`。
- `UnreadCount(ctx, userID)`：`WHERE user_id=? AND read_at IS NULL`。
- `MarkRead(ctx, userID, id)` / `MarkAllRead(ctx, userID)` / `Delete(ctx, userID, id)`：加 `AND user_id=?`。

- [ ] **Step 4: 改 service**：`NotificationStore` 接口加 userID；`Dispatch(ctx, userID, n, channels)`、`List(ctx, userID, ...)`、`UnreadCount(ctx, userID)`、`MarkRead(ctx, userID, id)`、`MarkAllRead(ctx, userID)`、`Delete(ctx, userID, id)`。
  - `Dispatch` 的 userID：来自任务所属用户（Task 11）或告警规则所属用户（Task 6 评估时 dispatch）。

- [ ] **Step 5: 改 handler**：`NotificationUseCase` 全部加 userID；体内取 `uid`。

- [ ] **Step 6: 更新测试。**

- [ ] **Step 7: 跑包全绿 + 提交**

```bash
cd backend && go build ./... && go test ./internal/infrastructure/repository/ ./internal/application/ ./internal/interfaces/http/ 2>&1 | tail -6
git add -A && git commit -m "feat(scope): per-user notifications"
```

---

## Task 8: Report（template+run）纵切

**Files:** `report_repo.go`、`report_service.go`、`handlers_report.go`、测试。

- [ ] **Step 1: 隔离测试**（userA 建模板，断言 `GetTemplate(userB,id)==ErrNotFound`、`ListTemplates(userB)` 空）。补现有测试 userID。

- [ ] **Step 2: 运行确认失败。**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run 'TestReport' 2>&1 | tail -5`

- [ ] **Step 3: 改 repo**（`report_template`、`report_run` 已有 `user_id`）：
- `CreateTemplate(ctx, userID, t)`、`GetTemplate(ctx, userID, id)`、`ListTemplates(ctx, userID)`、`UpdateTemplate(ctx, userID, t)`、`DeleteTemplate(ctx, userID, id)`：落/过滤 `user_id`。
- `CreateRun(ctx, userID, templateID, triggeredBy)`：INSERT 落 `user_id`。
- `GetRun(ctx, userID, id)`、`ListRunsByTemplate(ctx, userID, templateID, limit)`、`ListRecentRuns(ctx, userID, limit)`：加 `AND user_id=?`。
- `CompleteRun/FailRun`：按 id。

- [ ] **Step 4: 改 service**：`ReportServiceArgs.Reports`(ReportRepo 接口) + 各方法加 userID；`Render(ctx, userID, templateID, triggeredBy)`（内部建 run、读模板均带 userID）。`PortfolioRepo`/`LatestRunReader`/`AlertEventReader` 调用带 userID。

- [ ] **Step 5: 改 handler**：`ReportUseCase` 全部加 userID；体内取 `uid`。

- [ ] **Step 6: 更新测试。**

- [ ] **Step 7: 跑包全绿 + 提交**

```bash
cd backend && go build ./... && go test ./internal/infrastructure/repository/ ./internal/application/ ./internal/interfaces/http/ 2>&1 | tail -6
git add -A && git commit -m "feat(scope): per-user reports"
```

---

## Task 9: Dashboard 纵切

**Files:** `dashboard_service.go`、`handlers_dashboard.go`、测试。

- [ ] **Step 1: 改 service**：`GetOverview(ctx, userID)`；`DashboardServiceArgs` 各 reader 接口方法加 userID（`Portfolios.List`、`Runs.ListByPortfolio`、`Notifications.UnreadCount/List`、`Alerts.ListRules/ListEventsByPortfolio`、`Schedules.ListEnabled`、`Reports.ListRecentRuns`）。这些接口的实现（repo/service）已在前序 Task 加好 userID，此处对齐接口定义并下传。
  - `Schedules.ListEnabled(ctx, userID)`：调度仓储需支持按用户列出（见 Task 11 schedule repo userID）。

- [ ] **Step 2: 改 handler**：`DashboardUseCase.GetOverview(ctx, userID)`；体内取 `uid`。

- [ ] **Step 3: 更新测试**（dashboard service 测试的 fake reader 全部对齐新签名）。

- [ ] **Step 4: 跑包全绿 + 提交**

```bash
cd backend && go build ./... && go test ./internal/application/ ./internal/interfaces/http/ 2>&1 | tail -6
git add -A && git commit -m "feat(scope): per-user dashboard overview"
```

---

## Task 10: Schedule 纵切（CRUD 部分）

调度的 CRUD 按用户隔离；触发执行的"代表用户"在 Task 11。

**Files:** `internal/domain/schedule.go`、`schedule_repo.go`、`schedule_service.go`、`handlers_schedule.go`、测试。

- [ ] **Step 1: domain**：`ScheduledJob` 增加 `UserID string` 字段。

- [ ] **Step 2: repo**（`scheduled_job` 已有 `user_id`）：
- `Create(ctx, job)`：INSERT 落 `job.UserID`（或新增 userID 参数，二选一，建议把 UserID 放进 domain.ScheduledJob 由 service 赋值后整体传入）。
- `Get(ctx, userID, id)`、`List(ctx, userID)`、`Update(ctx, userID, job)`、`Delete(ctx, userID, id)`、`SetEnabled(ctx, userID, id, enabled)`：过滤 `user_id`。
- `ListEnabled(ctx)`（启动加载用，跨用户全量，**不**按 userID，因为 LoadAll 在无用户上下文的启动期运行）：SELECT 时把 `user_id` 一并读出填入 `ScheduledJob.UserID`。
- `ListEnabled(ctx, userID)`（dashboard 用，按用户）：另提供或在 service 层过滤。
  > 说明：repo 暴露两个读：`LoadAllEnabled(ctx) []ScheduledJob`（含 user_id，启动用）与 `ListEnabledByUser(ctx, userID)`（dashboard 用）。

- [ ] **Step 3: service**：`Create(ctx, userID, cmd)` 把 `userID` 写入 job；`Get/List/Update/Enable/Disable/Delete(ctx, userID, ...)` 过滤；`LoadAll(ctx)` 不变但执行时把 `job.UserID` 带进 handler（Task 11）。

- [ ] **Step 4: handler**：`ScheduleUseCase` 各方法加 userID；体内取 `uid`。

- [ ] **Step 5: 更新测试**（含隔离）。

- [ ] **Step 6: 跑包全绿 + 提交**

```bash
cd backend && go build ./... && go test ./internal/... 2>&1 | tail -8
git add -A && git commit -m "feat(scope): per-user schedules (CRUD)"
```

---

## Task 11: 后台任务"代表用户" + main.go 装配

把异步任务、调度执行、完成通知都接到正确的 userID，并修好 `main.go` 所有调用点。

**Files:** `internal/application/task/task.go`、`registry.go`、`handlers_task.go`、`main.go`、测试。

- [ ] **Step 1: task spec/view 加 UserID**：
- `task.Spec` 增加 `UserID string`；`QuickAnalysisSpec` 不变（user 放在 Spec 上）。
- `TaskView` 增加 `UserID string`，`toView` 填充。
- `Executors` 签名改为：
  ```go
  QuickAnalysis     func(ctx context.Context, userID string, spec QuickAnalysisSpec, onProgress func(domain.AnalysisProgress)) (string, error)
  PortfolioAnalysis func(ctx context.Context, userID, portfolioID string, onProgress func(domain.AnalysisProgress)) (string, error)
  Recommendation    func(ctx context.Context, userID, portfolioID string) (string, error)
  ```
- `registry.exec(...)` 把 `spec.UserID` 传给对应 executor。

- [ ] **Step 2: 改 enqueue handler**：`handlers_task.go` 的三个 Enqueue 体内 `spec.UserID = currentUserID(c)`。

- [ ] **Step 3: 改 main.go executor 闭包**：三个 executor 闭包签名带 `userID`，下传 `orchestrator.RunQuickAndPersist(ctx, userID, ...)` / `RunAndPersist(ctx, userID, portfolioID, ...)` / `recommendationService.Generate(ctx, userID, ...)`。`OnTerminal` 用 `v.UserID` 调 `notificationService.Dispatch(ctx, v.UserID, notif, []string{"inapp"})`。

- [ ] **Step 4: 改 main.go 调度 handler**：四个 `RegisterHandler` 闭包用 `job.UserID` 作 actor：`orchestrator.RunAndPersist(ctx, job.UserID, p.PortfolioID, domain.TriggeredByScheduled)`、`alertService.RefreshAndEvaluate(ctx, job.UserID, p.PortfolioID)`、`reportService.Render(ctx, job.UserID, p.TemplateID, "scheduled")`、`recommendationService.Generate(ctx, job.UserID, ...)`。

- [ ] **Step 5: 改 main.go 其余调用点**：portfolioMgmt/watchlist/alert/report/dashboard 等 handler 构造不变（userID 来自请求）；但任何在 main.go 直接调用 service 的非闭包处需对齐签名（编译器指引）。

- [ ] **Step 6: 更新 task/registry 测试**（executor fake 签名加 userID；断言 spec.UserID 透传）。

- [ ] **Step 7: 全量构建 + 测试 + vet**

Run: `cd backend && go build ./... && go vet ./... && go test ./... 2>&1 | tail -16`
Expected: 全绿。

- [ ] **Step 8: 手工冒烟（带 token 的隔离验证）**

启动服务（临时库、unset 代理），admin 登录拿 tokenA，注册 bob 拿 tokenB：
- `POST /api/portfolios`（tokenA）建组合 → `GET /api/portfolios`（tokenB）应为空数组；（tokenA）应能看到。
- `GET /api/portfolios/:idA`（tokenB）→ 404。

```bash
cd backend && rm -f /tmp/s.db*; go build -o /tmp/m . && DB_PATH=/tmp/s.db PORT=8099 ADMIN_PASSWORD=adminpass1 /tmp/m >/tmp/s.log 2>&1 &
SRV=$!; sleep 2; unset http_proxy https_proxy HTTP_PROXY HTTPS_PROXY; export no_proxy=localhost,127.0.0.1
TA=$(curl -s -X POST 127.0.0.1:8099/api/auth/login -H 'Content-Type: application/json' -d '{"username":"admin","password":"adminpass1"}' | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
TB=$(curl -s -X POST 127.0.0.1:8099/api/auth/register -H 'Content-Type: application/json' -d '{"username":"bob","password":"password123"}' | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
curl -s -X POST 127.0.0.1:8099/api/portfolios -H "Authorization: Bearer $TA" -H 'Content-Type: application/json' -d '{"name":"A","risk_profile":"balanced","holdings":[]}'
echo "--- bob list (expect []) ---"; curl -s 127.0.0.1:8099/api/portfolios -H "Authorization: Bearer $TB"
echo "--- admin list (expect 1) ---"; curl -s 127.0.0.1:8099/api/portfolios -H "Authorization: Bearer $TA"
kill $SRV; rm -f /tmp/s.db* /tmp/m
```
Expected: bob 看到 `[]`，admin 看到 1 个组合。

- [ ] **Step 9: 提交**

```bash
cd backend && git add -A && git commit -m "feat(scope): background tasks + scheduler act as owning user"
```

---

## 自检（对照 spec §5）

- §5.1 仓储统一归属（WHERE user_id + ErrNotFound）→ Task 2–10 ✅
- §5.2 service 加 userID（10 个服务）→ Task 2–11 ✅
- §5.3 handler 用 currentUserID 下传 → Task 2–10 ✅
- §5.4 后台代表用户（调度/告警/异步/通知）→ Task 6/10/11 ✅
- §5.5 设置拆分 → **Plan 2.5（本计划范围外，已在"范围与非范围"声明）**
- §5.6 行情缓存/行情接口保持全局（仍需登录）→ Task 1 把 quote/fund 路由放进 secure 但不分用户 ✅
- 现有路由强制鉴权 → Task 1 ✅
- 跨用户隔离测试（安全关键不变量）→ 每个纵切 Task 均含 ✅

**占位符扫描**：无 TBD/TODO；每步给出具体签名/SQL/命令。
**类型一致性**：`(ctx, userID string, ...)` 顺序全程一致；`currentUserID(c)`、`ErrNotFound`、各 `*UseCase`/`*Repo` 接口与实现签名逐一对应；`Executors`/`Spec.UserID`/`TaskView.UserID`/`ScheduledJob.UserID` 跨 Task 一致。

---

## 执行交接

Plan 2 完成后：**Plan 2.5**（设置拆分：迁移 010 重建 `app_setting`、设置服务作用域化、全局密钥 `RequireAdmin`、`source_config` 每用户）→ 再 **Plan 3**（前端）。
