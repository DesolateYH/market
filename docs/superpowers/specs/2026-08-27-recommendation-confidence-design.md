# 调仓目标加置信度

2026-08-27

## 问题

调仓建议给出的每个目标仓位都长得一样确定。「加仓白酒到 15%」和「新增某只光伏 ETF 到 3%」，一个建立在三类证据互相印证之上，一个可能只有一个信号——但界面上它们并列着，读者无从分辨哪一笔该重仓押、哪一笔只是试探。

分析判断那条线（`analysis_verdict`）早就解决了这件事，而且解决得比「显示一个数字」更彻底：

```go
Confidence  int  `json:"confidence"`   // 0-100
```

它存在的理由写在 `VerdictScorecardPage.tsx:72`：

> The bucket table is the reason confidence is recorded at all: if the high band
> is less accurate than the low one, the model is confidently wrong, and an
> overall figure averages exactly that away.

配套的记分卡按三档拆分——低(0-59) / 中(60-79) / 高(80-100)，`MinConfidenceBucketSample = 5`，样本不足只给条数不给比例。**置信度是为了校准，不是为了装饰。**

`RecommendationTarget` 没有这个字段。

## 一个必须先讲清的事实：调仓建议没有结算机制

`RecommendationBacktestService.measure` 收的是 `domain.IndustryFundPick` —— 那套回测属于行业选基（FundDiscoveryPage），不是调仓建议。`RecommendationTarget` 的目标仓位从来没有被拿去和现实对过。

所以「按置信度拆分准确率」这张表没有现成的钩子可挂，本轮也不建它。

但有一件事拖不得，代码里已经写着教训：

```go
// NavAtVerdict is the cumulative net value when the judgement was made.
// Recorded at write time on purpose. The recommendation backtest learned this
// the hard way: picks made before entry-price capture existed can never be
// evaluated, and there is no way to recover the number afterwards.
```

`020_industry_pick_entry_nav.sql` 说的是同一件事：净值只在生成那一刻存在，行情快照随即被丢弃，第二天再读这条 run 已无法还原。

**今天不记入场净值，今天之后的所有调仓建议就永远校准不了。** 结算机制可以晚做，这个数字不能晚记。

## 目标

- 模型为每个目标仓位给出 0-100 的置信度，并按证据强弱**拉开差距**。
- 界面显示它，与分析判断那边长得一样。
- 每个通过校验的目标在写入时记下累计净值与其交易日，使将来可以结算。

## 非目标

- **不建结算任务、outcome 表、按档拆分的记分卡。** 下一轮。本轮只保证「今天开始记的数据将来算得出来」。
- **不加 `key_assumption`。** verdict 那边把它和置信度当一对加，但调仓目标已经有 `Reason`（景气证据 + 数据信号 + 当前位置，三要素）和 `RiskNote`（两层位置 + 追高归类）两个散文字段；目标仓位那次调用的提示词已背着 15 条约束，而它当初在 ACP 上完全不出声，正是因为被要求一次干太多事才拆成两次调用的。不够用再加。
- **不让置信度影响买入金额或可执行性。** 那是拿一个还没被校准过的自报数字去决定真钱。等记分卡告诉我们这个数字可信之后再谈。
- 不动带图路径、不动行业选基那条线的回测。

## 一、数据模型

```go
type RecommendationTarget struct {
	// …既有字段不变…

	// Confidence is how sure the model is about this target, 0-100.
	//
	// A pointer because absent and zero are different claims: every target
	// written before this field existed has no confidence at all, and 0 would
	// read as "no conviction whatsoever" — a statement the model never made.
	Confidence *int `json:"confidence,omitempty"`

	// EntryNav is the cumulative net value when this target was set, and
	// EntryNavDate the trading day it belongs to.
	//
	// Captured at write time because it cannot be recovered afterwards: the
	// quote snapshot is discarded once the run finishes. Nothing reads these
	// yet — the settlement that will is a later change — but a target written
	// without them can never be evaluated, so the cost of waiting is permanent
	// and the cost of writing them now is two columns.
	EntryNav     *float64 `json:"entry_nav,omitempty"`
	EntryNavDate string   `json:"entry_nav_date,omitempty"`
}
```

迁移 `027_recommendation_target_confidence.sql`：

```sql
ALTER TABLE recommendation_target ADD COLUMN confidence INTEGER;
ALTER TABLE recommendation_target ADD COLUMN entry_nav REAL;
ALTER TABLE recommendation_target ADD COLUMN entry_nav_date TEXT;
ALTER TABLE recommendation_target ADD COLUMN is_new_sector INTEGER NOT NULL DEFAULT 0;
```

前三列可空 = 未知。**绝不存 0** —— 沿用 020 的理由：`entry_nav` 存 0 比缺失更危险，0 会被当成真实价格去做除数，把一只无法评判的基金报成 +∞% 的神来之笔。历史行保持 NULL，将来结算时按「缺少入场净值」排除并说明原因。

第四列见第五节。

## 二、提示词

只改目标仓位那次调用（`buildRecommendationTargetsPrompt`）。

**字段清单**（约束 3）加上 `confidence`：

```
3. targets 每项字段为 code, name, target_weight, confidence, reason, risk_note, is_new；
```

**新增第 16 条约束**（现有约束编到 15），措辞搬 verdict 那边已经验证过的写法：

```
16. confidence 是 0-100 的整数，表示你对这条目标仓位的把握。**必须按证据强弱拉开差距**：
    景气度、资金面、当前位置三类证据互相印证的给 80 以上；只有单一信号、或信号互相
    矛盾的给 60 以下。所有目标都给同一个数值，等于没有给。
```

这条约束不是客套。`verdict_structurer.go:38` 写着：

> confidence must be spread. A model that answers 80 to everything makes the
> confidence buckets — the whole reason the field exists — useless.

**报告那次调用不加指令。** `buildRecommendationReportPrompt` 已经把定好的 targets 序列化进提示词，加了字段之后 confidence 自然可见；但明确要求它论述把握大小，只会引它重新讨论已经定好的仓位，而那次调用的第一条规矩就是「不要改动目标仓位」。

## 三、服务端：钳制与顺手抓净值

两件事都在 `validateTargets` 里，因为它已经拿到了需要的一切。

**钳制。** 超出 0-100 的值钳到边界。模型压根没给的留 `nil`。

没给的情况汇总成**一条** warning：`AI 有 N 只标的没给置信度`。不是每只一条——那会把 warnings 列表淹掉；但也不能静默，否则将来提示词一旦回退，这个字段会永远为空而没人发现。

**入场净值不需要新的网络请求。** `s.validator.ValidateFundOrETF(ctx, code, token)` 已经返回 `domain.AssetQuote`，其中：

- `AccumulatedNetValue string` —— 用**累计净值**而不是单位净值：单位净值在分红日按分红金额下跌，用它算收益会把一次分红读成一次亏损；累计净值与行情接口的 ACCNAV 同口径，可以直接相除。
- `Date string` —— 该净值所属的交易日。

解析失败或为空 → 两个字段都留 `nil` / 空串。

只有通过校验的目标才有 quote，因此也只有它们有净值。这是对的：没通过校验的目标不可执行，将来也不该进入结算样本。`s.validator == nil` 那条分支（仅测试用）同样没有 quote，留空。

## 四、UI

`ConfidenceBar` 现在是 `VerdictPanel.tsx` 里的局部函数。抽到 `frontend/src/components/ConfidenceBar.tsx`，两处共用——两个界面上的「置信度」必须长得一样，否则读者会以为它们是两种不同的东西。

`RecommendationTab.tsx` 里放在中间那一列的最前面，读起来是「这个判断，把握 NN：<理由>」。金额那一列不动：它回答的是「投多少钱」，不是「这个说法有多硬」。

**缺失时一个字都不渲染。** 绝不显示「置信度 0」——那是在替模型说一句它没说过的话。

## 五、顺手修掉一个静默丢数据的地方

`is_new_sector` 在 `validateTargets` 里算出来，然后**没有落库**：

- `replaceTargets` 的 INSERT 列清单里没有它；
- `targetsFor` 的 SELECT 里没有它；
- 迁移 006 建表时也没有这一列。

所以 `RecommendationTab.tsx:277` 那个「新领域」徽章只在生成后那一次响应里出现，重新打开这条 run 就消失了。

它正好落在本次要动的同一个 INSERT / SELECT / 迁移里，代价是三行。历史行默认 0 = 不显示徽章，与今天的行为完全一致，不制造任何新说法。

## 六、测试

**domain / repo**

- 缺失的 confidence 往返数据库一圈仍然是缺失，不是 0。这条是整个指针决定的全部理由。
- `entry_nav` / `entry_nav_date` 往返保真；缺失仍是缺失。
- `is_new_sector` 落库后能读回来（今天读不回来）。

**validateTargets**

- 超范围（-5 / 150）钳到 0 / 100。
- 模型没给 confidence 时留 nil，且 warnings 里恰好多出一条写明只数的汇总项。
- 从 validator 返回的 quote 里取到 `entry_nav` 与 `entry_nav_date`。
- quote 的累计净值为空或解析失败时，两个字段留空而**不是 0**。

**prompt**

- 字段清单含 `confidence`。
- 含「必须按证据强弱拉开差距」那条约束。

**前端**

- 有值时渲染数字与进度条。
- 无值时一个字都不渲染（断言 `置信度` 这三个字不在文档里）。
- 抽出的 `ConfidenceBar` 在 VerdictPanel 里行为不变。

## 已知局限

**一、这个数字本轮无法被检验。** 记分卡是下一轮。在那之前，界面上的置信度只是模型的自我报告，读者应当把它当作「模型认为」而不是「历史上准过」。这也是本轮不让它影响金额的原因。

**二、老的 run 永远没有置信度和入场净值。** 迁移只加列不回填，因为这两个数字都无法事后还原。它们会显示为空，而不是 0。
