# 设计：组合每日调仓建议

日期：2026-06-12
状态：已批准（方案 A：结构化调仓引擎 + AI 生成目标仓位）

## 背景

现有系统已经支持组合创建、截图导入、行情分析、分析历史、定时调度、告警、绩效和报表。组合持仓当前以 `code + amount` 为核心，其中 `amount` 表示持仓金额。绩效模型也是基于金额和行情的名义模型，不保存份额级交易记录。

用户希望导入自己的组合后，系统每天自动告诉他应该买哪些、卖哪些。最终确认的产品形态是：

- 输出目标仓位和买卖金额清单。
- 组合包含持仓金额和可用现金。
- AI 可以推荐组合外的新基金/ETF。
- 第一版推荐范围只限基金/ETF，不覆盖个股、港股、美股。
- 每个组合选择风险档位：保守、平衡、进取。
- 建议可以只查看，也可以标记为已执行；执行后系统按建议金额更新组合和现金。
- 支持定时生成，也支持手动重跑。
- 保留现有金额模型，新增成本和收益展示字段；第一版不做份额级成交模拟。

本设计采用“AI 目标仓位 + 后端确定性调仓引擎”。AI 负责判断目标资产和目标权重；后端负责校验、约束、金额计算和执行更新。

## 目标

- 为每个组合生成结构化调仓建议，包含目标仓位、买入、卖出、持有、观察项。
- 基于“持仓金额 + 可用现金”计算可执行买卖金额。
- 通过风险档位限制现金底仓、单标的上限、单日最大调仓比例和最小交易金额。
- AI 可推荐新基金/ETF，但必须通过代码和行情校验后才进入可执行买入清单。
- 保存每日建议历史，支持详情回看。
- 支持用户将建议标记为已执行，并按金额更新组合持仓和现金。
- 接入现有调度系统，新增定时生成调仓建议任务。
- 沿用现有 DDD 分层、SQLite 仓储、HTTP handler、前端 API client 和页面模式。

## 非目标

- 不接券商真实下单。
- 不做份额级持仓、成交价、交易费用、滑点或税费模拟。
- 不推荐 A 股个股、港股、美股或其他非基金/ETF 标的。
- 不实现多用户权限。
- 不承诺收益；所有建议都保留“仅供研究参考，不构成投资建议”的风险提示。
- 不强制用户执行建议；组合也可以继续通过导入或编辑更新。
- 不在第一版建设人工维护的候选基金池。

## 方案选择

### 方案 A：结构化调仓引擎 + AI 生成目标仓位

AI 输出候选基金/ETF、目标权重、理由和风险说明。后端用确定性规则校验代码、行情、现金、最小交易金额、单日最大调仓比例、单标的上限，再生成可执行买卖金额。

优点：

- 可测试、可解释、可归档。
- 金额计算和执行更新不依赖 AI 自觉遵守约束。
- 适合后续扩展调度、通知、报表和绩效复盘。

缺点：

- 需要新增领域模型、表、仓储、应用服务和前端页面。

### 方案 B：直接让 AI 输出买卖清单

实现最快，接近在现有分析报告上增加结构化 JSON 输出。

缺点是现金约束、调仓上限、最小金额过滤和执行更新都不稳定，不适合做“已执行后更新组合”的闭环。

### 方案 C：只做目标仓位和历史归档

复杂度较低，可以先把每日建议跑起来，但缺少执行闭环，不满足“只生成建议”和“标记执行”都支持的需求。

最终选择方案 A。

## 领域模型

新增一个独立的 Recommendation / Rebalance 领域，不把调仓建议塞进现有 `PortfolioAnalysis` Markdown 报告。

### 组合扩展

`Portfolio` 增加：

```go
type RiskProfile string

const (
	RiskProfileConservative RiskProfile = "conservative"
	RiskProfileBalanced     RiskProfile = "balanced"
	RiskProfileAggressive   RiskProfile = "aggressive"
)

type Portfolio struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Holdings    []Holding   `json:"holdings"`
	CashAmount  float64     `json:"cash_amount"`
	RiskProfile RiskProfile `json:"risk_profile"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}
```

`Holding` 保留 `amount`，新增可选展示字段：

```go
type Holding struct {
	Code          string  `json:"code"`
	Amount        float64 `json:"amount"`
	CostAmount    float64 `json:"cost_amount,omitempty"`
	YesterdayGain float64 `json:"yesterday_gain,omitempty"`
	HoldingGain   float64 `json:"holding_gain,omitempty"`
}
```

`amount` 在第一版继续表示当前持仓市值金额。`cost_amount`、`yesterday_gain`、`holding_gain` 用于展示和导入核对，不参与份额级交易计算。

### 调仓建议

```go
type RecommendationRunStatus string

const (
	RecommendationRunRunning   RecommendationRunStatus = "running"
	RecommendationRunCompleted RecommendationRunStatus = "completed"
	RecommendationRunFailed    RecommendationRunStatus = "failed"
	RecommendationRunExecuted  RecommendationRunStatus = "executed"
)

type RecommendationActionType string

const (
	RecommendationActionBuy   RecommendationActionType = "buy"
	RecommendationActionSell  RecommendationActionType = "sell"
	RecommendationActionHold  RecommendationActionType = "hold"
	RecommendationActionWatch RecommendationActionType = "watch"
)

type RecommendationRun struct {
	ID               string                  `json:"id"`
	PortfolioID      string                  `json:"portfolio_id"`
	TriggeredBy      TriggeredBy             `json:"triggered_by"`
	Status           RecommendationRunStatus `json:"status"`
	RiskProfile      RiskProfile             `json:"risk_profile"`
	CashAmount       float64                 `json:"cash_amount"`
	TotalAssetAmount float64                 `json:"total_asset_amount"`
	Targets          []RecommendationTarget  `json:"targets"`
	Actions          []RecommendationAction  `json:"actions"`
	Report           string                  `json:"report"`
	Warnings         []string                `json:"warnings"`
	CreatedAt        time.Time               `json:"created_at"`
	CompletedAt      *time.Time              `json:"completed_at,omitempty"`
	ExecutedAt       *time.Time              `json:"executed_at,omitempty"`
	ErrorMessage     string                  `json:"error_message"`
}

type RecommendationTarget struct {
	Code         string  `json:"code"`
	Name         string  `json:"name"`
	TargetWeight float64 `json:"target_weight"`
	Reason       string  `json:"reason"`
	RiskNote     string  `json:"risk_note"`
	IsNew        bool    `json:"is_new"`
	Validated    bool    `json:"validated"`
	Warning      string  `json:"warning,omitempty"`
}

type RecommendationAction struct {
	Type          RecommendationActionType `json:"type"`
	Code          string                   `json:"code"`
	Name          string                   `json:"name"`
	Amount        float64                  `json:"amount"`
	CurrentWeight float64                  `json:"current_weight"`
	TargetWeight  float64                  `json:"target_weight"`
	Reason        string                   `json:"reason"`
	Executable    bool                     `json:"executable"`
	Warning       string                   `json:"warning,omitempty"`
}
```

### 风险档位规则

第一版使用内置规则，不提供自定义约束 UI。

建议默认值：

| 风险档位 | 最低现金比例 | 单标的目标上限 | 单日最大调仓比例 | 最小交易金额 |
| --- | ---: | ---: | ---: | ---: |
| 保守 | 15% | 20% | 15% | 100 |
| 平衡 | 8% | 30% | 25% | 100 |
| 进取 | 3% | 40% | 40% | 100 |

这些规则作为 domain/service 层的确定性配置。后续如需自定义，再迁移到 settings 或组合级配置。

## 数据库设计

新增迁移，例如 `006_recommendations.sql`。

组合表扩展：

```sql
ALTER TABLE portfolio ADD COLUMN cash_amount REAL NOT NULL DEFAULT 0;
ALTER TABLE portfolio ADD COLUMN risk_profile TEXT NOT NULL DEFAULT 'balanced';

ALTER TABLE portfolio_holding ADD COLUMN cost_amount REAL NOT NULL DEFAULT 0;
ALTER TABLE portfolio_holding ADD COLUMN yesterday_gain REAL NOT NULL DEFAULT 0;
ALTER TABLE portfolio_holding ADD COLUMN holding_gain REAL NOT NULL DEFAULT 0;
```

新增建议运行表：

```sql
CREATE TABLE IF NOT EXISTS recommendation_run (
  recommendation_run_id TEXT PRIMARY KEY,
  portfolio_id TEXT NOT NULL REFERENCES portfolio(id) ON DELETE CASCADE,
  triggered_by TEXT NOT NULL,
  status TEXT NOT NULL,
  risk_profile TEXT NOT NULL,
  cash_amount REAL NOT NULL,
  total_asset_amount REAL NOT NULL,
  report_md TEXT NOT NULL DEFAULT '',
  warnings_json TEXT NOT NULL DEFAULT '[]',
  created_at INTEGER NOT NULL,
  completed_at INTEGER,
  executed_at INTEGER,
  error_message TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_recommendation_run_portfolio_created
  ON recommendation_run(portfolio_id, created_at DESC);
```

新增目标仓位表：

```sql
CREATE TABLE IF NOT EXISTS recommendation_target (
  recommendation_run_id TEXT NOT NULL REFERENCES recommendation_run(recommendation_run_id) ON DELETE CASCADE,
  code TEXT NOT NULL,
  name TEXT NOT NULL DEFAULT '',
  target_weight REAL NOT NULL,
  reason TEXT NOT NULL DEFAULT '',
  risk_note TEXT NOT NULL DEFAULT '',
  is_new INTEGER NOT NULL DEFAULT 0,
  validated INTEGER NOT NULL DEFAULT 0,
  warning TEXT NOT NULL DEFAULT '',
  position INTEGER NOT NULL,
  PRIMARY KEY (recommendation_run_id, code)
);
```

新增动作表：

```sql
CREATE TABLE IF NOT EXISTS recommendation_action (
  recommendation_run_id TEXT NOT NULL REFERENCES recommendation_run(recommendation_run_id) ON DELETE CASCADE,
  action_type TEXT NOT NULL,
  code TEXT NOT NULL,
  name TEXT NOT NULL DEFAULT '',
  amount REAL NOT NULL,
  current_weight REAL NOT NULL,
  target_weight REAL NOT NULL,
  reason TEXT NOT NULL DEFAULT '',
  executable INTEGER NOT NULL DEFAULT 0,
  warning TEXT NOT NULL DEFAULT '',
  position INTEGER NOT NULL,
  PRIMARY KEY (recommendation_run_id, action_type, code)
);
```

接口 response body 中资源 ID 字段统一叫 `id`。数据库字段按项目约束使用资源名前缀，例如 `recommendation_run_id`、`portfolio_id`。

## 后端架构

### Domain

新增 `backend/internal/domain/recommendation.go`：

- 风险档位和校验。
- 风险档位规则。
- 调仓建议运行、目标、动作实体。
- 权重校验、金额计算相关纯函数。

### Application

新增 `RecommendationService`，负责用例编排：

- `Generate(ctx, args GenerateRecommendationArgs) (string, error)`
- `Get(ctx, id string) (domain.RecommendationRun, error)`
- `ListByPortfolio(ctx, portfolioID string, limit int) ([]RecommendationRunSummary, error)`
- `Execute(ctx, id string) error`

遵守项目方法参数约束：除 `context.Context` 外超过 3 个参数时使用 args 结构体；入参结构体不大时不使用指针。

依赖端口：

```go
type RecommendationRepo interface {
	Create(ctx context.Context, portfolioID string, trigger domain.TriggeredBy) (string, error)
	Complete(ctx context.Context, id string, result domain.RecommendationRun) error
	Fail(ctx context.Context, id string, message string) error
	Get(ctx context.Context, id string) (domain.RecommendationRun, error)
	ListByPortfolio(ctx context.Context, portfolioID string, limit int) ([]RecommendationRunSummary, error)
	MarkExecuted(ctx context.Context, id string) error
}

type RecommendationAI interface {
	RecommendTargets(ctx context.Context, input domain.RecommendationInput, config domain.AIConfig) (domain.RecommendationDraft, error)
}

type AssetValidator interface {
	ValidateFundOrETF(ctx context.Context, code string, tushareToken string) (domain.AssetQuote, bool, error)
}
```

`RecommendationInput` 包含持仓、现金、风险档位、行情、信息源摘要和免责声明要求。`RecommendationDraft` 是 AI 输出的结构化目标仓位草稿。

### Infrastructure

- `repository/recommendation_repo.go`：SQLite 仓储，序列化 warnings，分表保存 targets/actions。
- `ai/recommendation_structurer.go`：调用当前 AI provider，要求返回严格 JSON，再解析为 `RecommendationDraft`。
- `marketdata` 增加基金/ETF 校验能力，可优先复用现有 EastMoney / Yahoo / TuShare 查询。

AI prompt 要明确：

- 只能推荐基金/ETF。
- 输出目标权重，不输出最终交易金额。
- 必须包含理由和风险说明。
- 不得承诺收益。
- 新标的必须给代码和名称。

### HTTP

新增 handler：

- `POST /api/portfolios/:id/recommendations`
- `GET /api/portfolios/:id/recommendations`
- `GET /api/recommendation-runs/:id`
- `POST /api/recommendation-runs/:id/execute`

响应示例：

```json
{
  "id": "recommendation-run-id"
}
```

详情响应直接返回 `RecommendationRun`，其中资源 ID 字段为 `id`。

错误映射：

- 组合不存在：404。
- 风险档位、金额、权重非法：400。
- run 已执行或状态不允许执行：409。
- AI、行情、仓储异常：500，run 记录按场景标记 failed。

## 生成流程

1. 读取组合持仓、现金、风险档位。
2. 校验组合非空或现金大于 0。
3. 获取现有持仓行情，并形成当前权重。
4. 读取 AI 和信息源配置。
5. 调用 AI 生成结构化目标仓位草稿。
6. 校验目标：
   - 代码非空。
   - 标的属于基金/ETF。
   - 行情可用。
   - 目标权重非负。
   - 权重合计不超过扣除最低现金比例后的可投资比例。
7. 未通过校验的新标的转为 `watch`，不进入 `buy`。
8. 套用风险档位规则：
   - 保留最低现金比例。
   - 限制单标的目标上限。
   - 限制单日最大调仓比例。
   - 过滤小于最小交易金额的动作。
9. 用“持仓金额 + 可用现金”计算目标金额和买卖金额。
10. 如果买入金额超过可用现金加卖出金额，按现金约束缩放买入动作。
11. 保存 completed run，包括 targets、actions、report 和 warnings。

## 执行流程

1. 读取 run，要求状态为 `completed` 且未执行过。
2. 只处理 `executable=true` 的 `buy` / `sell` 动作。
3. 卖出：减少对应 `portfolio_holding.amount`；金额接近 0 时删除持仓。
4. 买入：增加已有持仓金额；新标的不存在时新增 holding。
5. 按买卖净额更新 `portfolio.cash_amount`。
6. 如果任何持仓金额或现金将变成负数，拒绝执行并返回 409。
7. 在同一事务中更新组合、持仓和 run 状态为 `executed`，写入 `executed_at`。

执行不代表真实下单，只是按建议金额近似更新本地组合。前端需要清楚展示这一点。

## 调度

`domain.JobKind` 新增：

```go
JobKindGenerateRecommendation JobKind = "generate_recommendation"
```

payload：

```go
type GenerateRecommendationPayload struct {
	PortfolioID string `json:"portfolio_id"`
}
```

`main.go` 注册 handler，调用 `RecommendationService.Generate(ctx, GenerateRecommendationArgs{PortfolioID: ..., TriggeredBy: domain.TriggeredByScheduled})`。

调度失败时写入 `job_run`；如果 recommendation run 已创建，则同时标记 failed。

## 前端设计

### 组合表单

新增字段：

- 可用现金。
- 风险档位：保守 / 平衡 / 进取。
- 持仓可选展示字段：成本金额、昨日收益、持有收益。

截图导入仍主要导入名称、代码、金额、昨日收益、持有收益；收益字段写入 holding 展示字段。

### 组合详情

新增“调仓建议”页签：

- 顶部显示可用现金、总资产、风险档位、最新建议状态。
- 支持“生成今日建议”按钮。
- 历史建议列表按创建时间倒序。
- 详情区按动作分组展示：买入、卖出、持有、观察。
- 每个动作显示代码、名称、当前权重、目标权重、金额、理由、warning。
- `completed` 且未执行的 run 显示“标记已执行”按钮。
- `executed` run 只读展示执行时间。

### 调度页面

任务类型增加“生成调仓建议”，选择组合后保存 `generate_recommendation` job。

### 仪表盘

第一版可增加“最近调仓建议”卡片，只展示最近 run 状态和入口；不做复杂收益归因。

## 测试

### 后端

- domain：
  - 风险档位合法性。
  - 风险档位规则默认值。
  - 目标权重校验。
  - 金额计算。
  - 最小交易金额过滤。
  - 单日最大调仓比例缩放。
- application：
  - 生成建议成功。
  - AI 失败后 run failed。
  - 新标的校验失败后转 watch。
  - 现金不足时买入动作缩放。
  - 执行后组合持仓和现金正确更新。
  - 重复执行返回冲突。
- repository：
  - run / targets / actions 创建、读取、列表、执行状态更新。
  - 级联删除组合时删除建议记录。
- HTTP：
  - 生成、列表、详情、执行接口。
  - 错误状态码映射。
- scheduler：
  - `generate_recommendation` payload 解码。
  - 调度执行成功和失败记录。

### 前端

- API client：
  - generate/list/get/execute。
- 组合表单：
  - 现金和风险档位字段提交。
  - 持仓收益展示字段提交。
- 调仓建议页签：
  - 空状态。
  - completed / failed / executed 状态。
  - 买入、卖出、持有、观察分组。
  - 执行按钮调用和成功后刷新。
- 调度表单：
  - 新任务类型和 payload。

## 风险与约束

- AI 推荐质量依赖 prompt、行情和信息源质量。后端只保证校验和约束，不保证收益。
- 金额模型无法精确反映真实份额、成交价、费用和税费，因此执行更新是近似账本。
- AI 自由推荐新基金/ETF 会带来代码识别错误，必须通过系统校验后才能进入买入清单。
- 当前系统是单用户本地工具，调度依赖后端进程常驻；进程未运行期间不会补跑。

## 交付建议

建议分阶段实现：

1. 扩展组合模型和表单字段：现金、风险档位、持仓展示字段。
2. 增加 recommendation domain、迁移和仓储。
3. 实现调仓金额计算纯逻辑和测试。
4. 实现 AI 结构化目标仓位生成和校验。
5. 实现生成、列表、详情、执行 HTTP API。
6. 实现组合详情“调仓建议”页签。
7. 接入调度任务类型。
8. 补充 README 风险说明和使用说明。
