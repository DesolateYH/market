package ai

import (
	"context"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

type fakeIndustryGenerator struct {
	response string
	system   string
	user     string
}

func (f *fakeIndustryGenerator) GenerateText(_ context.Context, systemPrompt, userPrompt string, _ domain.AIConfig) (string, error) {
	f.system = systemPrompt
	f.user = userPrompt
	return f.response, nil
}

func TestIndustryFundStructurerParsesStrictJSON(t *testing.T) {
	gen := &fakeIndustryGenerator{response: `{"picks":[{"code":"161725","reason":"白酒龙头集中","risk_note":"单一行业波动"}],"report":"# 报告","warnings":["仅供研究"]}`}
	structurer := NewIndustryFundStructurerWithGenerator(gen)
	draft, err := structurer.CurateFunds(context.Background(), domain.IndustryCurationInput{
		Industry:   domain.Industry{Key: "baijiu", Label: "食品饮料/白酒"},
		Candidates: []domain.IndustryCurationCandidate{{Code: "161725", Name: "招商中证白酒指数C"}},
	}, domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, APIKey: "k", BaseURL: "http://x"})
	if err != nil {
		t.Fatalf("CurateFunds: %v", err)
	}
	if len(draft.Picks) != 1 || draft.Picks[0].Code != "161725" || draft.Report != "# 报告" {
		t.Fatalf("unexpected draft: %+v", draft)
	}
	if !strings.Contains(gen.system, "只输出 JSON") {
		t.Fatalf("system prompt missing JSON constraint: %q", gen.system)
	}
	if !strings.Contains(gen.user, "只能从") || !strings.Contains(gen.user, "code") {
		t.Fatalf("user prompt missing whitelist constraint: %q", gen.user)
	}
}

func TestIndustryFundStructurerRejectsBadJSON(t *testing.T) {
	structurer := NewIndustryFundStructurerWithGenerator(&fakeIndustryGenerator{response: "not json"})
	if _, err := structurer.CurateFunds(context.Background(), domain.IndustryCurationInput{}, domain.AIConfig{}); err == nil {
		t.Fatal("expected parse error, got nil")
	}
}

func TestIndustryFundStructurerToleratesCodeFence(t *testing.T) {
	fenced := "```json\n{\"picks\":[{\"code\":\"161725\",\"reason\":\"白酒龙头\",\"risk_note\":\"波动\"}],\"report\":\"# 报告\"}\n```"
	structurer := NewIndustryFundStructurerWithGenerator(&fakeIndustryGenerator{response: fenced})
	draft, err := structurer.CurateFunds(context.Background(), domain.IndustryCurationInput{}, domain.AIConfig{})
	if err != nil {
		t.Fatalf("CurateFunds: %v", err)
	}
	if len(draft.Picks) != 1 || draft.Picks[0].Code != "161725" || draft.Report != "# 报告" {
		t.Fatalf("unexpected draft: %+v", draft)
	}
}
