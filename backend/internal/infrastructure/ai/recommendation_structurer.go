package ai

import (
	"context"
	"encoding/json"
	"fmt"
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
	systemPrompt := `你是一个谨慎的基金/ETF组合调仓助手。只输出 JSON 对象，不输出 Markdown、解释或代码块。`
	userPrompt := buildRecommendationUserPrompt(input)
	text, err := s.generator.GenerateText(ctx, systemPrompt, userPrompt, config)
	if err != nil {
		return domain.RecommendationDraft{}, err
	}
	var draft domain.RecommendationDraft
	if err := json.Unmarshal([]byte(strings.TrimSpace(text)), &draft); err != nil {
		return domain.RecommendationDraft{}, fmt.Errorf("parse recommendation JSON: %w", err)
	}
	return draft, nil
}

func buildRecommendationUserPrompt(input domain.RecommendationInput) string {
	payload, _ := json.MarshalIndent(input, "", "  ")
	return `请根据以下组合、行情、资讯摘要和风险规则生成目标仓位。
约束：
1. 只能推荐基金/ETF，不要推荐个股、港股、美股或加密资产；
2. 输出字段必须为 targets, report, warnings；
3. targets 每项字段为 code, name, target_weight, reason, risk_note, is_new；
4. target_weight 使用 0 到 1 的小数；
5. 不要输出买卖金额，买卖金额由系统计算；
6. 不得承诺收益，必须保留风险提示。

输入:
` + string(payload)
}
