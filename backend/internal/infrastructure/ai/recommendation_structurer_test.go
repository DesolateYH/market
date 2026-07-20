package ai

import (
	"context"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

type fakeRecommendationGenerator struct {
	response string
	system   string
	user     string
}

func (f *fakeRecommendationGenerator) GenerateText(_ context.Context, systemPrompt string, userPrompt string, _ domain.AIConfig) (string, error) {
	f.system = systemPrompt
	f.user = userPrompt
	return f.response, nil
}

func TestRecommendationStructurerParsesStrictJSON(t *testing.T) {
	generator := &fakeRecommendationGenerator{response: `{"targets":[{"code":"510300","name":"沪深300ETF","target_weight":0.3,"reason":"宽基配置","risk_note":"权益波动","is_new":true}],"report":"报告","warnings":["仅供研究"]}`}
	structurer := NewRecommendationStructurerWithGenerator(generator)
	draft, err := structurer.RecommendTargets(context.Background(), domain.RecommendationInput{
		Portfolio: domain.Portfolio{Name: "核心", CashAmount: 100},
		Rules:     domain.RiskRules{MinCashWeight: 0.08, MaxAssetWeight: 0.3, MaxDailyTurnoverWeight: 0.25, MinTradeAmount: 100},
	}, domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, APIKey: "key", BaseURL: "http://example.com"})
	if err != nil {
		t.Fatalf("RecommendTargets: %v", err)
	}
	if len(draft.Targets) != 1 || draft.Targets[0].Code != "510300" || draft.Report != "报告" {
		t.Fatalf("unexpected draft: %+v", draft)
	}
	if !strings.Contains(generator.system, "只输出 JSON 对象") || !strings.Contains(generator.user, "只能推荐基金/ETF") {
		t.Fatalf("prompt did not include strict constraints: system=%q user=%q", generator.system, generator.user)
	}
}

func TestRecommendationStructurerToleratesCodeFence(t *testing.T) {
	fenced := "```json\n{\"targets\":[{\"code\":\"510300\",\"name\":\"沪深300ETF\",\"target_weight\":0.3}],\"report\":\"报告\"}\n```"
	structurer := NewRecommendationStructurerWithGenerator(&fakeRecommendationGenerator{response: fenced})
	draft, err := structurer.RecommendTargets(context.Background(), domain.RecommendationInput{}, domain.AIConfig{})
	if err != nil {
		t.Fatalf("RecommendTargets: %v", err)
	}
	if len(draft.Targets) != 1 || draft.Targets[0].Code != "510300" || draft.Report != "报告" {
		t.Fatalf("unexpected draft: %+v", draft)
	}
}
