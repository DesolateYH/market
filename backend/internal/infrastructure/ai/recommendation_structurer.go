package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"market-backend/internal/domain"
)

type RecommendationStructurer struct {
	generator TextGenerator
}

func NewRecommendationStructurer() RecommendationStructurer {
	return NewRecommendationStructurerWithGenerator(NewAnalyzerDispatcher())
}

func NewRecommendationStructurerWithGenerator(generator TextGenerator) RecommendationStructurer {
	return RecommendationStructurer{generator: generator}
}

func (s RecommendationStructurer) RecommendTargets(ctx context.Context, input domain.RecommendationInput, config domain.AIConfig) (domain.RecommendationDraft, error) {
	systemPrompt := `你是一位有纪律、谨慎的基金/ETF组合调仓助手：先找证据，再下结论；先讲清逻辑，再给仓位。
所有判断只能依据输入数据，绝不编造或引用输入之外的行情数字。只输出 JSON 对象，不输出 Markdown、解释或代码块。`
	text, err := s.generator.GenerateText(ctx, systemPrompt, buildRecommendationTargetsPrompt(input), config)
	if err != nil {
		return domain.RecommendationDraft{}, err
	}
	var draft domain.RecommendationDraft
	if err := json.Unmarshal([]byte(extractJSONPayload(text)), &draft); err != nil {
		return domain.RecommendationDraft{}, fmt.Errorf("parse recommendation JSON: %w", err)
	}

	// The write-up is the second call and the expendable one: the targets above
	// are what the user acts on, so a failed report costs the explanation, not
	// the trades.
	report, err := s.generator.GenerateText(ctx, reportSystemPrompt,
		buildRecommendationReportPrompt(input, draft.Targets), config)
	if err != nil {
		draft.Warnings = append(draft.Warnings,
			"调仓理由报告生成失败，目标仓位仍然可用："+err.Error())
		return draft, nil
	}
	draft.Report = strings.TrimSpace(report)
	return draft, nil
}

const reportSystemPrompt = `你是一位有纪律、谨慎的基金/ETF组合调仓助手。目标仓位已经定好，你的任务只是把决策讲清楚。
所有陈述只能依据输入数据，绝不编造或引用输入之外的行情数字。输出 Markdown 正文，不要输出 JSON 或代码块。`

// trimForPrompt drops the raw net value series from the quotes before they are
// serialized.
//
// Neither prompt mentions net_value_trend: both judge position from
// today_change_pct, return_1m and return_3m, all scalars the server computed
// already. On the production book the series was 21.5KB — 30 daily points
// across 19 holdings — and better than half the payload once indented.
//
// This is a diet, not the fix for the hang. Size was briefly the suspect and
// the log refuted it: the ask endpoint pushes 82KB through the same agent and
// answers in ten seconds. Sending tens of KB the prompt never reads is still
// worth stopping on its own.
//
// The series is still fetched and still used — IndustryShortlistBuilder derives
// drawdown_from_recent_high_pct from it server-side before this runs, and the
// portfolio analysis prompt does reference it. It is dropped here and only here.
//
// The copy is not incidental: Profile is a pointer shared with the caller's
// quotes, and nilling the field in place would blank the series for whoever
// looks at it next, including the persisted run input.
func trimForPrompt(input domain.RecommendationInput) domain.RecommendationInput {
	trimmed := make([]domain.AnalyzedHolding, len(input.Quotes))
	copy(trimmed, input.Quotes)
	for i := range trimmed {
		if trimmed[i].Quote.Profile == nil || len(trimmed[i].Quote.Profile.NetValueTrend) == 0 {
			continue
		}
		profile := *trimmed[i].Quote.Profile
		profile.NetValueTrend = nil
		trimmed[i].Quote.Profile = &profile
	}
	input.Quotes = trimmed
	// The mix travels as slices and findings only. The per-code uncategorised
	// list is the longest part of it and answers a question the model is not
	// being asked; the classified share already carries "there is money here I
	// cannot see", which is the part that changes a decision.
	if input.IndustryMix != nil {
		mix := *input.IndustryMix
		mix.Uncategorized = nil
		if len(mix.Slices) > maxPromptIndustrySlices {
			mix.Slices = mix.Slices[:maxPromptIndustrySlices]
		}
		input.IndustryMix = &mix
	}
	// The ledger travels as the per-code cost position only. by_year answers a tax
	// question, not a target-weight one, and a book that has traded a hundred codes
	// over five years would ship a hundred lines the prompt cannot act on. Biggest
	// money first is the defensible cut: those are the positions a target weight is
	// about.
	if input.Ledger != nil {
		ledger := *input.Ledger
		ledger.ByYear = nil
		if len(ledger.ByCode) > maxPromptLedgerCodes {
			byCode := make([]domain.CodeBasis, len(ledger.ByCode))
			copy(byCode, ledger.ByCode)
			sort.SliceStable(byCode, func(i, j int) bool { return byCode[i].BuyAmount > byCode[j].BuyAmount })
			ledger.ByCode = byCode[:maxPromptLedgerCodes]
		}
		input.Ledger = &ledger
	}
	return input
}

// maxPromptLedgerCodes bounds the per-code ledger lines. Twenty covers a book
// bigger than any this app's holdings cap allows to be open at once, so the cut
// only ever drops positions that were closed long ago.
const maxPromptLedgerCodes = 20

// maxPromptIndustrySlices bounds the industry list. Slices are ordered biggest
// first, and a tail of sub-percent industries cannot change a rebalance.
const maxPromptIndustrySlices = 8

// The rebalance used to be one call that both decided and explained: strict
// JSON targets and a full Markdown report, inside one JSON string, under
// fourteen constraints. On the ACP provider that call stopped answering — one
// thought chunk, then silence until the stall watchdog fired, every run.
//
// Size was not the cause and the log proves it: the ask endpoint pushes 82KB
// through the same agent and answers in ten seconds, while this one hung at
// 33KB. What set it apart was being asked to do two different kinds of work at
// once — decide, which is structured and verifiable, and explain, which is
// prose — so it is now two calls that each do one.
//
// Splitting is also the cheaper failure: targets are the executable half, and a
// report that fails to generate now costs the explanation rather than the
// trades.
func buildRecommendationTargetsPrompt(input domain.RecommendationInput) string {
	payload, _ := json.MarshalIndent(trimForPrompt(input), "", "  ")
	return `请根据以下组合、行情、当日板块资金流向（market_context，可能缺失）和风险规则，自上而下给出目标仓位：先用 market_context 判断当日资金面与市场风格，再评估各持仓方向的景气与位置，最后给出目标仓位。
本次**只要目标仓位，不要写报告**。
约束：
1. 只能推荐基金/ETF，不要推荐个股、港股、美股或加密资产；
2. 输出字段必须为 targets, warnings 两个；不要输出 report 字段；
3. targets 每项字段为 code, name, target_weight, confidence, reason, risk_note, is_new；
4. target_weight 使用 0 到 1 的小数；
5. 不要输出买卖金额，买卖金额由系统计算；
6. 位置判断（硬性）：对每个加仓或新增标的，risk_note 必须同时给出两层位置——today_change_pct（当日位置，缺失表示未取到当日涨跌幅，需注明）与 return_1m/return_3m（中期位置），并归类「未追高」或「追高但有依据」（一句话写出依据）；近期已大涨且无持续上行依据的标的不得加仓，"近期涨得好"本身不构成加仓理由；
7. 卖出对称原则：不得仅因近期下跌或超跌而清仓减仓；只有"下跌 + 景气/资金/逻辑同步走坏"才建议调低权重，单纯超跌应保持权重并在 risk_note 中说明；
8. 新增标的必须是真实存在的场外基金或 ETF 的 6 位代码，不确定真实性时宁可不推（编造的代码会被系统校验剔除）；对输入中没有行情数据的新增标的，risk_note 需注明"输入中无该标的行情，请自行核实后再买入"；
9. reason 必须覆盖三要素：景气度/业绩证据、数据信号（区间收益、排名、资金面）、当前位置；只写"看好"不合格；
10. 不得承诺收益；
11. new_sector_candidates 是系统为「组合当前完全没有暴露的领域」预先筛出的真实候选基金（含区间收益、同类排名、规模、回撤与当日涨跌幅），每组的 pick_reason 是选中该方向的初步理由。你**可以但不必**从中选 1-2 只作为新增标的：这些标的的 target_weight 合计不得超过 rules.max_new_sector_weight，若候选都处在高位，宁可不选并在 warnings 中说明原因；
12. new_sector_candidates 缺失或为空时，不得提出输入中不存在的代码；此时只在现有持仓之间调整；
13. 当日涨幅已达到或超过 rules.chase_block_pct 的标的，不得给出高于其当前权重的目标仓位；达到 rules.chase_trim_pct 的标的即使加仓也要在 risk_note 里写明为什么今天买而不是等回落；
14. industry_mix 是穿透基金后组合**已经**落在各行业上的钱（slices[].weight_pct 的分母是全部持仓金额，不是已归类的部分；findings 里已经标出超阈值的行业）。对 findings 里已被标为集中的行业，不得再加仓，除非在 risk_note 里写明为什么这次要加；挑新增标的时优先避开这些行业。classified_amount / total_amount 之外的钱是**看不见**而不是没有暴露，不得据此断言"该行业没有暴露"。industry_mix 缺失时不要对行业集中度下任何结论，也不要按基金名称推断其行业方向。
15. ledger 是这个组合已经发生的交易按代码汇总：by_code[].buy_amount / sell_amount 是累计买卖金额，by_code[].realized_pnl 是已经落袋的盈亏，by_code[].remaining_cost 是还持有部分的成本，net_invested 是净投入（只看现金，永远算得出来）。**realized_pnl 或 remaining_cost 缺失表示无法摊销成本、结果未知，绝不等于 0**。可以用它判断成本位置、是否已经反复交易同一标的、以及某个新增候选是不是刚被卖掉的东西；给出与历史相反的动作时请在 risk_note 里说明。这是历史，不得据此预测涨跌，也不得因为某标的过去亏过就把它排除在外。ledger 缺失即本次未提供交易流水，此时不要描述任何交易历史、成本来源或已实现盈亏，也不要用"你之前买在高位"这类说法支撑目标仓位。
16. confidence 是 0-100 的整数，表示你对这条目标仓位的把握。**必须按证据强弱拉开差距**：景气度、资金面、当前位置三类证据互相印证的给 80 以上；只有单一信号、或信号互相矛盾的给 60 以下。所有目标都给同一个数值，等于没有给。
17. track_record 是这个账号过去的调仓建议被真实净值结算出来的结果：accuracy_pct 是方向判对的比例，分母与口径写在 note 里；confidence_buckets 按低/中/高三档拆开，by_direction 按加仓/减仓拆开。它**只用于校准 confidence 这一个字段**：高置信度一档的准确率若低于低置信度一档，说明你以往最有把握的时候错得最多，这次给 80 以上必须更严格；某个方向的准确率明显偏低时，该方向的目标要更保守、置信度要更低。**不得把它当作对市场的预测**，不得因为历史准确率高就整体调高仓位或调低现金，也**不得在 reason/risk_note 里引用**它去支持或否定任何一只基金——它讲的是你的判断质量，不是任何标的的前景。样本不足的档位没有 accuracy_pct，那是"样本不够，无法判断"，不是 0，不要对它下结论。track_record.avg_excess_return_pct 是这些判断在扣掉同期沪深300 涨跌之后剩下的收益：准确率本身分不清「判断好」和「行情好」，牛市里每一次加仓都会被判对。它明显为负时，说明以往判对的那些其实没有跑赢直接持有大盘，本次给 80 以上的置信度必须更严格；它为正也不构成整体加仓的理由。缺失表示取不到指数区间，不是 0。track_record 缺失表示已结算的历史样本还不够，此时不要提及任何历史准确率。
18. market_context.index 是大盘（沪深300）当前的位置：close/date 是最新收盘与交易日，return_1m/3m/1y 是按交易日 bar 数算的区间涨跌（缺失表示历史不够长，不是没涨跌），drawdown_pct 是距 window_bars 根 bar 内最高收盘的回撤（0 表示就在高点），percentile_pct 是最新收盘在这段窗口里的分位（100 = 窗口新高，0 = 窗口新低）。**它决定同样的标的证据该给多重的仓位**：大盘在高分位且回撤接近 0 时，加仓与新增标的都要更克制、现金比例不应下调，且第 6 条的位置判断要连同大盘位置一起写；大盘深度回撤且处在低分位时，单只标的的下跌更可能是系统性的，第 7 条的"下跌 + 逻辑走坏"要分清这两者。drawdown_pct 与 percentile_pct 会给出不同方向的信号（长牛后刚回调 = 回撤浅但分位高；跌透后横盘 = 回撤深但分位低），此时以两者共同的含义为准，不要只引用其中一个。**不得据此预测指数点位**，也不得因为大盘位置高就整体清仓。market_context.index 缺失表示未取到大盘行情，此时不要对大盘位置下任何结论。

输入:
` + string(payload)
}

// buildRecommendationReportPrompt asks for the write-up once the decisions are
// already made, so the model explains a fixed set of targets instead of
// deciding and narrating in the same breath.
func buildRecommendationReportPrompt(input domain.RecommendationInput, targets []domain.RecommendationTarget) string {
	// The track record calibrates a decision, and the decisions are already made.
	// Left in, it becomes something to narrate — "本次建议的历史准确率为 41%" reads
	// as a claim about the holdings, built out of a fact about the model.
	input.TrackRecord = nil
	payload, _ := json.MarshalIndent(trimForPrompt(input), "", "  ")
	decided, _ := json.MarshalIndent(targets, "", "  ")
	return `以下目标仓位已经定好，请据此写一份 Markdown 报告。**不要改动目标仓位，也不要输出 JSON。**
报告依次包含：一句话结论、资金面与大盘（引用 market_context 时注明数据截止时间 as_of；缺失时明确写"未获取到当日资金面数据"，不得编造）、调仓逻辑、风险提示。
结尾固定免责声明：本建议由 AI 生成，仅供研究参考，不构成投资建议，市场数据可能延迟或不完整。
不得承诺收益，必须保留风险提示。系统会按 rules.chase_block_pct / chase_trim_pct 缩减或拦截买入，报告要与之一致，不要描述一笔会被拦下的买入。
引用 ledger 里的成本或已实现盈亏时，字段缺失表示无法摊销、结果未知，不得当作 0；ledger 缺失即本次未提供交易流水，此时不要提到任何交易历史。

已定目标仓位:
` + string(decided) + `

输入:
` + string(payload)
}
