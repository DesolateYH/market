package ai

import (
	"context"
	"encoding/json"
	"fmt"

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
	userPrompt := buildRecommendationUserPrompt(input)
	text, err := s.generator.GenerateText(ctx, systemPrompt, userPrompt, config)
	if err != nil {
		return domain.RecommendationDraft{}, err
	}
	var draft domain.RecommendationDraft
	if err := json.Unmarshal([]byte(extractJSONPayload(text)), &draft); err != nil {
		return domain.RecommendationDraft{}, fmt.Errorf("parse recommendation JSON: %w", err)
	}
	return draft, nil
}

// trimForPrompt drops the raw net value series from the quotes before they are
// serialized.
//
// This prompt never mentions net_value_trend: it judges position from
// today_change_pct, return_1m and return_3m, all scalars the server computed
// already. The series was 30 points per holding and, once indented, more than
// half of an 81KB prompt — and 81KB is the size at which the ACP agent stops
// answering. Measured on the production book (2026-08-12): the 4.7KB sector
// call returned in 30s while the 81KB one emitted two protocol frames, zero
// report bytes, and went silent until the stall watchdog killed it. Every
// recommendation run had failed that way since the shortlist landed on 08-05.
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
	return input
}

func buildRecommendationUserPrompt(input domain.RecommendationInput) string {
	payload, _ := json.MarshalIndent(trimForPrompt(input), "", "  ")
	return `请根据以下组合、行情、当日板块资金流向（market_context，可能缺失）和风险规则，自上而下生成目标仓位：先用 market_context 判断当日资金面与市场风格，再评估各持仓方向的景气与位置，最后给出目标仓位。
约束：
1. 只能推荐基金/ETF，不要推荐个股、港股、美股或加密资产；
2. 输出字段必须为 targets, report, warnings；
3. targets 每项字段为 code, name, target_weight, reason, risk_note, is_new；
4. target_weight 使用 0 到 1 的小数；
5. 不要输出买卖金额，买卖金额由系统计算；
6. 位置判断（硬性）：对每个加仓或新增标的，risk_note 必须同时给出两层位置——today_change_pct（当日位置，缺失表示未取到当日涨跌幅，需注明）与 return_1m/return_3m（中期位置），并归类「未追高」或「追高但有依据」（一句话写出依据）；近期已大涨且无持续上行依据的标的不得加仓，"近期涨得好"本身不构成加仓理由；
7. 卖出对称原则：不得仅因近期下跌或超跌而清仓减仓；只有"下跌 + 景气/资金/逻辑同步走坏"才建议调低权重，单纯超跌应保持权重并在 report 中说明；
8. 新增标的必须是真实存在的场外基金或 ETF 的 6 位代码，不确定真实性时宁可不推（编造的代码会被系统校验剔除）；对输入中没有行情数据的新增标的，risk_note 需注明"输入中无该标的行情，请自行核实后再买入"；
9. reason 必须覆盖三要素：景气度/业绩证据、数据信号（区间收益、排名、资金面）、当前位置；只写"看好"不合格；
10. report 依次包含：一句话结论、资金面与大盘（引用 market_context 时注明数据截止时间 as_of；缺失时明确写"未获取到当日资金面数据"，不得编造）、调仓逻辑、风险提示，结尾固定免责声明：本建议由 AI 生成，仅供研究参考，不构成投资建议，市场数据可能延迟或不完整；
11. 不得承诺收益，必须保留风险提示；
12. new_sector_candidates 是系统为「组合当前完全没有暴露的领域」预先筛出的真实候选基金（含区间收益、同类排名、规模、回撤与当日涨跌幅），每组的 pick_reason 是选中该方向的初步理由。你**可以但不必**从中选 1-2 只作为新增标的：这些标的的 target_weight 合计不得超过 rules.max_new_sector_weight，若候选都处在高位，宁可不选并在 report 中说明原因；
13. new_sector_candidates 缺失或为空时，不得提出输入中不存在的代码；此时只在现有持仓之间调整；
14. 当日涨幅已达到或超过 rules.chase_block_pct 的标的，不得给出高于其当前权重的目标仓位；达到 rules.chase_trim_pct 的标的即使加仓也要在 risk_note 里写明为什么今天买而不是等回落。系统同样会按这两个阈值缩减或拦截买入，你的 report 必须与之一致，不要描述一笔会被拦下的买入。

输入:
` + string(payload)
}
