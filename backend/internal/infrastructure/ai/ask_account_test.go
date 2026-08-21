package ai

import (
	"context"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

func askAccountContext() domain.AskAccountContext {
	realized := 1930.0
	fee := 42.5
	return domain.AskAccountContext{
		Books: []domain.AskAccountBook{
			{Name: "核心组合", Amount: 60000, HoldingsCount: 3, RealizedPnL: &realized},
			{Name: "旧账户", Archived: true, Amount: 8000, HoldingsCount: 1},
		},
		LiveBookCount:     1,
		ArchivedBookCount: 1,
		HeldAmount:        60000,
		HoldingsCount:     3,
		RealizedPnL:       &realized,
		FeeTotal:          &fee,
		TradeCount:        12,
		Notes:             []string{"账户里有 1 本已归档组合"},
	}
}

func TestAskAccountPromptCarriesTheFiguresAndTheirCaveats(t *testing.T) {
	gen := &fakeAskGenerator{response: "答案"}
	answer, err := NewAskAnswererWithGenerator(gen).
		AskAccount(context.Background(), askAccountContext(), nil, "我一共交了多少手续费？", domain.AIConfig{})
	if err != nil {
		t.Fatalf("AskAccount: %v", err)
	}
	if answer != "答案" {
		t.Fatalf("answer = %q", answer)
	}
	if !strings.Contains(gen.user, "42.5") {
		t.Fatalf("手续费合计必须进 prompt，得到 %q", gen.user)
	}
	if !strings.Contains(gen.user, "已归档") {
		t.Fatalf("notes 必须进 prompt，否则模型不会说出限制：%q", gen.user)
	}
	if !strings.Contains(gen.user, "我一共交了多少手续费？") {
		t.Fatal("问题必须进 prompt")
	}
}

// The unknown-vs-zero rule is the one this context most needs: three of its money
// fields are pointers precisely so a gap cannot be printed as 0.
func TestAskAccountPromptDemandsUnknownNotZero(t *testing.T) {
	gen := &fakeAskGenerator{response: "答案"}
	if _, err := NewAskAnswererWithGenerator(gen).
		AskAccount(context.Background(), domain.AskAccountContext{}, nil, "赚了多少", domain.AIConfig{}); err != nil {
		t.Fatalf("AskAccount: %v", err)
	}
	if !strings.Contains(gen.system, "不等于 0") {
		t.Fatalf("系统提示必须要求把缺失当未知，得到 %q", gen.system)
	}
	if !strings.Contains(gen.system, "手续费已经算在落袋盈亏里面") {
		t.Fatalf("系统提示必须说明手续费不要重复扣，得到 %q", gen.system)
	}
	// The account context carries no quotes and no look-through, so answering a
	// sector or today's-move question from it would be invention.
	if !strings.Contains(gen.system, "没有行情") {
		t.Fatalf("系统提示必须说明这份上下文没有行情与穿透，得到 %q", gen.system)
	}
}

func TestAskAccountPromptCarriesPriorTurns(t *testing.T) {
	gen := &fakeAskGenerator{response: "答案"}
	if _, err := NewAskAnswererWithGenerator(gen).AskAccount(
		context.Background(), askAccountContext(),
		[]domain.AskTurn{{Question: "哪本账最大", Answer: "核心组合"}},
		"那第二呢", domain.AIConfig{},
	); err != nil {
		t.Fatalf("AskAccount: %v", err)
	}
	if !strings.Contains(gen.user, "哪本账最大") {
		t.Fatalf("历史轮次必须进 prompt，得到 %q", gen.user)
	}
}
