# 异步任务中心设计（AI 请求后台化 + 右下角任务管理器）

日期：2026-06-22
状态：已批准（方案 A：独立 task 层 + 全局 SSE + 纯内存注册表）

## 问题

当前所有 AI 操作都**绑在 HTTP 请求上同步执行**：前端开一个 `fetch` SSE 长连接，等后端跑完三个阶段（行情 → 资讯 → AI 生成）后随连接返回结果。一旦用户离开页面或刷新，`c.Request.Context()` 被取消，**任务立即中断**。用户被迫停在分析页等待，无法同时做别的事，也无法并行发起多个分析。

目标：点击「智能分析」及其他 AI 操作后，请求变为**异步后台任务**，前端立刻自由；右下角常驻一个**任务管理器**，实时展示当前任务的状态/进度，支持取消、重试、清除，完成时通知。

## 范围

改为异步后台任务的操作（三类）：

| 操作 | 端点（现状） | 结果落点 |
|---|---|---|
| 快速分析 | `POST /api/portfolio/analyze`（一次性，不持久化） | 本设计新增：存为**空组合** `analysis_run` |
| 组合分析 | `POST /api/portfolios/:id/analyze`（持久化） | `analysis_run` |
| 调仓建议 | `POST /api/portfolios/:id/recommendations` | `recommendation_run` |

**不改异步**：截图导入（`POST /api/portfolio-imports/screenshot`）——它返回需当场确认的草稿，是交互式流程，做成后台任务会让交互变绕。保持同步。

## 关键决策（已确认）

1. **状态传输**：全局 SSE 流（`GET /api/tasks/stream`），保留逐阶段实时进度感。GET 端点可用浏览器原生 `EventSource`，自带自动重连。
2. **任务注册表**：纯内存，不落库、不做后端重启续跑。结果本身已持久化（run 记录），重启只丢「在途任务」这层 UI 状态。
3. **并发**：限并发队列，worker 池上限 2，超出进入 `queued`。
4. **任务动作**：取消（运行中/排队中）、重试（失败）、清除（已结束）、完成通知。
5. **快速分析结果**：存为 `portfolio_id` 为空的 `analysis_run`，复用现有分析详情页查看。
6. **旧 `/stream` 端点**：删除（被全局任务流取代），连同前端 `analyze-stream.ts` 及相关测试一并清理。纯同步 JSON 端点保留作兼容/测试基线。
7. **前端任务状态存储**：React Context Provider（`TaskCenterProvider`），照搬现有 `theme-provider` 模式。不引入 RTK（项目内 `@reduxjs/toolkit` 为未使用的死依赖，本设计不顺手处理它）。
8. **通知**：任务成功与失败都写一条站内通知（复用 Phase 3 通知中心）+ 一个 live toast（`sonner`）。

## 数据流

```
点击分析/建议
  → POST .../async ──(202)──> { task_id }      前端立刻自由
  → worker 取任务，跑现有服务（独立可取消 ctx，非请求 ctx）
  → 每次进度/状态变化 publish 到广播器
  → GET /api/tasks/stream（全局 SSE）推送给前端 TaskCenterProvider
  → 右下角任务管理器实时更新
  → 完成/失败：站内通知 + toast
  → 点任务卡 → 跳到对应 run 详情页
```

## 后端设计

### 1. 新包 `internal/application/task`

**Task（内存结构，不序列化 `cancel`）**

```go
type TaskType string
const (
    TaskQuickAnalysis     TaskType = "quick_analysis"
    TaskPortfolioAnalysis TaskType = "portfolio_analysis"
    TaskRecommendation    TaskType = "recommendation"
)

type TaskStatus string
const (
    StatusQueued    TaskStatus = "queued"
    StatusRunning   TaskStatus = "running"
    StatusSucceeded TaskStatus = "succeeded"
    StatusFailed    TaskStatus = "failed"
    StatusCanceled  TaskStatus = "canceled"
)

type Task struct {
    ID          string
    Type        TaskType
    Label       string                  // 如「组合分析 · 我的港股」
    Status      TaskStatus
    Progress    *domain.AnalysisProgress // 分析类有阶段进度；建议类暂为 nil
    ResultRunID string                   // 成功后指向 analysis_run / recommendation_run id
    Error       string
    CreatedAt   int64
    StartedAt   int64
    FinishedAt  int64
    Spec        TaskSpec                 // 原始触发参数，供重试
    cancel      context.CancelFunc       // 不序列化
}
```

`TaskSpec` 按类型保存重试所需参数：快速分析存持仓+配置；组合分析存 `portfolioID`；建议存 `portfolioID` + 现金/风险档位。

**Registry**

- `map[string]*Task` + `sync.Mutex`。
- 方法：`Enqueue(spec) (taskID string)`、`Cancel(id)`、`Retry(id) (newID string)`、`Clear(id)`、`ClearFinished()`、`Snapshot() []TaskView`、`Subscribe() (<-chan TaskView, unsubscribe func())`。
- `TaskView` 是 `Task` 的可序列化投影（不含 `cancel`），用于 SSE/快照。

**Worker 池**

- 带缓冲 job channel + 2 个常驻 worker goroutine。入队超过 2 个在跑的任务自然停在 channel，状态为 `queued`。
- 取出任务后：`ctx, cancel := context.WithCancel(context.Background())`（**不**用请求 ctx），cancel 存入 Task；置 `running`、`StartedAt`；发布更新。
- 执行对应 Executor，传入 `onProgress`（更新 `Task.Progress` 并发布）。
- 结束：成功置 `succeeded` + `ResultRunID`；`ctx.Err()==context.Canceled` 置 `canceled`；其余置 `failed` + `Error`。发布更新；写站内通知 + 触发 toast（toast 由前端收到终态事件时弹）。

**Broker（广播器）**

- 维护订阅者 channel 列表 + mutex。`publish(TaskView)` 向所有订阅者非阻塞扇出（满则丢弃该次中间态，终态保证送达可用「最后状态合并」策略：订阅者拿快照兜底）。
- SSE handler 调 `Subscribe()`，连接断开时 `unsubscribe()`。

**Executor（把现有服务包一层）**

- 组合分析 → `orchestrator.RunAndPersist(taskCtx, portfolioID, domain.TriggeredByManual, onProgress)` → `runID`。
- 快速分析 → 新增 `orchestrator.RunQuickAndPersist(taskCtx, holdings, aiConfig, sourceConfig, onProgress)`：跑 `AnalyzePortfolio` 后，以**空 `portfolio_id`** 持久化为 `analysis_run`，返回 `runID`。
- 调仓建议 → `recommendationService.Generate(taskCtx, portfolioID, params)` → `recRunID`。先只有 `running` 粗粒度状态（`Progress=nil`）；若该服务已有阶段事件可后续接入。

### 2. HTTP 端点

新增：

- `POST /api/portfolios/:id/analyze/async` → `202 { "task_id": "..." }`
- `POST /api/portfolio/analyze/async`（body 同 `/portfolio/analyze`）→ `202 { "task_id": "..." }`
- `POST /api/portfolios/:id/recommendations/async` → `202 { "task_id": "..." }`
- `GET /api/tasks` → `{ "tasks": [TaskView...] }`（首屏快照 / SSE 兜底）
- `GET /api/tasks/stream` → 全局 SSE，事件：
  ```
  event: task        // 单个任务状态变化（含 queued/running/progress/终态）
  data: {TaskView}

  event: snapshot     // 连接建立时一次性全量（可选，或前端单独 GET /api/tasks）
  data: {"tasks":[...]}
  ```
- `POST /api/tasks/:id/cancel` → `{TaskView}`（幂等：已结束则原样返回）
- `POST /api/tasks/:id/retry` → `202 { "task_id": "<新id>" }`（仅 `failed`/`canceled` 可重试）
- `DELETE /api/tasks/:id` → `204`（仅可清除已结束任务）
- `DELETE /api/tasks?status=finished` → `204`（批量清除已结束）

复用现有 `sseStream` 写帧逻辑（`handlers_stream.go`），但订阅源从「单请求内回调」改为「broker 订阅」。

**删除**：`POST /api/portfolio/analyze/stream`、`POST /api/portfolios/:id/analyze/stream` 两个路由及其 handler（`AnalyzePortfolioStream`、`AnalyzeStream`）。

### 3. 迁移 007：`analysis_run.portfolio_id` 改可空

现状：`portfolio_id TEXT NOT NULL REFERENCES portfolio(id) ON DELETE CASCADE`，且 `sqlite.go` 开启了 `foreign_keys(1)`，无法插入空串/NULL。

迁移 `007_nullable_run_portfolio.sql`（SQLite 12 步重建表）：

1. 关外键检查（`PRAGMA foreign_keys=OFF;`，迁移事务内）。
2. 建新表 `analysis_run_new`，`portfolio_id` 改为 `TEXT REFERENCES portfolio(id) ON DELETE CASCADE`（去掉 `NOT NULL`；NULL 外键在 SQLite 中豁免校验）。
3. `INSERT INTO analysis_run_new SELECT * FROM analysis_run;`
4. `DROP TABLE analysis_run; ALTER TABLE analysis_run_new RENAME TO analysis_run;`
5. 重建索引 `idx_analysis_run_portfolio_started`。
6. 复原外键检查。

repo 改动（`analysis_run_repo.go`）：

- 新增 `CreateQuick(ctx, trigger) (id, error)`，写入 `portfolio_id = NULL`。保留现有 `Create(ctx, portfolioID, trigger)` 不变，避免影响既有调用方。
- 读取路径用 `sql.NullString` / `COALESCE(portfolio_id,'')` 容错。
- `ListByPortfolio` 不变（按 `portfolio_id=?` 过滤，天然排除空组合 run）。
- `Get(id)` 不变（按 id 取，供任务卡跳转 `GET /api/analysis-runs/:id`）。

### 4. 装配（`main.go`）

- 构造 `task.Registry`（注入 orchestrator、recommendation service、notification service）。
- 进程退出时优雅停 worker（停止取新任务，可不等待在途——纯内存、与既有 graceful shutdown 一致）。
- 路由注入新 handler。

## 前端设计

### 1. `TaskCenterProvider`（照搬 `theme-provider` 模式）

- 文件：`src/components/task-center-provider.tsx` + `src/components/task-center-context.ts`。
- 挂载点：`AppLayout`（全局可见）。
- 行为：挂载时 `GET /api/tasks` 取快照 → `new EventSource('/api/tasks/stream')` 订阅 `task` 事件；`onerror` 由 `EventSource` 自动重连，`onopen` 重连后重新 `GET /api/tasks` 对齐。
- 状态：`useReducer` 持有 `Map<id, Task>`；收到 `task` 事件按 id upsert。
- 终态事件（succeeded/failed/canceled）→ 弹 `sonner` toast。
- 暴露 `useTasks()`：`{ tasks, enqueue*, cancel, retry, clear, clearFinished }`。

### 2. `lib/task-api.ts`

- `enqueuePortfolioAnalysis(id)`、`enqueueQuickAnalysis(req)`、`enqueueRecommendation(id, params)` → 返回 `{ task_id }`。
- `cancelTask(id)`、`retryTask(id)`、`clearTask(id)`、`clearFinishedTasks()`、`fetchTasks()`。

### 3. 任务管理器组件 `src/components/TaskCenter.tsx`

- 固定右下角（`position: fixed; bottom; right`），走现有 CSS 设计 token + 深色模式。
- **收起态**：小药丸，显示活动任务数 + 转圈图标；无活动任务时可隐藏或显示灰色入口。
- **展开态**：任务列表（新→旧），每行：
  - 类型 + 目标 Label、状态 chip（五态配色）、进度行（分析类显示阶段文案 + 行情 `current/total` 进度条；建议类显示「生成中」）。
  - 动作：取消（running/queued）、重试（failed/canceled）、清除（已结束）；整行点击 → 跳 `ResultRunID` 对应详情页。
  - 顶部「清除已完成」批量按钮。

### 4. 页面改造

- **QuickAnalyzePage**：点击不再阻塞；调 `enqueueQuickAnalysis` 拿 `task_id`，按 id 从 `useTasks()` 读该任务进度，内联复用现有阶段清单 UI；完成后用 `ResultRunID` 拉 run 渲染报告。用户可随时离开，右下角接管。
- **PortfolioAnalyzePage**：同上，完成后展示/跳转 run 详情。
- **RecommendationTab**：点「生成建议」→ `enqueueRecommendation`；显示 running；完成后刷新建议列表（React Query `invalidateQueries`）。

### 5. 删除

- `src/lib/analyze-stream.ts` 及 `analyze-stream.test.ts`。
- 页面中对 `analyzePortfolioStream` / `analyzePortfolioByIdStream` 的引用改为新的 enqueue 流程。

## 错误处理

- **取消**：cancel ctx → executor 返回 `context.Canceled`；分析类在途 run 用 `Fail(runID, "已取消")` 收尾，任务置 `canceled`（区别于 `failed`）。
- **失败**：任务 `failed` + error 文案；toast 报错（复用现有 `getApiErrorMessage` 风格）；写站内通知。
- **重试**：用 `Spec` 重新入队，生成新 task id（旧失败任务保留可清除）。
- **行情单点失败**：维持现状（不中断，warning 进结果）。
- **SSE 断线**：`EventSource` 自动重连，重连后重新拉快照对齐，避免漏掉断线期间的终态。
- **后端重启**：在途任务丢失（已确认接受）；已完成结果仍在 DB，可经历史/任务卡查看。

## 通知

- 任务进入终态（succeeded / failed / canceled）时：
  - 写一条站内通知（复用 Phase 3 `notification`），文案区分类型与结果，链接到对应 run。
  - 前端收到终态 SSE 事件弹 `sonner` toast。
- 注：成功也发站内通知（按用户确认）。

## 测试

**后端**

- `task.Registry`：入队、并发上限为 2（第 3 个停在 `queued`）、取消（running/queued）、重试、清除、快照。
- `Broker`：多订阅者扇出、取消订阅不泄漏。
- Executor 接线：mock orchestrator / recommendation service，断言状态流转与 `ResultRunID`。
- 迁移 007 + 空组合 run：`CreateQuick` 插入成功（外键开启下不报错）、`Get(id)` 可取、`ListByPortfolio` 不返回空组合 run。
- 端点：`/async` 返回 `task_id`；`/api/tasks/stream` 用 httptest 解析 SSE 帧序列；cancel/retry/clear 行为与状态码。

**前端（vitest）**

- `TaskCenterProvider` reducer：`task` 事件 upsert、终态触发 toast、重连重拉快照。
- SSE 事件解析。
- `TaskCenter` 五态渲染（queued/running/succeeded/failed/canceled）+ 动作按钮可见性。
- 三个页面的触发流程（enqueue → 显示进度 → 完成）。

## 不做（YAGNI）

- 任务注册表不落库；不做后端重启续跑。
- 截图导入不改异步。
- 不做任务优先级、重排、拖拽。
- 调仓建议暂不做细粒度阶段进度（只有 running）。
- 不处理未使用的 `@reduxjs/toolkit` 死依赖（不在本设计范围）。
- 不做浏览器桌面推送（Web Push）。
