# 设计：组合持仓中文名

日期：2026-06-23
状态：已批准（方案 A：保存时静默回填 + 东方财富 suggest 代码反查中文名）

## 背景

组合持仓当前以 `code`（代码）为核心标识，详情页持仓表只展示「代码 / 金额」，编辑表单也只让用户填代码。代码（如 `005827`、`AAPL`、`600519`）对用户不直观。

用户希望：

- 持仓在展示时，除了代码，还要展示对应的**中文名**。
- 中文名**可以编辑**。
- 中文名**通过搜索（按代码反查）的方式自动获取**，且这个动作对用户**无感**——不手动点按钮，在**保存组合**或**应用推荐策略**时由后端静默回填。

确认过的关键决策：

- 交互方式：**A. 按代码反查**（不是按名称搜下拉框，也不要手动「获取名称」按钮）。
- 覆盖策略：**B. 空的填 + 代码变了重查**——名字为空时回填；某条持仓代码变化时重查覆盖；用户手动填的且代码没变的保留。
- 失败处理：**best-effort，失败不阻断保存**——查不到/超时就留空，保存照常成功；多条持仓并发查询 + 整体超时上限。
- 展示位置：详情页持仓表加「名称」列（代码 / 名称 / 金额）；编辑表单在「代码」后加可编辑「中文名」输入框。

## 关键事实（影响方案）

现有 `GET /api/assets/quote?code=` 走 `marketdata.Provider.Quote`，但**只有基金能拿到中文名**：

| 类型 | 路由 | 是否返回中文名 |
|---|---|---|
| 基金（6 位数字） | 天天基金 `fundgz` | ✅ 中文名（如「易方达蓝筹精选混合」） |
| A股（.SS/.SZ + token） | TuShare `daily` | ❌ 只返回收盘价/涨跌幅，无名字 |
| 美股/港股/无 token | Yahoo | ⚠️ 只返回 symbol（代码本身），非中文名 |

因此不能复用 quote 接口做名字来源。已验证**东方财富 suggest 接口**可对所有类型按代码反查中文名：

```
GET https://searchapi.eastmoney.com/api/suggest/get?input=<code>&type=14&token=D43BF722C8E33BDC906FB84D85E326E8&count=5
```

实测结果（取 `QuotationCodeTable.Data[0].Name`）：

- A股 `600519` → 贵州茅台
- 美股 `AAPL` → 苹果
- 基金 `005827` → 易方达蓝筹精选混合

精确代码查询时第一条即为目标，取 `Data[0].Name`。

## 目标

- 持仓数据模型（前后端 + SQLite）增加中文名字段，并持久化。
- 详情页和编辑表单展示中文名；表单中可编辑。
- 保存组合（创建/更新）时，对名字为空的持仓静默并发回填中文名，best-effort，失败不阻断保存。
- 应用推荐策略（执行调仓）时，新买入持仓带上中文名并兜底回填。
- 「代码变了重查」：前端在改代码时清空该行中文名，落到后端「填空的」逻辑自然重查。

## 非目标（YAGNI）

- 不做按名称搜索的候选下拉框（B 方案）。
- 不做手动「获取名称」按钮。
- 不改截图导入流程（导入持仓名字留空，保存时自动回填）。
- 不把中文名作为新的唯一键或参与去重（仍以 `code` 为持仓主键）。
- 中文名不参与分析/推荐的业务计算，仅作展示标识。

## 方案选择

### 方案 A（采用）：保存时后端静默回填 + 专用中文名解析器

- 新增基础设施层 `NameResolver`（调东方财富 suggest，代码 → 中文名），best-effort。
- 在 `PortfolioManagementService.Create/Update` 落库前，对名字为空的持仓并发回填。
- 推荐执行 `applyRecommendationActions` 里新买入持仓写入 `action.Name`，执行后再过一遍同一回填 helper 兜底。
- 「代码变了重查」由前端在改代码时清空名字实现，后端只需「填空的」单一逻辑。

优点：单一数据源、覆盖所有保存路径（含推荐执行、其他 API 调用方）、天然无感、与现有 DDD 分层一致、后端逻辑最简（只有「填空的」一条）。
缺点：保存路径会有网络查询带来的延迟——用并发 + 整体超时 + 仅查空名字三重手段控制。

### 方案 B（不采用）：前端提交前回填

前端在提交时对空名字调接口回填后再 POST。
缺点：只覆盖表单路径（推荐执行、其他调用方仍要后端做），逻辑重复；不够无感。

### 方案 C（不采用）：读取时惰性回填

GET 组合时按代码补名字。
缺点：每次读取都查、重复且慢，名字不稳定、无法真正编辑保存。

## 详细设计

### 1. 数据模型与持久化

- `internal/domain/portfolio.go` 的 `Holding` 增加 `Name string \`json:"name,omitempty"\``。
  - `NormalizeHolding` 对 `Name` 做 `TrimSpace`；空名合法（保存时回填）。
- 新建迁移 `internal/infrastructure/db/migrations/007_holding_name.sql`：
  - `ALTER TABLE portfolio_holding ADD COLUMN name TEXT NOT NULL DEFAULT '';`
- `internal/infrastructure/repository/portfolio_repo.go`：
  - `Create` / `Update` 的 holding 插入语句带上 `name` 列。
  - `holdingsFor` 的 SELECT 带上 `name`，扫描进 `Holding.Name`。
- 前端 `frontend/src/lib/portfolio-api.ts` 的 `HoldingInput` 增加 `name?: string`。

### 2. 中文名解析器（基础设施层）

- 新增 `internal/infrastructure/marketdata/name_resolver.go`：
  - 类型 `NameResolver`，构造 `NewNameResolver(timeout)`，内部用 resty client（参照 `fund_searcher.go` 的风格）。
  - 方法 `ResolveName(ctx, code string) (string, error)`：请求 suggest 接口，解析 `QuotationCodeTable.Data[0].Name`，去空白返回；无数据返回空字符串（非错误）。
  - 仅负责单个代码 → 名字；并发与超时由调用方（service）控制。

### 3. 保存时回填（应用层）

- 在 `application` 包定义解析器接口（service 依赖接口而非具体实现，便于测试）：
  ```go
  type HoldingNameResolver interface {
      ResolveName(ctx context.Context, code string) (string, error)
  }
  ```
- `PortfolioManagementService` 增加可选字段 `nameResolver HoldingNameResolver`（nil-safe）。构造函数新增带 resolver 的入口（或可变参数 / 单独 setter，保持现有 `NewPortfolioManagementService` 兼容测试）。
- 新增 helper（service 内）：`fillMissingNames(ctx, holdings []domain.Holding) []domain.Holding`：
  - resolver 为 nil 直接返回原值。
  - 收集 `Name == ""` 的持仓，**并发**调用 `ResolveName`，给整体设置超时 context（约 5s）。
  - 查到非空名字就填入对应持仓；查不到/超时/报错则该条名字保持为空。
  - 绝不返回错误（best-effort）。
- 在 `Create` 与 `Update` 中，`validateHoldings` 之后、`repo.Create/Update` 之前调用 `fillMissingNames`。

### 4. 应用推荐策略时回填

- `internal/application/recommendation_service.go`：
  - `applyRecommendationActions`：新买入（`holding.Code == ""` 分支）创建新持仓时写入 `Name: action.Name`；已存在持仓保留其 `Name`。
  - `Execute` 在拿到 `updated` 后、`MarkExecuted` 之前，对 `updated.Holdings` 调用同一「填空的」回填逻辑兜底（处理 `action.Name` 为空的情况）。复用 service 的 resolver；若 `RecommendationService` 当前没有 resolver，则注入同一个 `HoldingNameResolver`（nil-safe）。

### 5. 前端展示与编辑

- `frontend/src/pages/PortfolioDetailPage.tsx`：
  - `HoldingsTab` 的 holdings 类型改为 `{ code: string; name?: string; amount: number }`。
  - 表头改为 代码 / 名称 / 金额；名称为空显示「—」。
- `frontend/src/pages/PortfolioFormPage.tsx`：
  - `HoldingDraft` 增加 `name: string`；`emptyHoldingDraft`、`toHoldingDrafts` 带上 name。
  - 持仓行 grid 由 6 格扩为 7 格，在「代码」后插入「中文名」`Input`。
  - **改代码时清空该行名字**：`onChange` 代码输入时 `updateHolding(idx, { code: e.target.value, name: '' })`（实现「代码变了重查」）。
  - 提交（mutation）时把 `name`（trim 后，可为空）放进 `HoldingInput`。
  - `applyImportedHoldings` 合并时 name 留空（保存时回填）。

## 错误处理

- 解析器网络失败/超时/无数据：返回空名字，不报错。
- 回填 helper 整体不返回错误，保存流程不受影响。
- 代码非法等已有校验照常在 `NormalizeHolding` 阶段拦截，与名字无关。

## 测试计划

- 后端 repo：写入带 name 的持仓后读回，name 往返正确；旧数据（无 name）读出为空字符串。
- 后端 management service：
  - fake resolver 下，空名字被回填、非空名字被保留。
  - resolver 返回错误/超时时不阻断保存，名字留空。
  - resolver 为 nil 时正常保存。
- 后端 recommendation：执行后新买入持仓带 `action.Name`；`action.Name` 为空时走兜底回填。
- 解析器单测：mock HTTP body，验证取 `Data[0].Name` 与去空白；无数据返回空。
- 前端：表单改代码清空名字、提交带 name；详情页空名显示「—」（按现有前端测试模式补充）。

## 影响范围

- 后端：`domain/portfolio.go`、新迁移 `007_*.sql`、`repository/portfolio_repo.go`、新 `marketdata/name_resolver.go`、`application/portfolio_management_service.go`、`application/recommendation_service.go`、`main.go`（装配 resolver）。
- 前端：`lib/portfolio-api.ts`、`pages/PortfolioDetailPage.tsx`、`pages/PortfolioFormPage.tsx`。
- 兼容性：迁移用默认空串，旧数据无需回填即可工作；前端 name 全程可选。
