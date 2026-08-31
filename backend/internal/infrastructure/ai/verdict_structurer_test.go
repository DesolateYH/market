package ai

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

type fakeVerdictGenerator struct {
	response string
	err      error
	system   string
	user     string
}

func (f *fakeVerdictGenerator) GenerateText(_ context.Context, systemPrompt, userPrompt string, _ domain.AIConfig) (string, error) {
	f.system, f.user = systemPrompt, userPrompt
	return f.response, f.err
}

func sampleAnalysis() domain.PortfolioAnalysis {
	return domain.PortfolioAnalysis{
		Report: "# 报告\n白酒动销偏弱。",
		Holdings: []domain.AnalyzedHolding{
			{Code: "110022", Amount: 10000, Allocation: 1, Quote: domain.AssetQuote{Code: "110022", Name: "易方达消费行业股票"}},
		},
	}
}

func TestVerdictStructurerParsesStrictJSON(t *testing.T) {
	gen := &fakeVerdictGenerator{response: `{"verdicts":[{"code":"110022","name":"易方达消费行业股票","action":"trim","confidence":72,"horizon_days":20,"key_assumption":"白酒三季度动销不及预期","rationale":"近 3 月跑输同类，资金面持续净流出"}]}`}
	structurer := NewVerdictStructurerWithGenerator(gen)

	drafts, err := structurer.Verdicts(context.Background(), sampleAnalysis(), nil,
		domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, APIKey: "k", BaseURL: "http://x"})
	if err != nil {
		t.Fatalf("Verdicts: %v", err)
	}
	if len(drafts) != 1 {
		t.Fatalf("期望 1 条判断，得到 %d", len(drafts))
	}
	got := drafts[0]
	if got.Code != "110022" || got.Action != domain.VerdictActionTrim || got.Confidence != 72 {
		t.Fatalf("解析结果不对: %+v", got)
	}
	if got.KeyAssumption != "白酒三季度动销不及预期" {
		t.Fatalf("关键假设未解析: %+v", got)
	}
}

func TestVerdictStructurerToleratesAFencedCodeBlock(t *testing.T) {
	gen := &fakeVerdictGenerator{response: "```json\n{\"verdicts\":[{\"code\":\"110022\",\"action\":\"hold\",\"confidence\":50}]}\n```"}
	structurer := NewVerdictStructurerWithGenerator(gen)

	drafts, err := structurer.Verdicts(context.Background(), sampleAnalysis(), nil, domain.AIConfig{})
	if err != nil {
		t.Fatalf("模型习惯性加代码围栏，应能剥掉: %v", err)
	}
	if len(drafts) != 1 || drafts[0].Action != domain.VerdictActionHold {
		t.Fatalf("解析结果不对: %+v", drafts)
	}
}

func TestVerdictStructurerReportsAParseFailure(t *testing.T) {
	gen := &fakeVerdictGenerator{response: "抱歉，我无法完成这个请求。"}
	structurer := NewVerdictStructurerWithGenerator(gen)

	if _, err := structurer.Verdicts(context.Background(), sampleAnalysis(), nil, domain.AIConfig{}); err == nil {
		t.Fatal("解析不出 JSON 时必须报错，调用方据此保留报告并记 warning")
	}
}

func TestVerdictStructurerPropagatesTheGeneratorError(t *testing.T) {
	wanted := errors.New("上游 429")
	structurer := NewVerdictStructurerWithGenerator(&fakeVerdictGenerator{err: wanted})

	if _, err := structurer.Verdicts(context.Background(), sampleAnalysis(), nil, domain.AIConfig{}); !errors.Is(err, wanted) {
		t.Fatalf("上游错误应原样传出，得到 %v", err)
	}
}

// These four constraints are what make the output worth scoring. Without the
// spread requirement every verdict comes back at 80 and the confidence buckets
// measure nothing; without the falsifiability requirement key_assumption fills
// up with "市场向好", which no later data can check.
func TestVerdictPromptCarriesTheConstraintsThatMakeScoringPossible(t *testing.T) {
	gen := &fakeVerdictGenerator{response: `{"verdicts":[]}`}
	structurer := NewVerdictStructurerWithGenerator(gen)
	if _, err := structurer.Verdicts(context.Background(), sampleAnalysis(), nil, domain.AIConfig{}); err != nil {
		t.Fatalf("Verdicts: %v", err)
	}

	if !strings.Contains(gen.system, "只输出 JSON") {
		t.Fatalf("系统提示词缺少 JSON 约束: %q", gen.system)
	}
	if !strings.Contains(gen.system, "不得引入其中没有的信息") {
		t.Fatalf("系统提示词缺少禁止编造的约束: %q", gen.system)
	}
	for _, needle := range []string{
		"必须按证据强弱拉开差距",    // 否则置信度分桶毫无意义
		"可以被后续数据检验的具体陈述", // 否则关键假设无法复盘
		"交易日",      // 窗口单位必须与回测口径一致
		"不要为了显得果断", // 否则记分卡会被硬凑方向刷高
	} {
		if !strings.Contains(gen.user, needle) {
			t.Fatalf("用户提示词缺少约束 %q", needle)
		}
	}
	if !strings.Contains(gen.user, "110022") {
		t.Fatal("分析数据必须进到提示词里")
	}
}
