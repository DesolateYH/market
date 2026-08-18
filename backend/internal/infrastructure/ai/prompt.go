package ai

import (
	"encoding/json"
	"fmt"

	"market-backend/internal/domain"
)

const portfolioAnalysisSystemPrompt = `你是一个专业、谨慎的基金和证券组合分析助手。
请根据用户提供的持仓、行情、数据源和 warning 生成 Markdown 分析报告。
必须包含：
1. 当前持仓结构与集中度；
2. 数据质量与行情缺失说明；
3. 主要风险；
4. 可执行的观察清单，但不要给出确定收益承诺；
5. 固定免责声明：本报告由 AI 生成，仅供研究参考，不构成投资建议，市场数据可能延迟或不完整。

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
	return systemPrompt, fmt.Sprintf("请分析以下投资组合数据：\n%s", string(portfolioJSON)), nil
}
