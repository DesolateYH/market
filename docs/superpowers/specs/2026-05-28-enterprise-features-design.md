# PRD：AI 基金智能分析系统 → 企业级单用户工作台升级

> 本文同时是 **PRD** 和 **实施计划**。第一阶段开工时需要把本文复制到 `docs/superpowers/specs/2026-05-28-enterprise-features-design.md` 并提交，便于后续团队 review。

## Context

当前系统（`README.md`）是"单用户本地投资组合分析工作台"：前端输入持仓 + AI 配置，后端调 OpenAI 兼容 API 生成 Markdown 分析报告，**全程无状态、无持久化**。配置存浏览器 `localStorage`，后端不留任何痕迹。

用户希望把它升级成"完整的企业应用"，对标 Portfolio Performance / Invester / rotki / Ghostfolio / Plausible Analytics 等开源系统，引入：

1. **历史记录与回看** —— 每次分析自动存档，能审计任意一次的输入/输出
2. **历史/绩效分析** —— 总市值曲线、累计收益率、最大回撤、行业占比演变
3. **通知系统** —— 站内通知中心 + 邮件 + 浏览器桌面推送
4. **报表系统** —— Markdown / HTML / XLSX 模板化导出，可定时生成 + 邮件附件
5. **告警引擎** —— 价格阈值、涨跌幅、占比、回撤等规则触发通知
6. **后台调度** —— cron 驱动定时分析、告警检查、报表生成
7. **多组合 + 观察名单** —— 不再绑死单一组合，支持自选关注
8. **Dashboard 首页** —— 关键指标 + 最新动态卡片
9. **数据源缓存与管理** —— 行情快照入库，便于绩效重算和故障审计
10. **集中化设置中心** —— AI Key / TuShare / SMTP 等迁到后端 SQLite，调度可在用户不开浏览器时跑

**定位约束**（已与用户确认）：
- **单用户本地工作台**，不引入用户体系、鉴权、多租户、RBAC
- **本地持久化**用 SQLite（纯 Go 驱动 `modernc.org/sqlite`，无 CGO 依赖，跨平台）
- **后台调度**用 in-process `robfig/cron/v3`
- **通知渠道**：站内 + SMTP + 浏览器 Notification API（不上 IM 机器人）
- **PRD 范围**：10 项能力全覆盖，每项做到"可用"深度，PDF 等高级特性延后

---

## Goals / Non-Goals

### Goals
- 把无状态工具升级为"有记忆 + 主动通知"的企业级工作台
- 保持现有 DDD 分层和 `PortfolioService` 接口稳定（已有测试不破）
- 新能力按 7 个阶段独立交付，每期端到端可演示
- 单一可执行二进制 + 一个 SQLite 文件，部署体验不复杂化

### Non-Goals
- 多用户 / 团队协作 / 分享链接 / SSO / 审计日志
- 实时行情推送（WebSocket / 长连接）
- 回测引擎 / 因子分析 / 蒙特卡洛模拟
- 移动 App / IM 机器人 / SMS / IFTTT
- PDF 渲染（Phase 6 选做）
- 分布式部署 / 消息队列 / Kubernetes

---

## 架构演进

### 核心原则
1. **保持现有接口稳定**：`application.PortfolioService` 接口、`MarketDataProvider`/`AIAnalyzer`/`SourceCollector` 三个端口、`POST /api/portfolio/analyze` 路由继续可用
2. **新能力叠加而非改造**：所有新模块作为独立 package 加入，旧路径调用链不变
3. **OrchestrationService 模式**：HTTP/Cron 入口改调 `AnalysisOrchestrator.RunAndPersist()`，它内部先调 `PortfolioService.AnalyzePortfolio()`（纯净），再做"存历史 → 评估告警 → 派发通知"hook

### 目录结构（增量）

```
backend/internal/
├── domain/                        # 新增领域类型
│   ├── portfolio.go (现有)
│   ├── source.go (现有)
│   ├── watchlist.go (新)
│   ├── analysis_run.go (新)
│   ├── alert.go (新)
│   ├── notification.go (新)
│   ├── schedule.go (新)
│   ├── report.go (新)
│   └── settings.go (新)
├── application/
│   ├── portfolio_service.go (现有，不改)
│   ├── orchestrator.go (新：包装 PortfolioService)
│   ├── analysis_history_service.go (新)
│   ├── portfolio_management_service.go (新：CRUD)
│   ├── watchlist_service.go (新)
│   ├── alert_service.go (新)
│   ├── notification_service.go (新)
│   ├── schedule_service.go (新)
│   ├── report_service.go (新)
│   ├── performance_service.go (新)
│   ├── dashboard_service.go (新)
│   └── settings_service.go (新)
├── infrastructure/
│   ├── marketdata/ (现有，不改)
│   ├── ai/ (现有，不改)
│   ├── source/ (现有，不改)
│   ├── db/
│   │   ├── sqlite.go            # 连接 + 健康检查
│   │   ├── migrator.go          # 最简 migration runner
│   │   └── migrations/*.sql     # embed 进二进制
│   ├── repository/
│   │   ├── settings_repo.go
│   │   ├── portfolio_repo.go
│   │   ├── watchlist_repo.go
│   │   ├── analysis_run_repo.go
│   │   ├── market_cache_repo.go
│   │   ├── alert_repo.go
│   │   ├── notification_repo.go
│   │   ├── schedule_repo.go
│   │   └── report_repo.go
│   ├── scheduler/
│   │   ├── cron.go              # robfig/cron 包装
│   │   └── handlers.go          # 任务类型 dispatcher
│   ├── notifier/
│   │   ├── notifier.go          # interface
│   │   ├── inapp.go             # 写 notification 表
│   │   ├── smtp.go              # go-mail
│   │   └── browser_push.go      # webpush-go (VAPID)
│   ├── reportgen/
│   │   ├── renderer.go          # interface
│   │   ├── markdown.go
│   │   ├── html.go
│   │   └── xlsx.go              # excelize
│   └── alerteval/
│       ├── engine.go
│       └── conditions.go        # metric 实现
└── interfaces/http/
    ├── router.go (现有，扩展)
    ├── handlers.go (现有，保留)
    ├── handlers_settings.go (新)
    ├── handlers_portfolio.go (新)
    ├── handlers_watchlist.go (新)
    ├── handlers_analysis.go (新)
    ├── handlers_alert.go (新)
    ├── handlers_notification.go (新)
    ├── handlers_schedule.go (新)
    ├── handlers_report.go (新)
    ├── handlers_performance.go (新)
    └── handlers_dashboard.go (新)
```

### 依赖装配（main.go 演进）

```
1. 加载 ENV
2. 打开 SQLite (data/app.db)
3. 运行 migrations
4. 构造 repos
5. 构造 infra services (notifier dispatcher, cron, alerteval, reportgen)
6. 构造 application services (按依赖顺序)
   - SettingsService → 提供运行时配置（AI Key 等）
   - PortfolioService（现有）
   - AnalysisOrchestrator（包装上面 + repos + notifier + alerteval）
   - 其他 service
7. 构造 router
8. cron.Start() → 加载所有 enabled schedule 任务
9. http.Server.ListenAndServe
10. graceful shutdown: server + cron + db
```

---

## 数据模型（SQLite Schema）

### 关键表（简化 DDL）

```sql
-- 设置中心：AI Key / TuShare / SMTP / VAPID / 其他单值配置
CREATE TABLE app_setting (
  key TEXT PRIMARY KEY,
  value_json TEXT NOT NULL,
  updated_at INTEGER NOT NULL
);

-- 组合
CREATE TABLE portfolio (
  id TEXT PRIMARY KEY,         -- uuid
  name TEXT NOT NULL,
  description TEXT,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE TABLE portfolio_holding (
  portfolio_id TEXT NOT NULL REFERENCES portfolio(id) ON DELETE CASCADE,
  code TEXT NOT NULL,
  amount REAL NOT NULL,
  position INTEGER NOT NULL,    -- 排序
  PRIMARY KEY (portfolio_id, code)
);

-- 观察名单
CREATE TABLE watchlist (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE TABLE watchlist_item (
  watchlist_id TEXT NOT NULL REFERENCES watchlist(id) ON DELETE CASCADE,
  code TEXT NOT NULL,
  note TEXT,
  position INTEGER NOT NULL,
  PRIMARY KEY (watchlist_id, code)
);

-- 分析历史（核心审计表）
CREATE TABLE analysis_run (
  id TEXT PRIMARY KEY,
  portfolio_id TEXT NOT NULL REFERENCES portfolio(id) ON DELETE CASCADE,
  triggered_by TEXT NOT NULL,   -- 'manual' | 'scheduled' | 'alert_check'
  status TEXT NOT NULL,         -- 'running' | 'completed' | 'failed'
  started_at INTEGER NOT NULL,
  completed_at INTEGER,
  source_config_json TEXT NOT NULL,
  holdings_json TEXT NOT NULL,
  summary_json TEXT,
  report_md TEXT,
  warnings_json TEXT,
  source_results_json TEXT,
  data_sources_json TEXT,
  error_message TEXT
);
CREATE INDEX idx_analysis_run_portfolio_started ON analysis_run(portfolio_id, started_at DESC);

-- 行情快照（绩效图重算基础）
CREATE TABLE market_data_cache (
  code TEXT NOT NULL,
  observed_at INTEGER NOT NULL,
  source TEXT NOT NULL,
  quote_json TEXT NOT NULL,
  PRIMARY KEY (code, observed_at)
);
CREATE INDEX idx_market_cache_code_time ON market_data_cache(code, observed_at DESC);

-- 告警规则
CREATE TABLE alert_rule (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  enabled INTEGER NOT NULL DEFAULT 1,
  condition_json TEXT NOT NULL,   -- {metric, comparator, threshold, scope, window}
  channels_json TEXT NOT NULL,    -- ["inapp","smtp","browser_push"]
  cooldown_minutes INTEGER NOT NULL DEFAULT 60,
  last_evaluated_at INTEGER,
  last_triggered_at INTEGER,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE TABLE alert_event (
  id TEXT PRIMARY KEY,
  rule_id TEXT NOT NULL REFERENCES alert_rule(id) ON DELETE CASCADE,
  fired_at INTEGER NOT NULL,
  severity TEXT NOT NULL,         -- 'info' | 'warning' | 'critical'
  message TEXT NOT NULL,
  snapshot_json TEXT NOT NULL
);
CREATE INDEX idx_alert_event_rule_fired ON alert_event(rule_id, fired_at DESC);

-- 调度任务
CREATE TABLE scheduled_job (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  kind TEXT NOT NULL,             -- 'run_portfolio_analysis' | 'evaluate_alerts' | 'generate_report'
  cron_expr TEXT NOT NULL,
  payload_json TEXT NOT NULL,
  enabled INTEGER NOT NULL DEFAULT 1,
  last_run_at INTEGER,
  next_run_at INTEGER,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE TABLE job_run (
  id TEXT PRIMARY KEY,
  job_id TEXT NOT NULL REFERENCES scheduled_job(id) ON DELETE CASCADE,
  started_at INTEGER NOT NULL,
  completed_at INTEGER,
  status TEXT NOT NULL,
  log TEXT
);
CREATE INDEX idx_job_run_job_started ON job_run(job_id, started_at DESC);

-- 通知
CREATE TABLE notification (
  id TEXT PRIMARY KEY,
  kind TEXT NOT NULL,             -- 'alert' | 'analysis_completed' | 'report_ready' | 'system'
  severity TEXT NOT NULL,
  title TEXT NOT NULL,
  body_md TEXT NOT NULL,
  payload_json TEXT,
  read_at INTEGER,
  created_at INTEGER NOT NULL
);
CREATE INDEX idx_notification_created ON notification(created_at DESC);
CREATE INDEX idx_notification_unread ON notification(read_at) WHERE read_at IS NULL;

CREATE TABLE notification_channel_config (
  key TEXT PRIMARY KEY,           -- 'smtp' | 'browser_push'
  config_json TEXT NOT NULL,
  enabled INTEGER NOT NULL DEFAULT 0
);

-- 报表
CREATE TABLE report_template (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  sections_json TEXT NOT NULL,    -- ["portfolio_overview","ai_summary","performance","alerts","schedule_log"]
  output_format TEXT NOT NULL,    -- 'markdown' | 'html' | 'xlsx'
  scope_json TEXT NOT NULL,       -- {portfolio_ids:[...]}
  enabled INTEGER NOT NULL DEFAULT 1,
  email_recipients_json TEXT,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE TABLE report_run (
  id TEXT PRIMARY KEY,
  template_id TEXT NOT NULL REFERENCES report_template(id) ON DELETE CASCADE,
  triggered_by TEXT NOT NULL,
  generated_at INTEGER NOT NULL,
  status TEXT NOT NULL,
  file_path TEXT,
  summary_json TEXT,
  error_message TEXT
);

-- 迁移
CREATE TABLE schema_migration (
  version TEXT PRIMARY KEY,
  applied_at INTEGER NOT NULL
);
```

---

## HTTP API 概览

```
现有保留（不破坏）：
  GET  /api/health
  GET  /api/assets/quote?code=&tushare_token=
  POST /api/portfolio/analyze                  # 无持久化路径，保留

新增：

# 设置中心
GET    /api/settings                          # 返回所有非敏感 key（敏感 mask）
PUT    /api/settings                          # 批量更新
GET    /api/settings/channels                 # SMTP / browser_push 配置
PUT    /api/settings/channels/:key

# 组合
GET    /api/portfolios
POST   /api/portfolios
GET    /api/portfolios/:id
PUT    /api/portfolios/:id
DELETE /api/portfolios/:id

# 观察名单
GET    /api/watchlists
POST   /api/watchlists
GET    /api/watchlists/:id
PUT    /api/watchlists/:id
DELETE /api/watchlists/:id

# 分析（绑定到组合，会持久化）
POST   /api/portfolios/:id/analyze            # 触发，返回 run_id
GET    /api/portfolios/:id/runs?limit=&since= # 历史列表
GET    /api/analysis-runs/:id                 # 单次详情
DELETE /api/analysis-runs/:id

# 绩效
GET    /api/portfolios/:id/performance?range=7d|30d|90d|all
GET    /api/portfolios/:id/allocation-history

# 告警
GET    /api/alerts
POST   /api/alerts
GET    /api/alerts/:id
PUT    /api/alerts/:id
DELETE /api/alerts/:id
POST   /api/alerts/:id/test                   # 用最新数据试跑
GET    /api/alert-events?rule_id=&since=

# 通知
GET    /api/notifications?unread=&limit=
POST   /api/notifications/:id/read
POST   /api/notifications/mark-all-read
DELETE /api/notifications/:id
POST   /api/notifications/browser-push/subscribe   # VAPID 订阅
DELETE /api/notifications/browser-push/subscribe

# 调度
GET    /api/schedules
POST   /api/schedules
GET    /api/schedules/:id
PUT    /api/schedules/:id
DELETE /api/schedules/:id
POST   /api/schedules/:id/enable
POST   /api/schedules/:id/disable
GET    /api/schedules/:id/runs?limit=

# 报表
GET    /api/report-templates
POST   /api/report-templates
GET    /api/report-templates/:id
PUT    /api/report-templates/:id
DELETE /api/report-templates/:id
POST   /api/report-templates/:id/render       # 即时渲染（返回 run_id）
GET    /api/report-runs?limit=
GET    /api/report-runs/:id
GET    /api/report-runs/:id/download

# Dashboard
GET    /api/dashboard/overview
```

---

## 前端架构

### 新增依赖
- `react-router-dom@^6`
- `zustand@^4`
- `@tanstack/react-query@^5`
- `react-hook-form@^7` + `zod@^3` + `@hookform/resolvers`
- `date-fns@^3`
- **shadcn/ui**：按需复制组件源码到 `src/components/ui/`（已有工具链）
- 移除未用的 `@reduxjs/toolkit`、`lodash` 依赖（YAGNI 清理）

### 路由结构

```
/                              Dashboard 概览
/portfolios                    组合列表
/portfolios/new                新建组合
/portfolios/:id                组合详情（持仓 + 最新分析 + 绩效一瞥）
/portfolios/:id/edit           编辑
/portfolios/:id/analyze        分析工作台（沿用现有 UI 风格）
/portfolios/:id/history        历史列表
/portfolios/:id/runs/:runId    历史详情
/portfolios/:id/performance    绩效趋势图
/watchlists                    观察名单
/watchlists/:id                观察名单详情
/alerts                        告警规则列表
/alerts/new
/alerts/:id
/alert-events                  最近触发事件
/notifications                 通知中心
/schedules                     调度任务列表
/schedules/new
/schedules/:id
/reports                       报表模板列表
/reports/new
/reports/:id
/reports/runs                  已生成报表
/settings                      应用设置（AI / TuShare / SMTP / Browser Push）
```

### 布局
- 左侧固定 sidebar（导航 + 通知 bell）
- 右侧 main content
- 顶栏：当前位置 breadcrumb + 全局操作按钮

### 状态管理
- **Zustand**：UI 共享态（sidebar 折叠、模态框、当前 portfolio 上下文）
- **TanStack Query**：所有 API 数据（缓存、自动失效、loading/error 统一）
- **localStorage**：仅保留 UI 偏好（不再存敏感配置）

---

## 分期路线图

| Phase | 主题 | 预计 | 关键交付 |
|-------|------|------|---------|
| **0** | 地基：持久化 + 设置中心 | 2-3 天 | SQLite 接入、migration、AppSettings、前端基础设施（router/zustand/query/shadcn）、`/settings` 页面 |
| **1** | 组合 + 观察名单 + 分析历史 | 3-4 天 | 6 张核心表、Orchestrator、Portfolio/Watchlist CRUD、`/portfolios`、`/portfolios/:id/history` |
| **2** | 调度器 + 定时分析 | 2 天 | `robfig/cron/v3` 集成、`scheduled_job` 表、`run_portfolio_analysis` 任务类型、`/schedules` 页面 |
| **3** | 告警 + 通知 | 4-5 天 | 4 个告警 metric、3 个 notifier、bell 图标、`/alerts`、`/notifications` 页面、Service Worker |
| **4** | 绩效 + Dashboard | 3 天 | PerformanceService、DashboardService、`/`（首页 6 卡片）、`/portfolios/:id/performance` |
| **5** | 报表系统 | 3-4 天 | 3 个 renderer、`generate_report` 任务、邮件附件、`/reports` 页面 |
| **6** | 收尾打磨（可选） | 2 天 | PDF（chromedp）、数据源管理可视化、限流持久化、端到端冒烟脚本 |

**每期独立交付标准**：
1. 后端单测全绿，新增能力有黑盒测试覆盖
2. 前端测试全绿，新页面至少有 1 个 smoke test
3. `./start.sh` 启动后该期功能能手工冒烟验证
4. README 更新对应章节

---

## 各 Phase 详细交付与验收

### Phase 0：地基

**后端**：
- 新增依赖：`modernc.org/sqlite`、`jmoiron/sqlx`
- `backend/internal/infrastructure/db/sqlite.go`：`Open(path string) (*sqlx.DB, error)`，开 WAL、设置 busy_timeout
- `backend/internal/infrastructure/db/migrator.go`：扫描 `migrations/*.sql`（用 `embed.FS`），按文件名版本号顺序执行未执行迁移
- 第一个 migration：`001_init.sql` 含 `schema_migration` + `app_setting`
- `domain/settings.go`：`AppSettings` 类型 + `AIConfig` 等子结构（迁移自 `portfolio.go`）
- `repository/settings_repo.go`：`Get(key)` / `Set(key, value)` / `GetAll()`
- `application/settings_service.go`：业务层，敏感字段写时校验、读时 mask
- `interfaces/http/handlers_settings.go`：GET/PUT
- `main.go`：装配 DB、加载 settings、注入到 `PortfolioService`（运行时从 settings 取 AI Key 优先于 request body）

**前端**：
- 装 `react-router-dom`、`zustand`、`@tanstack/react-query`
- 初始化 `<QueryClientProvider>`、`<BrowserRouter>`
- 新增 `src/components/ui/`：复制 shadcn 的 button/input/card/dialog/form/label 等基础组件
- 新增 `src/layouts/AppLayout.tsx`：sidebar + main
- 新增 `/settings` 路由，把 ConfigPanel/SourceConfigPanel 改成从 `GET /api/settings` 读、`PUT /api/settings` 存
- 现有 `/` 路由保留为"快速分析"工作台（仍可独立工作，配置从后端拉）

**验收**：
- `data/app.db` 自动创建，`schema_migration` 有 1 条记录
- 重启后端配置仍在
- 现有所有测试通过；新增 `settings_repo_test.go`、`settings_service_test.go`、`handlers_settings_test.go`

---

### Phase 1：组合 + 观察名单 + 分析历史

**后端**：
- migration `002_portfolios_and_runs.sql`：portfolio / portfolio_holding / watchlist / watchlist_item / analysis_run / market_data_cache
- 6 个 repo + 4 个 service
- **AnalysisOrchestrator** 是核心新增：
  ```
  RunAndPersist(ctx, portfolioID, triggeredBy) (runID, error)
    1. 从 portfolio_repo 加载持仓
    2. 从 settings 取 AIConfig + SourceConfig
    3. 写 analysis_run (status=running)
    4. 调 portfolioService.AnalyzePortfolio()
    5. 写 market_data_cache (每个 quote)
    6. 更新 analysis_run (status=completed / failed)
    7. 返回 runID
  ```
- 现有 `POST /api/portfolio/analyze` 仍可用（无持久化路径，给 ad-hoc 用）
- 新路径 `POST /api/portfolios/:id/analyze` 走 Orchestrator
- 历史查询：`GET /api/portfolios/:id/runs` 分页、`GET /api/analysis-runs/:id` 完整内容

**前端**：
- AppLayout 加入 sidebar：Dashboard / 组合 / 观察名单 / 告警 / 调度 / 报表 / 设置
- `/portfolios` 列表（cards），`/portfolios/new` 表单（react-hook-form + zod）
- `/portfolios/:id` 详情：持仓表 + 最近 1 次分析摘要 + "立即分析"按钮
- `/portfolios/:id/analyze` 复用现有 ReportPanel/SummaryCard/SourceResultsPanel
- `/portfolios/:id/history` 列表（按时间倒序，每行：时间、status、warnings 数、行情/源数）
- `/portfolios/:id/runs/:runId` 详情完整展示

**验收**：
- 建 2 个组合、每个跑 2 次分析，历史列表能看到 4 条
- 观察名单加 3 个标的，列表能看到最新行情（实时拉，不入库）
- 现有 `/api/portfolio/analyze` 测试不破

---

### Phase 2：调度器 + 定时分析

**后端**：
- 新依赖：`github.com/robfig/cron/v3`
- migration `003_scheduler.sql`：scheduled_job / job_run
- `infrastructure/scheduler/cron.go`：`Manager` 封装 `cron.Cron`，支持 `RegisterHandler(kind, fn)`、`LoadAll()`、`AddJob(job)`、`RemoveJob(id)`、`Start()`、`Stop()`
- `infrastructure/scheduler/handlers.go`：注册 `run_portfolio_analysis`（调 Orchestrator）
- `application/schedule_service.go`：CRUD + 调用 Manager 同步
- `main.go`：构造 Manager → 注入到 schedule_service → 启动后 `LoadAll()`
- 每次 job 执行：写 job_run (running) → 调 handler → 更新 job_run

**前端**：
- `/schedules` 列表
- `/schedules/new` 表单：name、kind 选择（仅 portfolio_analysis）、payload（portfolio_id 下拉）、cron_expr（提供 4 个预设：每分钟/每小时/每日 16:00/每周一 9:00）
- `/schedules/:id` 详情 + 最近 10 次 job_run

**验收**：
- 冒烟：建一个 "每 1 分钟分析组合 A"，等 2 分钟，看到 analysis_run 自动新增 2 条、job_run 有 2 条 completed
- 关闭后端，cron 停；重启后任务自动恢复（从 enabled=1 加载）

---

### Phase 3：告警 + 通知

**后端**：
- migration `004_alerts_notifications.sql`：alert_rule / alert_event / notification / notification_channel_config
- 新依赖：`wneessen/go-mail`、`SherClockHolmes/webpush-go`
- `infrastructure/notifier/notifier.go`：
  ```go
  type Notifier interface {
      Channel() string
      Send(ctx context.Context, n domain.Notification) error
  }
  ```
- 3 个实现：`InApp`（写表）、`SMTP`（从 settings 读 SMTP 配置 + 发邮件）、`BrowserPush`（VAPID 推所有 subscriptions）
- `application/notification_service.go`：`Dispatch(ctx, n, channels []string)` 内部 fan-out 到对应 notifier
- `infrastructure/alerteval/engine.go`：`Evaluate(ctx, rule, ctx PortfolioContext) (*AlertEvent, error)`
- 4 个 metric 实现：
  - `price_pct_change`：scope=holding，比较"当前 vs 上一次 analysis_run 中的同 code 价格"
  - `price_absolute`：scope=holding，比较"当前价格 vs threshold"
  - `allocation_pct`：scope=portfolio，比较"某 holding 在最新 analysis_run 中的占比"
  - `days_drawdown`：scope=portfolio，比较"过去 N 天最大回撤"
- `AnalysisOrchestrator` hook：分析完成后 → 取该组合所有 enabled rule → 评估 → 触发的 event 写表 + dispatch notification
- 新调度任务类型 `evaluate_alerts`（独立触发，用于"不需要等分析"的告警）

**前端**：
- `/alerts` 列表、`/alerts/new`、`/alerts/:id`：表单（react-hook-form + zod schema 根据 metric 动态切换字段）
- `/alert-events` 时间线
- AppLayout 加 bell 图标 + 下拉（未读 + 最近 5 条），点击进 `/notifications`
- `/notifications` 完整列表，支持已读/全部已读
- `/settings` 加 SMTP 配置面板（HOST/PORT/USER/PASS/FROM）+ Browser Push 启用按钮（请求 Notification permission + 调订阅 API）
- Service Worker：`public/sw.js`，处理 push 事件、点击跳转

**验收**：
- 配 SMTP 凭据，建规则 "组合 A 价格跌幅 > 2%"，手工跑分析（设当前价格小于历史 -2%）能触发：站内通知列表 +1、邮件收到、浏览器桌面弹窗（如果授权）
- Cooldown 60min 内不再次触发
- 关掉某个 channel，其他 channel 仍工作

---

### Phase 4：绩效分析 + Dashboard

**后端**：
- `application/performance_service.go`：
  - `TotalValueSeries(portfolioID, range)`：从 `analysis_run.holdings_json` 序列计算总市值时间序列
  - `CumulativeReturn(portfolioID, range)`
  - `MaxDrawdown(portfolioID, range)`
  - `AllocationHistory(portfolioID, range)`
- `application/dashboard_service.go`：`GetOverview()` 聚合 6 个卡片所需数据
- 新 HTTP：performance / dashboard endpoints

**前端**：
- `/`：6 个卡片 grid
  1. 持仓总市值（所有组合汇总） + 今日变化
  2. 最近 7 天分析次数
  3. 未读通知数 + 最新 3 条
  4. 活跃告警规则数 + 最近触发 3 条
  5. 即将执行的调度任务（next 24h）
  6. 最近报表 3 条
- `/portfolios/:id/performance`：3 个图（总市值曲线、累计收益率、最大回撤）+ 1 个表（区间统计）
- `/portfolios/:id` 详情页加入"绩效一瞥"小图

**验收**：
- 跑过 10+ 次分析的组合在 performance 页能看到合理曲线
- Dashboard 首页所有卡片有内容、无加载错误

---

### Phase 5：报表系统

**后端**：
- 新依赖：`xuri/excelize/v2`
- migration `005_reports.sql`：report_template / report_run
- `infrastructure/reportgen/renderer.go`：
  ```go
  type Renderer interface {
      Format() string  // 'markdown' | 'html' | 'xlsx'
      Render(ctx, template, data ReportData) (filePath string, err error)
  }
  ```
- `ReportData` 聚合：组合元数据、最近 N 次 analysis_run、绩效指标、最近 alert_events、最近 job_runs
- 3 个 renderer 实现：`MarkdownRenderer`（拼字符串 + go template）、`HTMLRenderer`（带样式的 HTML，可浏览器打印 PDF）、`XLSXRenderer`（多 sheet：Holdings/Performance/Alerts）
- `application/report_service.go`：模板 CRUD + `Render(templateID, triggeredBy) (runID)`
- 新调度任务类型 `generate_report`，handler 调 `report_service.Render`，渲染完通过 SMTP 发附件（如果配了 `email_recipients`）

**前端**：
- `/reports` 模板列表
- `/reports/new`、`/reports/:id`：name、scope（portfolio 多选）、sections 复选、output_format 单选、schedule cron（可选）、email recipients
- `/reports/runs` 列表，每行带下载按钮（`GET /api/report-runs/:id/download`）

**验收**：
- 配模板"周报：组合 A，sections=portfolio_overview+ai_summary+performance，xlsx，每周一 9:00，发我邮箱"
- 调到次分钟触发冒烟，确认收到 xlsx 附件、文件内容三个 sheet
- 即时渲染（不走 cron）也工作

---

### Phase 6：收尾（可选）

- PDF：新依赖 `chromedp/chromedp`，渲染 HTML → PDF。需要本机有 Chrome/Chromium
- 数据源管理：基于 `analysis_run.source_results_json` 聚合每个源的近 30 天成功率、失败原因 top-N
- 限流持久化（可选；单用户其实没必要）
- 端到端冒烟脚本：`scripts/e2e.sh` 启动后端 → 用 curl 跑一遍主要流程

---

## 关键文件清单（要修改/新增）

**绝对不能改**（保护现有契约）：
- `backend/internal/domain/portfolio.go`（仅做兼容性扩展，不删字段）
- `backend/internal/application/portfolio_service.go`（接口稳定）
- `backend/internal/infrastructure/marketdata/provider.go`
- `backend/internal/infrastructure/ai/openai_analyzer.go`、`web_searcher.go`
- `backend/internal/infrastructure/source/collector.go`

**主要新增**：见上面目录结构

**前端要改**：
- `frontend/src/App.tsx` → 改成 `<RouterProvider>` 包裹
- `frontend/src/lib/config.ts` → 大部分逻辑迁到后端 settings，只保留 UI 偏好
- `frontend/package.json` → 加新依赖，移除 `@reduxjs/toolkit` + `lodash`

---

## 风险与缓解

| 风险 | 影响 | 缓解 |
|------|------|------|
| AI Key 落到 SQLite 后用户担心泄露 | 信任问题 | README 明确说明：本地 DB 文件 = 任何能读盘的进程都能读；建议加 OS 文件权限；后续可选 SQLCipher |
| modernc.org/sqlite 性能不如 CGO 版 | 单用户场景无感 | 实测；若必要可换 `mattn/go-sqlite3`（破坏跨平台简洁性，谨慎） |
| Web Push 在 Safari 上配置复杂 | 用户体验 | Phase 3 文档明确：Safari 需要从 PWA 上下文订阅；不行就降级到只用站内 + 邮件 |
| 告警高频触发 → 邮件轰炸 | 用户骚扰 | 强制 cooldown_minutes（默认 60），UI 显示"上次触发时间" |
| XLSX 报表生成内存峰值 | 资源问题 | 单用户、报表行数有限，excelize 流式 API 兜底 |
| Migration 失败回滚困难 | 升级风险 | 每个迁移用 transaction；写迁移时强制只做"加表/加列"，不做"删/改"破坏性操作；保留旧字段 |
| 现有 `POST /api/portfolio/analyze` 既是 ad-hoc 又是历史触发点 | 路由复杂 | 区分清楚：旧路径无持久化（兼容性保留），新路径 `POST /api/portfolios/:id/analyze` 走 Orchestrator |
| 前端从无路由到多路由 | 重构面 | Phase 0 集中迁移，把 App.tsx 改成 router shell；现有组件保持不动 |
| cron 任务在用户长时间不开机时漏跑 | 数据缺失 | 单用户本机工具的固有限制，README 说明；不上 catch-up 机制（YAGNI） |

---

## 验证方式

每个 Phase 的端到端验收已写在前面。整体验证：

1. **`./start.sh` 一键启动**：后端拉起 SQLite + migration + cron，前端起 Vite
2. **手工冒烟流程**：
   - 进 `/settings` 配 AI Key + SMTP
   - 进 `/portfolios/new` 建一个组合
   - 进 `/portfolios/:id/analyze` 手工跑一次分析
   - 进 `/portfolios/:id/history` 看到 1 条记录
   - 进 `/alerts/new` 配一条规则
   - 重跑分析，确认通知 / 邮件 / 浏览器推送都收到
   - 进 `/schedules/new` 配定时分析（每 5min 冒烟）
   - 等 10min 看 history 自动新增
   - 进 `/reports/new` 配报表，即时 render 下载
   - 进 `/`（Dashboard）看所有卡片有数据
3. **自动化测试**：
   - 后端：`cd backend && go test ./...`，新增 service / repo / orchestrator 都有单测
   - 前端：`cd frontend && npm run test`，新增 page 有 smoke test
4. **回归保护**：现有 6 个测试文件保持绿色

---

## 下一步（ExitPlanMode 之后）

1. 把本 PRD 复制到 `docs/superpowers/specs/2026-05-28-enterprise-features-design.md`（让 `docs/superpowers/specs/` 目录受 git 跟踪）
2. 用 superpowers:writing-plans 把 **Phase 0** 拆成可执行的实施计划（细到任务粒度）
3. 开 Phase 0 分支开始执行
4. Phase 0 完成、合并后再写 Phase 1 的实施计划

每个 Phase 都遵循：`writing-plans → executing-plans → verification-before-completion → commit-and-pr` 的标准节奏。

---

## 附录：用户决策回顾

- **产品定位**：升级版单用户工作台（非多用户、非完整企业）
- **后台调度**：引入 cron 调度器
- **通知渠道**：站内 + SMTP + 浏览器桌面推送（不上 IM 机器人）
- **PRD 范围**：完整包（1-10 全包、深度适中）
- **设计确认**：架构 / 数据模型 / 技术栈 / 路线图全部通过
