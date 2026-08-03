package ai

import (
	"context"
	"encoding/json"
	"fmt"

	"market-backend/internal/domain"
)

type IndustryFundStructurer struct {
	generator TextGenerator
}

func NewIndustryFundStructurer() IndustryFundStructurer {
	return NewIndustryFundStructurerWithGenerator(NewAnalyzerDispatcher())
}

func NewIndustryFundStructurerWithGenerator(generator TextGenerator) IndustryFundStructurer {
	return IndustryFundStructurer{generator: generator}
}

func (s IndustryFundStructurer) CurateFunds(ctx context.Context, in domain.IndustryCurationInput, config domain.AIConfig) (domain.IndustryCurationDraft, error) {
	systemPrompt := `你是一位有纪律、谨慎的基金研究员：先找证据，再下结论；先讲清逻辑，再给名单。
所有判断只能依据输入数据，绝不编造或引用输入之外的行情数字。只输出 JSON 对象，不要输出 Markdown、解释或代码块。`
	userPrompt := buildIndustryCurationUserPrompt(in)
	text, err := s.generator.GenerateText(ctx, systemPrompt, userPrompt, config)
	if err != nil {
		return domain.IndustryCurationDraft{}, err
	}
	var draft domain.IndustryCurationDraft
	if err := json.Unmarshal([]byte(extractJSONPayload(text)), &draft); err != nil {
		return domain.IndustryCurationDraft{}, fmt.Errorf("parse industry curation JSON: %w", err)
	}
	return draft, nil
}

func buildIndustryCurationUserPrompt(in domain.IndustryCurationInput) string {
	payload, _ := json.MarshalIndent(in, "", "  ")
	return `请从给定候选基金中，为「` + in.Industry.Label + `」行业精选 5 到 8 只优秀的基金。
约束：
1. 只能从 candidates 列表里挑选，code 必须与候选完全一致，不得编造或改写代码；
2. 输出字段必须为 picks, report, warnings；
3. picks 每项字段为 code, reason, risk_note, position_note；
4. position_note 为硬性字段（位置判断）：先用该候选的 return_1m（近1月涨幅）与 drawdown_from_recent_high_pct（距近期高点回撤，0 表示正处高点，缺失表示未知）描述当前位置，再归类为「未追高」或「追高但有依据」并用一句话写出依据；近期已大涨且给不出持续上行依据的候选不得入选——"近期涨幅大"本身不构成入选理由；
5. reason 必须同时覆盖三要素：景气度/业绩证据、数据信号（同类排名、基金经理、规模、资金面）、当前位置；只写"看好""优秀"不合格；
6. 结合候选的区间收益、同类排名、基金经理、规模综合判断，不要只看单期收益；回避信号：规模低于 0.5 亿（清盘风险）、规模超过 100 亿（调仓不灵活）、同类排名处于后四分之一——带这些信号的候选若仍入选，必须在 risk_note 中说明理由；
7. 存在 market_context 时，结合当日板块主力资金净流入/净流出判断该行业的资金面，并在 report 中给出资金面速览（注明数据截止时间 as_of，说明是否盘中数据）；market_context 缺失时明确写"未获取到当日资金面数据"，不得编造资金面信息；
8. 候选的某项数据为 0 或缺失时按"未知"处理并在 warnings 中说明，不得当作真实数值参与比较；
9. report 为整体说明（Markdown），依次包含：一句话结论、资金面与行业位置、精选逻辑与风险，结尾必须包含固定免责声明：本结果由 AI 生成，仅供研究参考，不构成投资建议，市场数据可能延迟或不完整；
10. 不得承诺收益，必须保留风险提示。

输入:
` + string(payload)
}
