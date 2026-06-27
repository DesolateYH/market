package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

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
	systemPrompt := `你是一个谨慎的基金研究助手。只输出 JSON 对象，不要输出 Markdown、解释或代码块。`
	userPrompt := buildIndustryCurationUserPrompt(in)
	text, err := s.generator.GenerateText(ctx, systemPrompt, userPrompt, config)
	if err != nil {
		return domain.IndustryCurationDraft{}, err
	}
	var draft domain.IndustryCurationDraft
	if err := json.Unmarshal([]byte(strings.TrimSpace(text)), &draft); err != nil {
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
3. picks 每项字段为 code, reason, risk_note；reason 说明为何优秀，risk_note 给出风险提示；
4. 结合候选的区间收益、同类排名、基金经理、规模综合判断，不要只看单期收益；
5. report 为整体说明（Markdown），结尾必须包含固定免责声明：本结果由 AI 生成，仅供研究参考，不构成投资建议，市场数据可能延迟或不完整；
6. 不得承诺收益，必须保留风险提示。

输入:
` + string(payload)
}
