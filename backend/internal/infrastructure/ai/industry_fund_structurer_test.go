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
	gen := &fakeIndustryGenerator{response: `{"picks":[{"code":"161725","reason":"白酒龙头集中","risk_note":"单一行业波动","position_note":"距高点回撤 15%，未追高"}],"report":"# 报告","warnings":["仅供研究"]}`}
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
	if draft.Picks[0].PositionNote != "距高点回撤 15%，未追高" {
		t.Fatalf("position_note not parsed: %+v", draft.Picks[0])
	}
	if !strings.Contains(gen.system, "只输出 JSON") {
		t.Fatalf("system prompt missing JSON constraint: %q", gen.system)
	}
	if !strings.Contains(gen.system, "不编造") && !strings.Contains(gen.system, "绝不编造") {
		t.Fatalf("system prompt missing no-invented-data rule: %q", gen.system)
	}
	if !strings.Contains(gen.user, "只能从") || !strings.Contains(gen.user, "code") {
		t.Fatalf("user prompt missing whitelist constraint: %q", gen.user)
	}
}

// The borrowed research discipline rides in the prompt: a mandatory per-pick
// position judgment (追高 guard), three-part reasons, and an explicit rule
// against inventing 资金面 data when market_context is absent.
func TestIndustryFundStructurerPromptCarriesPositionDiscipline(t *testing.T) {
	gen := &fakeIndustryGenerator{response: `{"picks":[]}`}
	structurer := NewIndustryFundStructurerWithGenerator(gen)
	_, err := structurer.CurateFunds(context.Background(), domain.IndustryCurationInput{
		Industry: domain.Industry{Key: "bandaoti", Label: "半导体/芯片"},
	}, domain.AIConfig{})
	if err != nil {
		t.Fatalf("CurateFunds: %v", err)
	}
	for _, want := range []string{"position_note", "追高", "drawdown_from_recent_high_pct", "market_context", "三要素"} {
		if !strings.Contains(gen.user, want) {
			t.Fatalf("user prompt missing %q: %q", want, gen.user)
		}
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
