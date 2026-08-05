# 调仓建议：新领域探索 + 当日追高闸门 设计文档

- 日期：2026-08-05
- 状态：已通过设计评审，待写实现计划
- 作者：DesolateYH + Claude

## 1. 目标与背景

「生成今日调仓建议」目前只在**已持有的标的之间**再平衡。两个缺口：

1. **不会去到没去过的地方。** AI 理论上可以推荐新代码（`validateTargets` 会做基金/ETF 校验），但它手里没有任何未持有标的的数据，只能凭记忆报代码——结果要么编造，要么推早已边缘化的老基金。组合因此长期锁死在最初录入的那几个板块里。
2. **不看当天已经涨了多少。** prompt 要求 AI 做「位置判断」，但只给了 `return_1m/3m`；当日涨跌幅完全没进过输入。`chaseHighWarning()` 会对近 1 月涨超 15% 的新标的出一条 warning，仅此而已——买入金额分文不减。今天板块涨 6%，建议照样让你满仓追进去。

本设计补这两块：让调仓建议**可以**（不是必须）配置组合尚未覆盖的领域，并让**当日涨跌幅**变成一道真会减金额、真会拦下单的硬闸。

### 非目标（YAGNI）

- 不做行业轮动模型、不做择时信号库。行业挑选交给已有的资金面数据 + 一次轻量 AI 判断。
- 不给持仓加行业字段、不改导入流程。领域归属由基金名关键词推断。
- 不做卖出侧的「不要杀跌」对称保护。用户提的是不要追高；卖出逻辑保持现状。
- 不做前端的行业筛选/探索开关。探索默认开启，靠风险档位卡上限。

## 2. 关键决策（来自设计问答）

1. **新领域候选来源**：复用已有的行业发现能力（EastMoney 主题搜索 → 行情补全 → 透明打分），而不是让 AI 凭记忆报代码。
2. **领域覆盖判定**：基金名称关键词匹配 `domain.Industries()`，纯本地、零成本、可单测。
3. **挑哪几个未覆盖行业**：多跑一次轻量 AI 调用，输入未覆盖行业列表 + 当日资金面，最多选 2 个；允许返回空（今天不值得探索）。
4. **追高控制力度**：分档——当日涨幅进入警戒区买入打折，进入禁区直接转观察。阈值按风险档位浮动。
5. **新领域仓位上限**：按风险档位设「探索仓」总权重上限（保守 5% / 平衡 10% / 激进 15%）。

## 3. 整体流程

`RecommendationService.buildRecommendation` 顺序：

```
 1. 现有：拉每个持仓 quote，算 positions / total
 2. 现有：loadMarketContext（当日板块资金流，可缺失）
 3. 新增：SectorExplorer.Explore(positions, marketContext, aiConfig)
      ├─ domain.UncoveredIndustries(positions)     ← 基金名关键词匹配
      ├─ 未覆盖为空 → 返回空，不调 AI
      ├─ AI 选行业（轻量调用）→ 最多 2 个 key，可返回空
      └─ 每个行业：主题搜索 → enrich 8 只 → 打分 → 取 top 5
 4. 改：RecommendationInput 带 new_sector_candidates + 每个标的 today_change_pct
 5. 现有：主调仓 AI → targets
 6. 改：validateTargets 给 is_new 的标的判定 is_new_sector
 7. 改：ComputeRecommendationActions 加两道硬闸
```

### 降级规则

任一环节失败都不阻断调仓，只出 warning：

| 失败点 | 行为 |
|---|---|
| 未覆盖行业为空 | 不调 AI，无 warning（这是正常状态） |
| AI 选行业失败/超时 | 跳过探索，warning「本次未做新领域探索：<原因>」 |
| AI 返回不在列表里的 key | 丢弃该 key + warning，其余照跑 |
| 主题搜索 / 行情全挂 | 该行业无候选 + warning，其余行业照跑 |
| 候选包为空 | prompt 里 `new_sector_candidates` 缺省，且**明确禁止 AI 自行提出新代码** |
| 某标的取不到当日涨跌幅 | 视为未知，**不打折不拦截**，warning 说明未做追高校验 |

最后一条是有意的：未知不能当成 0。一个行情缺失的标的如果静默通过追高检查，看起来就像"检查过了"，而这正是这个功能要消灭的错觉。

## 4. 领域覆盖判定

```go
// domain/sector_coverage.go
func IndustriesForName(name string) []Industry            // 单个名字命中的行业
func CoveredIndustries(positions []CurrentPosition) map[string]bool
func UncoveredIndustries(positions []CurrentPosition) []Industry
```

输入是 `positions` 而不是 `portfolio.Holdings`：`buildRecommendation` 已经给每个持仓拉了 quote，`position.Name` 里是行情源返回的基金全名，而截图导入的 holding 可能根本没有名字。

对每个持仓名做子串匹配 `Industries()` 的 `Keywords`。一个持仓可命中多个行业（「华夏中证新能源汽车ETF联接」同时命中 `xinnengyuan` 和 `qiche`），都算覆盖。匹配不上的（沪深300ETF、债基、名字不带行业词的主动基金）归为无行业归属，不影响未覆盖集合。

两处已知的粗糙，明确接受而不修：

- `hongli` 的关键词含「价值」，会把「XX价值精选」判成已覆盖红利。方向保守——少探索一个领域，不会误买。
- 纯宽基组合会被判成 12 个行业全未覆盖，AI 要 12 选 2。语义上是对的：它确实没有任何行业暴露。

表驱动测试钉住一批真实基金名的归类，防止以后改关键词时静默漂移。

## 5. 新领域探索（SectorExplorer）

新增 `application/sector_exploration.go`，只干一件事：给定持仓和当日资金面，产出候选包。

```go
type SectorExplorer struct {
    ai        SectorPickAI
    shortlist IndustryShortlistBuilder
}

func (e *SectorExplorer) Explore(ctx, positions []domain.CurrentPosition,
    mc *domain.MarketContext, cfg domain.AIConfig) ([]domain.SectorCandidateGroup, []string)
```

`RecommendationService` 把它当**可选依赖**（nil 就不探索），和 `Flows` 一样的处理方式。

### 5.1 共享候选构建器

`IndustryFundService` 的 `collectCandidates` / `enrich` / `quoteWithCache` 目前是私有方法。抽成 `application/industry_shortlist.go` 的独立组件，两边共用：

```go
type IndustryShortlistBuilder struct { candidates, quotes, cache, now }
func (b IndustryShortlistBuilder) Shortlist(ctx, industry domain.Industry,
    token string, enrichLimit, keepLimit int) []domain.IndustryCurationCandidate
```

`IndustryFundService` 改为调用它，参数 `(15, 12)`——行为不变，现有测试是这次重构的回归网。调仓侧用 `(8, 5)`：调仓的 prompt 里要塞两个行业的候选，体积和外部请求数都得比行业发现页克制。

单次探索的外部请求量级：2 个行业 × （若干次主题搜索 + 8 次行情），行情走 6 小时缓存。

### 5.2 AI 选行业

```go
// domain/sector_coverage.go
type SectorPickInput struct {
    CoveredLabels []string        `json:"covered_labels"`
    Uncovered     []Industry      `json:"uncovered"`
    MarketContext *MarketContext  `json:"market_context,omitempty"`
}
type SectorPickChoice struct { Key, Reason string }
type SectorPickDraft  struct { Picks []SectorPickChoice; Warnings []string }
```

`infrastructure/ai/sector_pick_structurer.go` 实现，JSON 输出，约束：

1. 最多选 2 个，`key` 必须来自 `uncovered` 列表；
2. **没有值得配置的就返回空数组**——不得为了凑数硬选；
3. 理由必须引用 `market_context` 的资金面或行业景气证据，`market_context` 缺失时不得编造数字；
4. 不输出仓位、不输出基金代码，只选行业。

`Industry.Keywords` 带 `json:"-"`，序列化给 AI 的只有 key + label，不泄漏内部搜索词。

## 6. 两道硬闸

### 6.1 风险规则新增字段

```go
type RiskRules struct {
    ...
    MaxNewSectorWeight float64 // 新领域标的合计权重上限，0-1 小数（0.10 = 10%）
    ChaseTrimPct       float64 // 当日涨幅警戒线，百分比数值（3.0 = 涨 3%），超过则买入打折
    ChaseBlockPct      float64 // 当日涨幅禁区，百分比数值（5.0 = 涨 5%），超过则转观察
    ChaseTrimRatio     float64 // 警戒区的打折比例，0-1 小数（0.5 = 打对折）
}
```

单位刻意不统一：`MaxNewSectorWeight` 跟着现有的 `MinCashWeight`/`MaxAssetWeight` 用 0-1 小数，`Chase*Pct` 跟着 `AssetQuote.TodayChangePct` 和 `FundPerformance.Return1M` 用百分比数值。各自与相邻字段对齐，比全局统一更不容易在读代码时算错一个 100 倍。

| 档位 | MinCash | MaxAsset | MaxTurnover | **MaxNewSector** | **ChaseTrim** | **ChaseBlock** | **TrimRatio** |
|---|---|---|---|---|---|---|---|
| conservative | 0.15 | 0.20 | 0.15 | **0.05** | **2.0%** | **4.0%** | **0.5** |
| balanced | 0.08 | 0.30 | 0.25 | **0.10** | **3.0%** | **5.0%** | **0.5** |
| aggressive | 0.03 | 0.40 | 0.40 | **0.15** | **4.0%** | **7.0%** | **0.5** |

### 6.2 执行顺序

`ComputeRecommendationActions` 内部：

1. `normalizedTargets`（现有：单标的上限、最低现金比例）
2. **新增 `capNewSectorWeight`**：`IsNewSector` 的 targets 合计超过 `MaxNewSectorWeight` → 按比例缩放 + warning
3. `actionForDelta` 生成动作（现有）
4. **新增 `applyChaseGuard`**：按 `TodayChangePct` 对 buy 动作分档
5. `scaleTurnover`（现有）
6. `scaleBuysToCash`（现有）

第 4 步必须在 5、6 之前：先砍掉追高的买入，再按换手率和现金约束缩放，结果才稳定；反过来先缩放再砍，同一份 targets 会因为砍的顺序不同得出不同金额。

### 6.3 追高闸门规则

```go
TodayChangePct map[string]float64 // code → 当日涨跌幅；key 不存在 = 未知
```

对每个 `buy` 动作：

- **未知**（map 里没有该 code）→ 不动金额，warning「未取到 X 当日涨跌幅，本次未做追高校验」
- `pct >= ChaseBlockPct` → `Type=watch`、`Amount=0`、`Executable=false`，Warning「当日已涨 X%，超过 Y% 追高禁区，转为观察」
- `ChaseTrimPct <= pct < ChaseBlockPct` → `Amount *= ChaseTrimRatio`，Warning「当日已涨 X%，买入金额按 50% 缩减」
- 打折后金额低于 `MinTradeAmount` → 同样转 watch，Warning 说明缩减后已低于最小交易额（不生成 30 块钱的申购单）
- `pct < ChaseTrimPct`（含下跌）→ 不动

卖出动作不受影响。

买入被拦下而卖出照卖，会导致当天净留现金——这是预期行为，warning 已经把原因写在动作行上。

### 6.4 当日涨跌幅从哪来

`domain.AssetQuote.TodayChangePct(now)` 已经存在，口径与前端的涨跌幅列一致：场外基金取盘中估值涨幅（EastMoney `GSZZL`），场内取现价 / 昨收，最后才回退到当日的 `pct_chg`。持仓和新领域候选走的都是同一个 `Quote` 路径，口径统一。

对场外基金这个口径是准确的：T 日 15:00 前申购按 T 日收盘净值成交，所以「今天估值已经涨 5%」就是「今天买贵了 5%」。

## 7. 数据结构变更

全部是加字段，不改现有语义：

```go
// domain/portfolio.go
type AnalyzedHolding struct {
    ...
    // TodayChangePct 是该标的当日涨跌幅（百分比）。nil = 行情源没给出当日变动，
    // 不是 0 —— 追高校验必须能区分「没涨」和「不知道」。
    TodayChangePct *float64 `json:"today_change_pct,omitempty"`
}

// domain/industry_fund.go
type IndustryCurationCandidate struct {
    ...
    TodayChangePct *float64 `json:"today_change_pct,omitempty"`
}

// domain/recommendation.go
type RecommendationTarget struct {
    ...
    IsNewSector bool `json:"is_new_sector"` // 属于组合此前完全没有暴露的领域
}

type SectorCandidateGroup struct {
    IndustryKey   string                      `json:"industry_key"`
    IndustryLabel string                      `json:"industry_label"`
    PickReason    string                      `json:"pick_reason"`
    Candidates    []IndustryCurationCandidate `json:"candidates"`
}

type RecommendationInput struct {
    ...
    NewSectorCandidates []SectorCandidateGroup `json:"new_sector_candidates,omitempty"`
}

type ComputeRecommendationActionsArgs struct {
    ...
    TodayChangePct map[string]float64
}
```

`RecommendationTarget` 和 `RecommendationInput` 都会被持久化/回读，加字段是向后兼容的：老运行记录读出来 `is_new_sector=false`、`new_sector_candidates` 为空，正是它们当时的真实状态。

### 7.1 is_new_sector 怎么判定

`validateTargets` 多收一个 `covered map[string]bool` 参数（由 `buildRecommendation` 用 §4 的函数从 positions 算好后传入，避免在校验循环里重算）。对 `IsNew` 的 target，用 `domain.IndustriesForName(name)` 拿它命中的行业：命中集合非空且**全都不在** covered 里，才标记 `IsNewSector = true`。名字匹配不上任何行业的（宽基、债基）不算新领域——无法证明它开辟了新暴露。同行业换一只基金也不算，不占那 5%/10%/15% 的额度。

目标名字优先用校验器返回的 `quote.Name`，AI 给的 name 只是兜底：AI 可能把名字写错或省略，而行业归属完全依赖这个字符串。

## 8. Prompt 变更

### 8.1 调仓 prompt（`recommendation_structurer.go`）

- 输入说明补两段：`new_sector_candidates` 是系统为「组合未覆盖领域」预选的**真实**候选（含打分与位置数据）；`today_change_pct` 是当日涨跌幅，缺失表示未知。
- 现有约束 6（位置判断）改写：位置判断必须**同时**引用 `today_change_pct`（当日位置）和 `return_1m/return_3m`（中期位置）。
- 新增约束：**可以但不必**从 `new_sector_candidates` 里选 1-2 只作为新增目标；合计权重不得超过 `rules.max_new_sector_weight`；候选全在高位时宁可不选。
- 新增约束：`new_sector_candidates` 缺省时，**不得**自行提出输入中不存在的代码。
- 新增约束：当日涨幅已超过 `rules.chase_block_pct` 的标的不得给出高于当前权重的目标——系统也会拦，但让 AI 先自洽，避免 report 和动作打架。

### 8.2 选行业 prompt（新）

见 §5.2 的四条约束。系统提示词沿用现有调仓助手的克制口吻：只依据输入数据、只输出 JSON。

## 9. 前端

改动很小，因为 `action.warning` 和 `target.risk_note` 已经在渲染：

- `lib/recommendation-api.ts`：`RecommendationTarget` 加 `is_new_sector: boolean`。
- `components/RecommendationTab.tsx`：动作行的标的名后面，若对应 target 的 `is_new_sector` 为真，加一个「新领域」标签。
- 追高提示随 `action.warning` 自动出现在原有位置，转观察的买入会落进已有的「观察」分组（占位文案「暂不建仓」正好合适）。

## 10. 测试策略

**domain**
- `sector_coverage_test.go`：真实基金名表驱动（多行业命中、宽基不命中、名字为空、「价值」误伤按预期归类）。
- `recommendation_test.go` 增补：追高分档四种情形（未知 / 低于警戒 / 警戒区打折 / 禁区转观察）、边界值（正好等于阈值）、打折后低于最小交易额转观察、卖出不受追高影响、新领域权重超限缩放、同行业换基金不占探索仓。

**application**
- `sector_exploration_test.go`：无未覆盖行业时不调 AI、AI 失败降级出 warning、AI 返回非法 key 被丢弃、AI 返回空 picks、候选源全挂时该行业无候选。
- `industry_shortlist_test.go`：抽出的构建器按 limit 截断、缓存命中不重复请求。
- `industry_fund_service_test.go`：现有测试全绿即证明重构无行为变化。
- `recommendation_service_test.go` 增补：候选包进入 input、`is_new_sector` 判定、explorer 为 nil 时行为与今天完全一致、`TodayChangePct` 正确填充。

**infrastructure/ai**
- `sector_pick_structurer_test.go`：解析 JSON、prompt 含 uncovered 列表。
- `recommendation_structurer_test.go` 增补：prompt 含 `new_sector_candidates` 与 `today_change_pct` 字段。

**frontend**
- `RecommendationTab.test.tsx`：`is_new_sector` 的标的显示「新领域」标签。

## 11. 免责声明

产出仍是 AI 生成的研究参考，不构成投资建议。本设计只让系统少犯两类明显错误（永远不出圈、闭眼追高），不提高预测能力。
