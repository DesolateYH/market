package ai

import (
	"context"
	"encoding/json"
	"fmt"

	"market-backend/internal/domain"
)

type SectorPickStructurer struct {
	generator TextGenerator
}

func NewSectorPickStructurer() SectorPickStructurer {
	return NewSectorPickStructurerWithGenerator(NewAnalyzerDispatcher())
}

func NewSectorPickStructurerWithGenerator(generator TextGenerator) SectorPickStructurer {
	return SectorPickStructurer{generator: generator}
}

// PickSectors asks which of the sectors a portfolio has no exposure to are
// worth exploring today. It deliberately stops at the sector: picking the fund
// is the next stage's job, working from a real candidate pool rather than from
// whatever codes the model remembers.
func (s SectorPickStructurer) PickSectors(ctx context.Context, in domain.SectorPickInput, config domain.AIConfig) (domain.SectorPickDraft, error) {
	systemPrompt := `你是一位克制的资产配置助手，只判断"当下值不值得为一个组合新增某个行业方向"。
所有判断只能依据输入数据，绝不编造或引用输入之外的行情数字。只输出 JSON 对象，不输出 Markdown、解释或代码块。`
	userPrompt := buildSectorPickUserPrompt(in)
	text, err := s.generator.GenerateText(ctx, systemPrompt, userPrompt, config)
	if err != nil {
		return domain.SectorPickDraft{}, err
	}
	var draft domain.SectorPickDraft
	if err := json.Unmarshal([]byte(extractJSONPayload(text)), &draft); err != nil {
		return domain.SectorPickDraft{}, fmt.Errorf("parse sector pick JSON: %w", err)
	}
	return draft, nil
}

func buildSectorPickUserPrompt(in domain.SectorPickInput) string {
	payload, _ := json.MarshalIndent(in, "", "  ")
	return `以下是某个投资组合已覆盖的领域、尚未覆盖的候选行业列表，以及当日板块资金流向（market_context，可能缺失）。请判断今天是否值得为该组合新增行业方向。
约束：
1. 输出字段为 picks 和 warnings；picks 每项字段为 key 和 reason；
2. key 必须来自 uncovered 列表中的 key，不得自造；
3. 最多选 2 个；没有值得新增的行业时必须返回空数组，不要为了凑数硬选；
4. reason 必须引用 market_context 的资金面证据或该行业的景气逻辑；market_context 缺失时不得编造资金流数字，只能给出逻辑层面的理由；
5. 不要输出基金代码、不要输出仓位，只选行业方向。

输入:
` + string(payload)
}
