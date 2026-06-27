# 基金发现（按行业推荐优秀基金）设计文档

- 日期：2026-06-27
- 状态：已通过设计评审，待写实现计划
- 作者：DesolateYH + Claude

## 1. 目标与背景

新增一个**独立的「基金发现 / Fund Discovery」**功能：用户从一份精选的行业列表中选择一个行业，系统据此构建真实的候选基金池、用东方财富实时数据补全，做透明的初步排名，再由该用户配置的 AI 精选出最优秀的若干只基金，给出推荐理由与风险提示。结果保存为一次「运行记录」（可回看），每只基金可一键加入自选列表。

### 与现有功能的关系（边界）

- 与现有的「组合调仓推荐引擎」（`recommendation_service.go`）**完全独立**：不需要组合、不需要现金/风险偏好、不做买卖金额计算。两者解决不同问题（再平衡 vs 发现）。
- **复用**：`marketdata.FundSearcher` + `marketdata.Provider`（候选与补全）、按用户配置的 `ai.AnalyzerDispatcher.GenerateText`（AI）、异步任务队列 `application/task`、自选列表（加入自选）、`repository.MarketCacheRepository`（缓存）。

### 非目标（YAGNI）

- 不做自由文本/任意主题输入（v1 仅精选行业列表）。
- 不做直接买入或写入组合。
- 不做定时/告警触发（仅手动触发；如需要可后续接入 schedule，复用任务类型）。
- 不做跨用户共享的“榜单”页面；结果按用户隔离。

## 2. 关键决策（来自设计问答）

1. **引擎方式**：混合式——真实候选池 + AI 精选（而非纯 AI 凭记忆推荐、也非纯数据排行）。
2. **行业输入**：精选固定列表（chips/下拉），每个行业绑定手工调校的关键词集合；新增行业 = 改配置。
3. **范围与动作**：独立页面 + “加入自选”（只读卡片 + 加自选按钮，不改组合）。
4. **运行方式**：异步任务 + 持久化运行记录（与组合分析/调仓建议一致，复用任务中心/SSE，抗慢 AI/ACP，历史可回看）。

## 3. 数据流（混合管线）

`Generate(ctx, userID, industryKey)` 顺序执行：

1. **解析行业** — 用 `industryKey` 在精选注册表中查到 `Industry{Key, Label, Keywords}`；未知 key → 校验错误。
2. **候选池** — 对每个关键词调用东方财富基金搜索（`marketdata` 新增「主题搜索」模式，见 §5.3），按基金代码去重，保留搜索相关度顺序。
3. **截断** — 候选池上限 `maxCandidates = 25`，控制下游补全成本。
4. **数据补全** — 对前 `enrichLimit = 15` 只并发（上限 `enrichConcurrency = 5`，尽力而为）调用 `Provider.Quote`，得到真实区间收益（近 1/3/6 月、1 年）、基金经理/星级、同类排名、规模、资产配置。补全失败或非基金的剔除。补全结果经 `MarketCacheRepository` 缓存（见 §7）。
5. **初步排名（“优秀”的口径）** — 对补全后的集合按一个**透明的综合评分** `score` 排序（见 §6），取前 `shortlistLimit = 12` 只作为 AI 候选名单。**不是**单纯按某一期收益排序。
6. **AI 精选** — `ai.IndustryFundStructurer`（仿 `RecommendationStructurer`）把名单 + 行业上下文发给用户 AI，严格 JSON 输出：AI **只能从给定名单里挑**（服务端代码白名单校验/剔除编造代码），排出 `finalPicks = 5..8` 只，每只 `reason` + `risk_note`，并给出整体 Markdown `report` + `warnings`，含标准免责声明。
7. **持久化** — 写入运行记录（status=completed）；失败则写 status=failed + error_message。任务 `ResultRun` = 运行 id。

> 上述数值（`maxCandidates/enrichLimit/...`）作为带名常量集中定义，便于调参。

## 4. 起始行业列表（v1，可配置）

定义在 `domain`（`Industries()` 注册表）。`Key` 为稳定标识（路由/存储用），`Label` 展示用，`Keywords` 为东方财富搜索词：

| Key | Label | Keywords |
|-----|-------|----------|
| `yiyao` | 医药医疗 | 医药, 医疗, 生物, 健康, 创新药 |
| `keji` | 科技/TMT | 科技, 信息, 计算机, 软件, 数字经济, 人工智能 |
| `bandaoti` | 半导体/芯片 | 半导体, 芯片, 集成电路 |
| `xinnengyuan` | 新能源 | 新能源, 光伏, 储能, 风电, 电池 |
| `qiche` | 智能/新能源汽车 | 新能源车, 智能汽车, 汽车 |
| `xiaofei` | 大消费 | 消费, 大消费, 品牌消费 |
| `baijiu` | 食品饮料/白酒 | 白酒, 食品, 饮料 |
| `jinrong` | 金融 | 金融, 银行, 证券, 非银 |
| `junkong` | 军工/国防 | 军工, 国防, 航天 |
| `zhizao` | 先进制造/高端装备 | 高端装备, 制造, 机械 |
| `hongli` | 红利/价值 | 红利, 价值, 央企 |
| `hulianwang` | 互联网/港股科技 | 互联网, 恒生科技, 港股 |

## 5. 后端组件

目录沿用 DDD：`domain` / `application` / `infrastructure/{marketdata,ai,repository,db}` / `interfaces/http`。

### 5.1 领域层 `domain/industry_fund.go`

```go
type Industry struct {
    Key      string   `json:"key"`
    Label    string   `json:"label"`
    Keywords []string `json:"-"` // 内部用，不必出给前端
}

func Industries() []Industry        // 精选注册表（§4）
func FindIndustry(key string) (Industry, bool)

type IndustryRunStatus string // running / completed / failed

type IndustryFundRun struct {
    ID            string             `json:"id"`
    IndustryKey   string             `json:"industry_key"`
    IndustryLabel string             `json:"industry_label"`
    Status        IndustryRunStatus  `json:"status"`
    Picks         []IndustryFundPick `json:"picks"`
    Report        string             `json:"report"`
    Warnings      []string           `json:"warnings"`
    CreatedAt     time.Time          `json:"created_at"`
    CompletedAt   *time.Time         `json:"completed_at,omitempty"`
    ErrorMessage  string             `json:"error_message,omitempty"`
}

type IndustryFundPick struct {
    Code           string  `json:"code"`
    Name           string  `json:"name"`
    FundType       string  `json:"fund_type,omitempty"`
    Return1M       float64 `json:"return_1m,omitempty"`
    Return3M       float64 `json:"return_3m,omitempty"`
    Return6M       float64 `json:"return_6m,omitempty"`
    Return1Y       float64 `json:"return_1y,omitempty"`
    Manager        string  `json:"manager,omitempty"`
    ManagerStar    int     `json:"manager_star,omitempty"`
    RankInCategory int     `json:"rank_in_category,omitempty"`
    CategoryTotal  int     `json:"category_total,omitempty"`
    ScaleYi        float64 `json:"scale_yi,omitempty"`
    Score          float64 `json:"score"`        // 透明的初排分，便于解释/调试
    Reason         string  `json:"reason"`       // AI 推荐理由
    RiskNote       string  `json:"risk_note"`    // AI 风险提示
    Position       int     `json:"position"`     // 展示顺序
}

var ErrInvalidIndustry = errors.New("invalid industry")
```

`IndustryFundPick` 大部分行情字段可由 `AssetQuote`/`FundProfile`/`FundPerformance` 映射而来（见 `domain/portfolio.go`）。

AI 精选的输入/输出契约（仿 `RecommendationInput`/`RecommendationDraft`）：

```go
type IndustryCurationCandidate struct { // 名单中的一只（行情已补全）
    Code string; Name string; FundType string
    Return1M, Return3M, Return6M, Return1Y float64
    Manager string; ManagerStar, RankInCategory, CategoryTotal int
    ScaleYi float64; Score float64
}
type IndustryCurationInput struct {
    Industry   Industry                     `json:"industry"`
    Candidates []IndustryCurationCandidate  `json:"candidates"` // 已按 score 排序的名单
}
type IndustryCurationDraft struct { // AI 输出（解析自 JSON）
    Picks []struct {
        Code     string `json:"code"`     // 必须命中名单，否则服务端剔除
        Reason   string `json:"reason"`
        RiskNote string `json:"risk_note"`
    } `json:"picks"`
    Report   string   `json:"report"`
    Warnings []string `json:"warnings"`
}
```

服务端用 `IndustryCurationDraft.Picks` 的 `code` 回填到名单里的真实行情，组装成 `IndustryFundPick`（`position` 按 AI 顺序）。

### 5.2 应用层 `application/industry_fund_service.go`

```go
type IndustryCandidateProvider interface { // 候选池
    CandidatesByIndustry(ctx context.Context, keywords []string, limit int) ([]domain.FundMatchCandidate, error)
}
type IndustryQuoteProvider interface { // 数据补全
    Quote(ctx context.Context, code string, tushareToken string) (domain.AssetQuote, error)
}
type IndustryFundAI interface { // AI 精选
    CurateFunds(ctx context.Context, in domain.IndustryCurationInput, cfg domain.AIConfig) (domain.IndustryCurationDraft, error)
}
type IndustryRunRepo interface {
    Create(ctx context.Context, userID string, industry domain.Industry) (string, error)
    Complete(ctx context.Context, id string, run domain.IndustryFundRun) error
    Fail(ctx context.Context, id, message string) error
    Get(ctx context.Context, userID, id string) (domain.IndustryFundRun, error)
    ListRecent(ctx context.Context, userID string, limit int) ([]IndustryRunSummary, error)
}

type IndustryFundService struct { /* 上述接口 + ConfigSource + Now */ }
func (s *IndustryFundService) Generate(ctx, userID, industryKey string) (runID string, err error)
func (s *IndustryFundService) Get(ctx, userID, id string) (domain.IndustryFundRun, error)
func (s *IndustryFundService) ListRecent(ctx, userID string, limit int) ([]IndustryRunSummary, error)
```

- `IndustryRunSummary` 为列表轻量投影（`id, industry_key, industry_label, status, created_at, pick 数`），定义在 `repository` 包，仿 `RecommendationRunSummary`。
- 通过小接口注入，便于用假依赖单测编排逻辑（仿 `recommendation_service.go`）。
- 初排评分（§6）与候选名单转 AI 输入是**纯函数**，单独可测。

### 5.3 基础设施层

- `infrastructure/marketdata/fund_searcher.go`：新增主题搜索（不套用 `Match` 的名称相似度过滤、放宽数量上限），返回该关键词命中的全部基金 `code/name`。服务层对多个关键词的结果去重合并并截断。
- `infrastructure/ai/industry_fund_structurer.go`：仿 `recommendation_structurer.go`。system prompt 限定“只输出 JSON、只能从给定名单选、必须保留风险提示、不得承诺收益”；user prompt 序列化名单 + 行业。解析 JSON → 服务端按名单做**代码白名单**校验，剔除编造代码（仿 `validateTargets` 的告警思路）。
- `infrastructure/repository/industry_run_repo.go`：`database/sql`/sqlx，显式列名（不 `SELECT *`），按 `user_id` 做归属隔离（仿 `recommendation_repo.go`）。
- 缓存：补全阶段先查 `MarketCacheRepository`（按 code + 新鲜度），命中则跳过 HTTP；未命中再 `Provider.Quote` 并 `Put`。

### 5.4 任务层 `application/task`

- `task.go`：新增 `TypeIndustryRecommendation Type = "industry_recommendation"`；`Spec` 增加字段 `Industry string`；`Executors` 增加 `IndustryRecommendation func(ctx, userID, industryKey string) (runID string, err error)`。
- `registry.go`：`exec` 的 switch 新增 `case TypeIndustryRecommendation: return r.ex.IndustryRecommendation(ctx, spec.UserID, spec.Industry)`。
- `main.go`：构造 `industryFundService`，并在 `task.Executors{...}` 中接上 `IndustryRecommendation` 闭包（仿现有 `Recommendation` 闭包）。

### 5.5 装配 `main.go`

```go
industryFundService := application.NewIndustryFundService(application.IndustryFundServiceArgs{
    Candidates: marketdata.NewFundSearcher(0),
    Quotes:     marketProvider,
    AI:         ai.NewIndustryFundStructurer(),
    Runs:       industryRunRepo, // repository.NewIndustryRunRepository(dbConn)
    Cache:      marketCacheRepo,
    Config:     settingsService,
})
```
并将 `IndustryFundHandler` 注入 `httpapi.RouterArgs`。

## 6. “优秀”的口径：透明的初排评分

对补全后的候选集合，对各因子做集合内 min-max 归一化（缺失值记为中性 0，不因数据缺失被错杀），加权求和：

```
score = 0.35 * norm(return_1y)
      + 0.20 * norm(return_6m)
      + 0.15 * norm(return_3m)
      + 0.15 * peerRankPercentile      // = 1 - rank_in_category/category_total，无数据记 0
      + 0.10 * (manager_star / 5)
      + 0.05 * scaleSanity             // 健康规模(约 2~100 亿)=1，过小(<0.5 亿)或过大=0.5
```

- 权重为**初始启发式**，集中为带名常量，后续可调。
- 取 `score` Top-`shortlistLimit` 进入 AI；AI 在此基础上做定性精选与排序，最终 `position` 以 AI 输出为准。
- `Score` 入库并随结果返回，便于解释与调试（前端可选展示）。

## 7. 缓存与限流

- 补全阶段查 `MarketCacheRepository.RecentByCode(code, 1)`，若最近一条观测在新鲜度窗口内（建议 `cacheFreshness = 6h`）则复用，否则 `Provider.Quote` 后 `Put`。
- 候选补全并发上限 `enrichConcurrency = 5`；候选池 `maxCandidates = 25`、补全 `enrichLimit = 15`，避免冲击东方财富。
- 任务队列已串行/受控（`Workers = 2`），整体对外请求有界。

## 8. HTTP 接口（`interfaces/http`）

新增 `handlers_industry.go` + `IndustryFundHandler`，并在 `router.go` 的登录保护组内注册：

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/api/industries` | 行业列表 `[{key,label}]`（chips 用） |
| `POST` | `/api/industry-recommendations/async` | body `{ "industry": "<key>", "label?": "..." }` → 入队任务，返回 `{ "task_id": "..." }`（仿 `EnqueueRecommendation`，行业在 body 而非 path） |
| `GET` | `/api/industry-recommendation-runs/:id` | 取单次运行结果（按 user 归属） |
| `GET` | `/api/industry-recommendation-runs` | 该用户近期运行记录（`?limit=`，默认 50） |

- 入队 handler 校验 `industry` 是已知 key，否则 400。
- 错误映射仿 `writeRecommendationError`：未知 key → 400 `VALIDATION_ERROR`；未找到 → 404；其它 → 500。
- “加入自选”不新增后端接口：前端取目标自选 → 追加 `{code, note}` → `PUT /api/watchlists/:id`（`note` 可写行业/理由摘要）。

## 9. 前端（React + TS）

- 新页面 `src/pages/FundDiscoveryPage.tsx` + 路由 `/fund-discovery`（`src/router.tsx`）+ `AppLayout.tsx` 导航项（`{ to: '/fund-discovery', label: '基金发现', icon: Compass }`，`Compass` 来自 `lucide-react`）。
- 交互：从 `/industries` 拉行业 chips → 选一个 → 点「推荐」`POST .../async` 拿 `task_id` → 复用任务中心/SSE（`task-center-provider`）监听该任务 → 成功后用 `result_run_id` 拉运行结果渲染。
- **基金卡片**：名称/代码、基金类型、各期收益（近 1/3/6 月、1 年）、基金经理(+星级)、同类排名（名次/总数）、规模、AI 理由、风险提示、「加入自选」按钮。AI `report` 用 `react-markdown` 渲染；底部展示近期历史列表（`/industry-recommendation-runs`）。
- 新增 `src/lib/industry-api.ts`（axios via `lib/http.ts`）+ `src/types.ts` 类型。
- 状态/加载/错误/空态复用 `components/states.tsx`。

## 10. 错误处理

- 所有关键词都搜不到候选 → 运行 `failed`，`error_message` = “该行业暂未找到候选基金，请稍后重试”。
- 全部候选补全失败（无可用行情）→ 运行 `failed`，给出明确提示。
- AI 返回非法 JSON：解析失败 → 运行 `failed`（仿 `RecommendTargets` 的 `parse ... JSON` 错误）。
- AI 选了名单外/空代码：剔除该项并加入 `warnings`；若剔除后无任何有效 pick → 运行 `failed`。
- 单只基金补全失败仅剔除该只 + 记 warning，不拖垮整次运行（尽力而为）。
- 结果固定附标准免责声明；不出现收益承诺。

## 11. 测试策略

后端（Go，table-driven，仿现有同名测试）：
- `domain`：行业注册表/`FindIndustry`、初排评分 `score`（含缺失值、归一化、规模分段）、AI 草稿→pick 的白名单剔除逻辑。
- `ai/industry_fund_structurer_test.go`：用假 `TextGenerator` 喂构造 JSON，验证解析 + 名单外代码剔除（仿 `recommendation_structurer_test.go`）。
- `application/industry_fund_service_test.go`：用假候选/补全/AI/仓储测编排（候选去重截断、缓存命中、失败路径、warnings 累积）。
- `repository/industry_run_repo_test.go`：sqlite 内存库做 Create/Complete/Fail/Get/ListRecent 往返 + 用户隔离（仿 `recommendation_repo_test.go`）。
- `interfaces/http/handlers_industry_test.go`：入队/取结果/列表/未知 key 400（仿 `handlers_recommendation_test.go`）。
- `application/task`：注册表新增类型的执行分支与 `Spec.Industry` 透传。

前端（vitest + testing-library，仿 `RecommendationTab.test.tsx`）：
- `FundDiscoveryPage`：行业选择 → 入队 → 任务完成 → 渲染卡片；空态/错误态；「加入自选」调用。
- `lib/industry-api.test.ts`：接口封装。

## 12. 数据库迁移

新增 `backend/internal/infrastructure/db/migrations/012_industry_recommendations.sql`（当前最新为两个 `011_*`，下一序号为 `012`）：

```sql
CREATE TABLE IF NOT EXISTS industry_recommendation_run (
  industry_recommendation_run_id TEXT PRIMARY KEY,
  user_id        TEXT NOT NULL REFERENCES app_user(id) ON DELETE CASCADE,
  industry_key   TEXT NOT NULL,
  industry_label TEXT NOT NULL,
  status         TEXT NOT NULL,
  report_md      TEXT NOT NULL DEFAULT '',
  warnings_json  TEXT NOT NULL DEFAULT '[]',
  created_at     INTEGER NOT NULL,
  completed_at   INTEGER,
  error_message  TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_industry_run_user_created
  ON industry_recommendation_run(user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS industry_recommendation_pick (
  industry_recommendation_run_id TEXT NOT NULL
    REFERENCES industry_recommendation_run(industry_recommendation_run_id) ON DELETE CASCADE,
  code             TEXT NOT NULL,
  name             TEXT NOT NULL DEFAULT '',
  fund_type        TEXT NOT NULL DEFAULT '',
  return_1m        REAL NOT NULL DEFAULT 0,
  return_3m        REAL NOT NULL DEFAULT 0,
  return_6m        REAL NOT NULL DEFAULT 0,
  return_1y        REAL NOT NULL DEFAULT 0,
  manager          TEXT NOT NULL DEFAULT '',
  manager_star     INTEGER NOT NULL DEFAULT 0,
  rank_in_category INTEGER NOT NULL DEFAULT 0,
  category_total   INTEGER NOT NULL DEFAULT 0,
  scale_yi         REAL NOT NULL DEFAULT 0,
  score            REAL NOT NULL DEFAULT 0,
  reason           TEXT NOT NULL DEFAULT '',
  risk_note        TEXT NOT NULL DEFAULT '',
  position         INTEGER NOT NULL,
  PRIMARY KEY (industry_recommendation_run_id, code)
);
```

## 13. 实现顺序建议（供写计划参考）

1. 迁移 `012` + 领域类型 + 行业注册表（含单测）。
2. 初排评分纯函数 + AI 结构化器（含单测）。
3. marketdata 主题搜索 + 仓储（含单测）。
4. 应用服务编排（含单测）。
5. 任务类型接线 + HTTP handlers + 路由（含单测）。
6. `main.go` 装配。
7. 前端页面 + api + 类型 + 导航 + 测试。
