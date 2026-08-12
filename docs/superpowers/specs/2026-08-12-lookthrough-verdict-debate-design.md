# 穿透证据层、结构化判断、多空辩论与对话式问答

日期：2026-08-12

## 起因

对标 GitHub 上高 star 的开源股票分析系统后，本项目缺的不是功能数量，是**证据链**。

| 参考项目 | 它有而本项目没有的 |
|---|---|
| [TradingAgents](https://github.com/TauricResearch/TradingAgents) / [gupiao](https://github.com/dongxnb/gupiao) | 看多 / 看空分头论证，裁决者收口 |
| [ai-hedge-fund](https://github.com/virattt/ai-hedge-fund) | 每个判断带结构化信号 + 置信度，可回测 |
| [ghostfolio](https://github.com/ghostfolio/ghostfolio) | X-ray：穿透底层暴露，找出隐性重叠 |
| [go-stock](https://github.com/ArvinLovegood/go-stock) | 资金 / 财务作为确定性证据喂 AI |

现状是：行情与资讯文本 → 一次 AI 调用 → Markdown → 人读，**没有任何一环可以被验证**。

目标是把它改成：

```
确定性证据层(簇1) ──> 多视角判断(簇3) ──> 结构化 Verdict(簇2) ──┬─> 卡片化渲染
            │                                                  ├─> N 日后自动对账 → 记分卡
            └──────────────> 对话式问答(簇4) <─────────────────┘
```

原则：**算得出的东西后端算**（穿透权重、重叠度、覆盖率、区间涨跌），AI 只做判断；判断必须结构化到能被未来的行情打分。

## 范围

标的范围仍是**基金 / ETF**。个股不升为一等公民，不引入 K 线、财务指标、AKShare。

四个簇按依赖顺序分批实施，每个阶段都能单独上线、单独验收：

```
簇1 穿透证据层 ──┬──> 簇3 多空辩论（辩论要有料可辩）
                 ├──> 簇4 对话式问答（要有结构化数据可问）
簇2 Verdict schema ──> 记分卡 + 报告卡片化 + 簇3 的输出契约
```

簇 2 的 schema 是簇 3 的输出契约，必须先于簇 3 落地，否则辩论产出仍是散文，记分卡接不上。

---

## 簇 1：基金持仓穿透与 X-ray

### 数据来源与它的硬限制

东财 F10 `FundArchivesDatas.aspx?type=jjcc`，返回一段 HTML 表格（已实测可用，`110022` 返回 2026-06-30 的 2 季报十大重仓）。

两条限制必须显示在界面上，不能藏起来：

1. **只有前十大重仓**，通常覆盖净值的 40–70%，不是完整持仓。
2. **季度滞后**，最新报告期可能是三个月前，中间的调仓看不见。

因此每张穿透卡片都要写「基于 2026-06-30 前十大重仓，覆盖净值 62%」。一个不写覆盖率的穿透视图会被读成完整持仓，而它不是。

行业归属需要股票 → 行业的映射。东财 `clist` 板块接口可用但成分股拉取在探测中被限流，**实现期需要一次 spike**；拿不到映射时行业视图整块不显示，并说明原因，而不是显示一个空环形图。

### Domain（纯计算，无 IO）

`domain/fund_holding.go`

```go
// FundHolding 是某只基金某个报告期的一条重仓记录。
type FundHolding struct {
    FundCode   string
    StockCode  string
    StockName  string
    WeightPct  float64 // 占该基金净值比例，0-100
    ReportDate string  // 报告期，YYYY-MM-DD
}

// FundPortfolio 是一只基金一个报告期的完整十大重仓。
type FundPortfolio struct {
    FundCode   string
    ReportDate string
    Holdings   []FundHolding
    CoveragePct float64 // Σ WeightPct，即这十条覆盖了净值的百分之多少
}
```

`domain/look_through.go`

- `LookThrough(portfolio Portfolio, portfolios map[string]FundPortfolio) LookThroughResult`
- 穿透后个股权重 = `Σ(基金持仓金额 × 该股占该基金净值比例 / 100) ÷ 组合总额`
- 重叠矩阵：任意两只基金的重仓股交集，及交集在组合中的合计权重
- 覆盖率：加权平均覆盖率 = `Σ(基金金额 × 该基金覆盖率) ÷ Σ 有穿透数据的基金金额`
- 未取到穿透数据的基金单独列出（`UncoveredFunds`），它们的金额不进分母

### X-ray 体检规则

| 规则 | 阈值 | 说明 |
|---|---|---|
| `stock_concentration` 穿透后单一个股过重 | > 10% | 买了 5 只基金，实际 18% 押在一只票上 |
| `fund_overlap` 双基金高重叠 | 交集权重 > 30% | 最值钱的一条：分散是假的 |
| `sector_concentration` 行业集中 | > 40% | 依赖行业映射，拿不到则整条规则不出现 |
| `stale_report` 数据陈旧 | 报告期距今 > 120 天 | 明说而不是假装新鲜 |
| `low_coverage` 覆盖率过低 | < 40% | 穿透结论本身不可靠时先说这一条 |

每条 finding 带 `severity`（info / warning）、`title`、`detail`、涉及的代码列表。规则命中与否由测试固定边界值。

### 接口与 UI

- `GET /api/portfolios/:id/look-through` — 返回 `LookThroughResult`
- 组合详情新增「穿透」标签页：覆盖率提示条 → X-ray findings → 穿透后个股条形图 → 重叠矩阵表 → 行业环形图（有映射时）
- 穿透结果同时注入组合分析的提示词。取不到时提示词明写「本次无穿透证据」并禁止编造，沿用板块资金流已有的做法。

### 缓存

季度数据，缓存 7 天，按 `fundCode` 分键。失败不缓存（与 `CachingSectorFlow` 一致）。批量拉取有并发上限（4）与整体预算（30s），超时的基金进 `UncoveredFunds` 而不是让整次穿透失败。

---

## 簇 2：结构化判断与准确率记分卡

### Domain

`domain/analysis_verdict.go`

```go
type VerdictAction string // add / trim / hold / watch / exit

type Verdict struct {
    ID            string
    RunID         string
    Code          string
    Name          string
    Action        VerdictAction
    Confidence    int    // 0-100
    HorizonDays   int    // 这个判断的评估窗口，默认 20 个交易日
    KeyAssumption string // 「这个判断在什么条件下会错」
    Rationale     string
    NavAtVerdict  float64 // 判断当时的累计净值，用于事后对账
    CreatedAt     time.Time
}
```

`KeyAssumption` 是刻意加的：一句「我凭什么这么说」比置信度数字更能在事后复盘时定位错在哪里。缺这个字段的 verdict 记 warning。

`NavAtVerdict` 必须在判断产生时就记下来。已有的推荐回测吃过这个亏——早期推荐没记净值，事后只能整批排除。

### 生成

复用既有的 `ai/*_structurer.go` 模式，新增 `ai/verdict_structurer.go`，走 `json_extract.go` 解析。openai_compatible 与 ACP 两条路径都适用（都只是发 prompt 收文本）。

**结构化解析失败不阻断整次分析**：保留 Markdown 报告，verdict 为空，记一条 warning。schema 是加分项，不能让它毁掉主产物。

### 记分卡

复用 `recommendation_backtest` 已经立好的口径纪律：第 N 根 K 线而非自然日、累计净值口径（`Data_ACWorthTrend`）、未到评估时点不出数、分母写在所有数字之前。

三条本簇新增的口径决策，由测试固定：

1. **`hold` 与 `watch` 不计入方向准确率。** 只对 `add` / `trim` / `exit` 打分。hold 没有方向，硬算会稀释出一个好看的准确率。它们仍然显示条数，只是不进分子分母。
2. **按置信度分桶**（0-59 / 60-79 / 80-100）。「高置信度的判断是不是真的更准」——这一列如果显示高置信度反而更差，说明 AI 在自信地胡说，比总准确率有用得多。样本 < 5 的桶显示条数但不显示比例。
3. **方向正确的定义**：`add` 后区间涨 > 0 为正确，`trim` / `exit` 后区间跌 < 0 为正确。恰好为 0 计入分母但两边都不算，并在 caveats 里说明。

### 接口与 UI

- `GET /api/analysis-runs/:runId/verdicts`
- `GET /api/verdict-scorecard?horizon=20&days=180`
- 报告页顶部新增结构化卡片区：action 徽章（红涨绿跌语义）+ 置信度条 + 关键假设，Markdown 全文降到下面
- 新页面 `/verdict-scorecard`：分母提示 → 总体方向准确率 → 置信度分桶表 → 按 action 拆分

---

## 簇 3：多空辩论

### 编排

`application/debate_orchestrator.go`，三轮串行：

1. **看多方** — 拿到全部证据（持仓、穿透、行情、资讯、资金流），只找支持持有 / 加仓的理由，要求给出具体证据而非情绪
2. **看空方** — 拿到同样的证据**加上看多方的论点**，逐条反驳，并指出看多方没提的风险
3. **裁决方** — 拿到双方论点，输出结构化 Verdict 列表 + Markdown 综述，**每个判断必须引用双方至少一条论点**

三轮的阶段进度走已有的异步任务 + SSE（`看多论证中` / `看空反驳中` / `裁决中`）。

### 成本与降级

- 做成组合分析的可选模式「深度分析」，**默认关闭**：3 倍 token、3 倍耗时
- 任一轮失败 → 退回单次分析，报告顶部标注「辩论第 N 轮失败，已退回常规分析」，不是整次失败
- 辩论产出的 verdict 与常规分析的 verdict 进同一张表，记分卡因此可以对比「辩论模式的判断是不是更准」——这是验证簇 3 到底值不值的唯一办法

### 存储

`analysis_run` 增加 `mode`（`standard` / `debate`）与 `debate_bull` / `debate_bear` 两段文本。UI 在报告页提供「辩论过程」折叠区，双栏对照。

---

## 簇 4：对话式问答与基金详情页

### 问答

不走 tool-calling（ACP 走 stdio，工具调用支持不可靠）。改为**上下文注入**：后端把该组合的结构化快照拼成上下文——持仓明细、穿透结果、最近一次分析的 verdict、相关资讯标题、绩效摘要——加上用户问题，单次调用。

硬约束写进提示词：**只能基于给定上下文回答，上下文里没有的数据要说「这个我没有数据」，不许编造**。这与项目在资金流、追高校验上已有的做法一致。

- 多轮：保留最近 6 轮对话，超出截断最早的
- 会话不落库（问答是一次性的探索，存下来只会变成一堆没人回看的记录）
- `POST /api/portfolios/:id/ask`，请求带 `question` 与 `history`

### 基金详情页

`/assets/:code`，把全站散落的信息汇到一处：

- 净值曲线（复用 `AssetTrendCard`）
- 我在哪些组合里持有它、各持多少
- 该基金的十大重仓与报告期
- 提到它的近期资讯
- 历史 AI 判断（该代码的 verdict 时间线，带事后对账结果）

入口：持仓表代码列、观察名单、基金发现推荐、穿透表，全部可点入。

---

## 错误处理（贯穿四个簇）

| 失败 | 处理 |
|---|---|
| 穿透取不到 | 卡片显示「未取到持仓数据」，AI 提示词明说本次无穿透证据 |
| 行业映射取不到 | 行业视图整块不显示 + 原因，不显示空图 |
| Verdict 解析失败 | 保留 Markdown，verdict 为空 + warning |
| 辩论某轮失败 | 退回单次分析 + 标注 |
| 记分卡无样本 | 显示「暂无已到评估时点的判断」+ 说明需要等多久，不显示 0% |
| 问答上下文缺数据 | AI 被要求明说缺什么 |

统一原则：**降级要说出来**，不能让缺失的数据看起来像是「结论就是这样」。

## 测试策略

沿用项目风格——口径由测试固定，而不是留给下一个改这段代码的人。

必测：

- 穿透权重计算、覆盖率加权、未覆盖基金不进分母
- 重叠矩阵的对称性与自身排除
- 五条 X-ray 规则的边界值
- `hold` / `watch` 不进准确率分母
- 置信度分桶的样本下限
- 区间涨跌恰好为 0 时的归类
- verdict 解析失败时分析仍然成功
- 辩论某轮失败时退回常规分析
- 问答提示词包含「不许编造」约束（源码扫描式不变量测试）

## 不做

- 个股一等公民（K 线、财务、AKShare）
- 真实下单、份额级成交模拟
- 问答会话持久化
- 全持仓穿透（数据源只有十大重仓，做不到）
