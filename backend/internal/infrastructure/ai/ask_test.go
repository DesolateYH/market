package ai

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

type fakeAskGenerator struct {
	response string
	err      error
	system   string
	user     string
}

func (f *fakeAskGenerator) GenerateText(_ context.Context, systemPrompt, userPrompt string, _ domain.AIConfig) (string, error) {
	f.system, f.user = systemPrompt, userPrompt
	return f.response, f.err
}

func askContext() domain.AskContext {
	return domain.AskContext{
		PortfolioName: "核心组合",
		Holdings: []domain.AnalyzedHolding{
			{Code: "110022", Amount: 6000, Allocation: 0.6, Quote: domain.AssetQuote{Code: "110022", Name: "易方达消费"}},
		},
		Notes: []string{"穿透覆盖净值的 56.2%"},
	}
}

// A model handed a snapshot and a question will answer questions the snapshot
// cannot support — a sector breakdown inferred from fund names, an estimated
// return. Refusing is the behaviour it is least inclined to produce, so it is
// the one that has to be demanded.
func TestAskPromptDemandsRefusalOverInvention(t *testing.T) {
	gen := &fakeAskGenerator{response: "答案"}
	if _, err := NewAskAnswererWithGenerator(gen).
		Ask(context.Background(), askContext(), nil, "行业分布如何？", domain.AIConfig{}); err != nil {
		t.Fatalf("Ask: %v", err)
	}

	for _, needle := range []string{
		"这个我没有数据",           // 缺数据时的标准答复
		"不要根据基金名称推测它的持仓或行业", // 最容易被编出来的那一类
		"不要引用上下文之外的行情",      // 记忆里的行情比缺数据更危险
		"带上它的口径与时间",         // 数字必须连口径一起给
	} {
		if !strings.Contains(gen.system, needle) {
			t.Fatalf("系统提示词缺少约束 %q", needle)
		}
	}
}

func TestAskPromptCarriesTheContextAndTheQuestion(t *testing.T) {
	gen := &fakeAskGenerator{response: "答案"}
	if _, err := NewAskAnswererWithGenerator(gen).
		Ask(context.Background(), askContext(), nil, "哪个占比最大？", domain.AIConfig{}); err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if !strings.Contains(gen.user, "110022") || !strings.Contains(gen.user, "核心组合") {
		t.Fatal("组合快照必须进到用户消息里")
	}
	if !strings.Contains(gen.user, "56.2%") {
		t.Fatal("上下文里的口径说明必须一起送进去，否则模型不会引用它")
	}
	if !strings.Contains(gen.user, "哪个占比最大？") {
		t.Fatal("问题必须进到用户消息里")
	}
}

func TestAskPromptIncludesThePriorTurns(t *testing.T) {
	gen := &fakeAskGenerator{response: "答案"}
	history := []domain.AskTurn{{Question: "哪个最危险？", Answer: "110022 占 60%"}}

	if _, err := NewAskAnswererWithGenerator(gen).
		Ask(context.Background(), askContext(), history, "那第二个呢？", domain.AIConfig{}); err != nil {
		t.Fatalf("Ask: %v", err)
	}
	// "那第二个呢" is meaningless without the turn it refers back to.
	if !strings.Contains(gen.user, "哪个最危险？") || !strings.Contains(gen.user, "110022 占 60%") {
		t.Fatal("此前的对话必须带上，否则追问无从理解")
	}
}

func TestAskTrimsTheAnswer(t *testing.T) {
	gen := &fakeAskGenerator{response: "\n  答案  \n"}
	answer, err := NewAskAnswererWithGenerator(gen).
		Ask(context.Background(), askContext(), nil, "问", domain.AIConfig{})
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if answer != "答案" {
		t.Fatalf("首尾空白未清理，得到 %q", answer)
	}
}

func TestAskPropagatesTheGeneratorError(t *testing.T) {
	wanted := errors.New("上游 429")
	_, err := NewAskAnswererWithGenerator(&fakeAskGenerator{err: wanted}).
		Ask(context.Background(), askContext(), nil, "问", domain.AIConfig{})
	if !errors.Is(err, wanted) {
		t.Fatalf("上游错误应原样传出，得到 %v", err)
	}
}
