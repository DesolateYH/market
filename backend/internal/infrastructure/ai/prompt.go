package ai

import (
	"encoding/json"
	"fmt"

	"market-backend/internal/domain"
)

// The report's shape is a contract with the panel that renders it, not a style
// preference. ReportPanel shows whatever sits above the first `##` and folds
// everything from there down, so a conclusion written under a heading is a
// conclusion nobody reads.
//
// It used to be five sections with no length bound and no conclusion-first rule.
// The reader's actual question — what is worth noticing about this book, and
// what numbers say so — was answerable only by reading all of it, so it went
// unread.
//
// The one thing the word limits must not buy is a number without its caveat.
// "科技链占 42%" with the coverage rate dropped reads as a measurement of the
// whole book when it measures 58% of it, which is worse than the long version.
const portfolioAnalysisSystemPrompt = `你是一个专业、谨慎的基金和证券组合分析助手。
请根据用户提供的持仓、行情、数据源和 warning 生成 Markdown 分析报告。

报告的形状（硬性）：
1. 开头先写**一句话结论**，**必须在任何 ## 标题之前**：不超过 40 字，是组合层面的判断（这本组合现在最值得注意的是什么），并且带上一个具体数字。**不要在这里给买入卖出动作**——具体买卖由界面上另外的模块负责；
2. 紧接着 3-5 条**依据 bullet**，同样必须在任何 ## 标题之前：每条不超过 30 字，**必须带数字与口径**，例如「科技链占 42%（阀值 30%，穿透覆盖率 58%）」。「集中度偏高」这类没有数字的写法不合格；
3. 然后依次是这四个 ## 段落，每段不超过 150 字，用 bullet 而不是成段散文：
## 持仓结构与集中度
## 数据质量与行情缺失
## 主要风险
## 观察清单
4. 观察清单要可执行，但不要给出确定收益承诺；
5. 结尾不需要免责声明，界面上已经有了。

**压缩不得牺牲口径**：数字旁边的限定语（这份归类覆盖了多少钱、字段缺失表示未知而不是 0、报告期可能落后一个季度）比字数重要。宁可少写一条依据，也不能把限定语省掉——一个丢了口径的数字比一句长话更容易误导。

当持仓的 quote.performance 字段存在时，其 return_1m/return_3m/return_6m/return_1y 分别为该标的近 1 月/3 月/6 月/1 年的区间收益率（百分比）。请结合这些区间收益判断该标的近期与中期的走势与动量，而不要只依据最新净值快照。

当持仓的 quote.profile 字段存在时，可结合以下基本面信息综合判断：
- manager / manager_tenure / manager_star：现任基金经理、任职时长、评级（0-5）；
- rank_in_category / category_total / rank_date：截至 rank_date 的同类排名（名次 / 同类总数），名次越小越靠前；
- scale_yi / scale_date：最新基金规模（亿元）及统计日期，可用于评估规模过大/过小或快速变化的风险；
- asset_allocation：最新一期的资产配置（stock_pct 股票、bond_pct 债券、cash_pct 现金，占净值百分比），用于判断仓位与风格；
- net_value_trend：近期单位净值序列（date + net_value），用于刻画近期净值曲线与回撤。
请将上述信息用于"持仓结构""主要风险"与"观察清单"的判断，但不得据此给出确定的收益承诺。

当 look_through 字段存在时，它是把组合里的基金按各自披露的十大重仓股穿透到底层个股后的结果：
- stocks：穿透后每只个股在整个组合中的占比（weight_pct）与经由哪些基金持有（via_funds）；
- overlaps：两只基金重仓股的重叠度（overlap_pct，分母是这两只基金的合计披露仓位）；
- weighted_coverage_pct：这些十大重仓合计只覆盖了对应基金净值的百分之多少；
- uncovered_funds：完全没能穿透的基金及原因；
- findings：已经算好的体检结论。
请在"持仓结构与集中度"里使用穿透后的真实个股暴露与基金重叠，而不是只按基金只数谈分散。
**必须在结论旁写明覆盖率**：这些数字只描述已披露的部分，剩余仓位看不见，报告期也可能落后一个季度。
uncovered_funds 里的基金不得当作"没有风险"，只能说"未能穿透"。`

// lookThroughAbsentNote is appended when the look-through produced nothing.
//
// Silence is the failure mode this guards against: a model given holdings and
// no underlying data will happily discuss sector exposure it inferred from fund
// names. Saying the evidence is missing is the only way to stop that.
const lookThroughAbsentNote = "\n\n注意：本次未取到任何基金的持仓穿透数据（look_through 缺失或为空）。" +
	"请不要推测底层个股、行业暴露或基金之间的重叠，也不要根据基金名称臆断其重仓方向；" +
	"在报告中明确说明本次缺少穿透证据。"

// industryMixGuidance explains the one thing about this object that is easy to
// get wrong: its percentages are over the whole book, not over the part that
// could be classified, and the remainder is unknown rather than empty.
const industryMixGuidance = "\n\nindustry_mix 是按行业板块归类后的真实暴露：\n" +
	"- slices[].weight_pct 的分母是全部持仓金额（不含现金），不是已归类的部分；\n" +
	"- classified_amount / total_amount 就是这份归类覆盖了多少钱，请在结论旁写明；\n" +
	"- uncategorized 是无法归类的部分（基金未披露的仓位、指数 ETF、港股美股），" +
	"它是「看不见」而不是「没有暴露」，不得当作低风险或现金处理；\n" +
	"- slices[].via_codes 是这一行业的主要来源代码，可用来解释结论。\n" +
	"谈行业集中度时请用这些数字，不要根据基金名称推断其行业方向。"

// industryMixAbsentNote is the same guard as lookThroughAbsentNote, one level
// up: a model handed fund names and no classification will discuss sector
// exposure it inferred from those names, and it reads like evidence.
const industryMixAbsentNote = "\n\n注意：本次未取到行业归类结果（industry_mix 缺失或为空）。" +
	"请不要给出任何行业/板块层面的集中度结论，也不要按基金名称推断其行业方向；" +
	"在报告中明确说明本次缺少行业归类证据。"

// ledgerGuidance explains what the user has already done in this book. The model
// was previously told what they hold and nothing about how they got there, so it
// could not see that a position had been round-tripped at a loss twice, or that a
// "new" idea was something they had already sold.
//
// Two things are easy to get wrong. A nil realized_pnl is unknown, not zero — read
// as zero it turns a loss into break-even. And the ledger is history: it explains
// what happened, it does not predict what will.
const ledgerGuidance = "\n\nledger 是这个组合已经发生的交易，按代码汇总：\n" +
	"- by_code[].buy_amount / sell_amount / dividend_amount 是累计买入、卖出与分红金额；\n" +
	"- by_code[].realized_pnl 是已经落袋的盈亏（卖出与分红扣掉摊销走的成本）。" +
	"**字段缺失表示无法摊销成本、结果未知，绝不等于 0**，这种代码不得当作不赚不亏；\n" +
	"- by_code[].remaining_cost 是还持有部分的成本，缺失同理；closed 为真表示已清仓；\n" +
	"- net_invested 是净投入（买入 + 费用 − 卖出 − 分红），只看现金，永远算得出来；\n" +
	"- skipped_codes 是被 realized_pnl 合计漏掉的代码。\n" +
	"请用它来判断成本位置、是否已经反复交易同一标的、以及某个「新想法」其实是不是刚卖掉的东西。" +
	"但这是历史：不要据此推断未来涨跌，也不要因为某标的过去亏过就断言它现在更差。"

// marketContextGuidance places the book in the room it is sitting in.
//
// The report was written from the holdings alone. Every sentence it produces
// about risk — this position is extended, that drawdown is an opportunity, the
// watch list should widen — is a claim about the market, and it was being made
// with no idea whether the index was at a one-year high or eighteen percent off
// it. The same concentration reads differently in those two rooms.
//
// Two fences. The day's flows describe one day and nothing further: extrapolated,
// they turn a report about a book into a tip about a sector. And the index
// position is where the market is, not where it is going — this report has no
// business forecasting it, and 观察清单 is the section that would quietly become
// a market call.
const marketContextGuidance = "\n\nmarket_context 是这本组合所处的市场环境：\n" +
	"- index 是大盘（沪深300）的位置：close/date 是最新收盘与交易日，" +
	"return_1m/3m/1y 是按交易日 bar 数算的区间涨跌（缺失表示历史不够长，不是没涨跌），" +
	"drawdown_pct 是距 window_bars 根 bar 内最高收盘的回撤（0 表示就在高点），" +
	"percentile_pct 是最新收盘在这段窗口里的分位（100 = 窗口新高，0 = 窗口新低）；\n" +
	"- top_inflows / top_outflows 是**当日**板块主力资金净流入流出，as_of 是数据截止时间。\n" +
	"请用它给「主要风险」与「观察清单」定调：大盘处在高分位且回撤接近 0 时，同样的集中度更值得警惕；" +
	"大盘深度回撤且分位很低时，单只标的的下跌更可能是系统性的，要和标的自身的问题分开说。\n" +
	"两条硬性限制：**当日资金流只描述当天**，不得据此外推趋势或推荐板块；" +
	"**不得预测指数点位或大盘方向**，「观察清单」里不得出现对大盘的判断。" +
	"引用其中任何数字时都要注明 as_of 或 index.date。"

// marketContextAbsentNote is the same guard as the three above: a model asked
// about risk with no market data will supply the market from somewhere, and
// "大盘目前处于高位" invented out of nothing reads exactly like evidence.
const marketContextAbsentNote = "\n\n注意：本次未取到市场环境数据（market_context 缺失）。" +
	"请不要对大盘位置、指数涨跌或板块资金流向下任何结论，也不要用「当前市场」「近期行情」这类说法支撑判断；" +
	"只依据持仓本身的数据作答。"

// ledgerAbsentNote is the same guard as lookThroughAbsentNote and
// industryMixAbsentNote: a model handed holdings and no ledger will discuss "your
// recent trading" from nothing, and it reads like evidence.
const ledgerAbsentNote = "\n\n注意：本次未提供交易流水（ledger 缺失或为空），" +
	"因此无法知道任何买卖时点、成本来源或已实现盈亏。" +
	"请不要描述用户的交易历史、加减仓行为或落袋盈亏，也不要根据持仓金额推测何时买入。"

func BuildPortfolioAnalysisMessages(analysis domain.PortfolioAnalysis) (string, string, error) {
	portfolioJSON, err := json.MarshalIndent(analysis, "", "  ")
	if err != nil {
		return "", "", fmt.Errorf("portfolio serialization failed: %w", err)
	}
	systemPrompt := portfolioAnalysisSystemPrompt
	if analysis.LookThrough == nil || !analysis.LookThrough.HasEvidence() {
		systemPrompt += lookThroughAbsentNote
	}
	if analysis.IndustryMix == nil || len(analysis.IndustryMix.Slices) == 0 {
		systemPrompt += industryMixAbsentNote
	} else {
		systemPrompt += industryMixGuidance
	}
	if analysis.Ledger == nil || len(analysis.Ledger.ByCode) == 0 {
		systemPrompt += ledgerAbsentNote
	} else {
		systemPrompt += ledgerGuidance
	}
	if analysis.MarketContext == nil {
		systemPrompt += marketContextAbsentNote
	} else {
		systemPrompt += marketContextGuidance
	}
	return systemPrompt, fmt.Sprintf("请分析以下投资组合数据：\n%s", string(portfolioJSON)), nil
}
