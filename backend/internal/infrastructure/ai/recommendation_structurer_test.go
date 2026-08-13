package ai

import (
	"context"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

// RecommendTargets is two calls now — decide, then explain — so the fake keeps
// both prompts. `system`/`user` stay pointed at the first (the decision), which
// is what every constraint assertion below is about; the write-up prompt is
// reachable as reportUser.
type fakeRecommendationGenerator struct {
	response   string
	reportText string
	system     string
	user       string
	reportUser string
	calls      int
}

func (f *fakeRecommendationGenerator) GenerateText(_ context.Context, systemPrompt string, userPrompt string, _ domain.AIConfig) (string, error) {
	f.calls++
	if f.calls == 1 {
		f.system, f.user = systemPrompt, userPrompt
		return f.response, nil
	}
	f.reportUser = userPrompt
	if f.reportText != "" {
		return f.reportText, nil
	}
	return "报告", nil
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
	if len(draft.Targets) != 1 || draft.Targets[0].Code != "510300" {
		t.Fatalf("unexpected draft: %+v", draft)
	}
	// The report comes from the second call, not from the decision JSON.
	if draft.Report != "报告" {
		t.Fatalf("report should come from the write-up call, got %q", draft.Report)
	}
	if !strings.Contains(generator.system, "只输出 JSON 对象") || !strings.Contains(generator.user, "只能推荐基金/ETF") {
		t.Fatalf("prompt did not include strict constraints: system=%q user=%q", generator.system, generator.user)
	}
}

// The borrowed research discipline rides in the prompt: top-down flow-first
// framing, a mandatory position judgment on anything being bought, the
// sell-side symmetry rule (a dip alone is not a sell), and no invented data.
func TestRecommendationStructurerPromptCarriesPositionDiscipline(t *testing.T) {
	generator := &fakeRecommendationGenerator{response: `{"targets":[]}`}
	structurer := NewRecommendationStructurerWithGenerator(generator)
	asOf := domain.MarketContext{AsOf: "2026-07-31 14:30", TopInflows: []domain.SectorFlow{{Name: "电子", MainInflowYi: 222.06}}}
	if _, err := structurer.RecommendTargets(context.Background(), domain.RecommendationInput{MarketContext: &asOf}, domain.AIConfig{}); err != nil {
		t.Fatalf("RecommendTargets: %v", err)
	}
	for _, want := range []string{"market_context", "追高", "超跌", "位置判断"} {
		if !strings.Contains(generator.user, want) {
			t.Fatalf("user prompt missing %q: %q", want, generator.user)
		}
	}
	// The market context itself must reach the model inside the payload.
	if !strings.Contains(generator.user, "2026-07-31 14:30") || !strings.Contains(generator.user, "电子") {
		t.Fatalf("market context not serialized into the prompt: %q", generator.user)
	}
	if !strings.Contains(generator.system, "编造") {
		t.Fatalf("system prompt missing no-invented-data rule: %q", generator.system)
	}
}

func TestRecommendationStructurerToleratesCodeFence(t *testing.T) {
	fenced := "```json\n{\"targets\":[{\"code\":\"510300\",\"name\":\"沪深300ETF\",\"target_weight\":0.3}],\"report\":\"报告\"}\n```"
	structurer := NewRecommendationStructurerWithGenerator(&fakeRecommendationGenerator{response: fenced})
	draft, err := structurer.RecommendTargets(context.Background(), domain.RecommendationInput{}, domain.AIConfig{})
	if err != nil {
		t.Fatalf("RecommendTargets: %v", err)
	}
	if len(draft.Targets) != 1 || draft.Targets[0].Code != "510300" {
		t.Fatalf("unexpected draft: %+v", draft)
	}
	// The report comes from the second call, not from the decision JSON.
	if draft.Report != "报告" {
		t.Fatalf("report should come from the write-up call, got %q", draft.Report)
	}
}

// The two things the model cannot infer on its own: that a pre-screened
// shortlist exists for sectors it does not hold, and how far each name has
// already moved today.
func TestRecommendationPromptExplainsNewSectorAndTodayChange(t *testing.T) {
	generator := &fakeRecommendationGenerator{response: `{"targets":[],"report":"","warnings":[]}`}
	pct := 2.5
	_, err := NewRecommendationStructurerWithGenerator(generator).RecommendTargets(context.Background(), domain.RecommendationInput{
		Quotes: []domain.AnalyzedHolding{{Code: "000001", TodayChangePct: &pct}},
		Rules:  domain.RulesForRiskProfile(domain.RiskProfileBalanced),
		NewSectorCandidates: []domain.SectorCandidateGroup{{
			IndustryKey: "yiyao", IndustryLabel: "医药医疗", PickReason: "资金回流",
			Candidates: []domain.IndustryCurationCandidate{{Code: "000002", Name: "医药基金"}},
		}},
	}, domain.AIConfig{})
	if err != nil {
		t.Fatalf("RecommendTargets: %v", err)
	}
	// The候选 payload itself must arrive...
	if !strings.Contains(generator.user, "000002") || !strings.Contains(generator.user, "医药医疗") {
		t.Fatalf("候选未进入 payload：%s", generator.user)
	}
	// ...and so must the rules that say what to do with it. Field names alone
	// prove nothing: they appear in the serialized payload no matter what the
	// instructions say.
	for _, want := range []string{
		"预先筛出", // new_sector_candidates 的语义说明
		"不得提出输入中不存在的代码",               // 候选缺失时的禁令
		"rules.max_new_sector_weight", // 探索仓上限
		"rules.chase_block_pct",       // 追高禁区
		"today_change_pct（当日位置",       // 位置判断要引用当日涨跌幅
	} {
		if !strings.Contains(generator.user, want) {
			t.Fatalf("prompt 缺少约束 %q：%s", want, generator.user)
		}
	}
}
