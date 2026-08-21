package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

type stubAskAccountGenerator struct {
	answer    string
	err       error
	gotCtx    domain.AskAccountContext
	gotTurns  []domain.AskTurn
	gotAsked  string
	callCount int
}

func (s *stubAskAccountGenerator) AskAccount(_ context.Context, acctCtx domain.AskAccountContext,
	history []domain.AskTurn, question string, _ domain.AIConfig) (string, error) {
	s.callCount++
	s.gotCtx, s.gotTurns, s.gotAsked = acctCtx, history, question
	return s.answer, s.err
}

type stubAskAccountBooks struct {
	books []domain.Portfolio
	err   error
}

func (s stubAskAccountBooks) List(context.Context, string) ([]domain.Portfolio, error) {
	return s.books, s.err
}

type stubAskAccountLedger struct {
	trades []domain.Trade
	err    error
}

func (s stubAskAccountLedger) ListByUser(context.Context, string) ([]domain.Trade, error) {
	return s.trades, s.err
}

func askAccountServiceWith(gen *stubAskAccountGenerator, extra func(*AskServiceArgs)) *AskService {
	shares := 100.0
	args := AskServiceArgs{
		Config:           stubAskConfig{config: validAIConfig()},
		AccountGenerator: gen,
		AllPortfolios: stubAskAccountBooks{books: []domain.Portfolio{
			{ID: "p1", Name: "核心组合", Holdings: []domain.Holding{
				{Code: "110022", Amount: 6000, CostAmount: 5000, HoldingGain: 1000},
			}},
			{ID: "p2", Name: "打新", Holdings: []domain.Holding{
				{Code: "005827", Amount: 4000, CostAmount: 4200, HoldingGain: -200},
			}},
		}},
		AccountTrades: stubAskAccountLedger{trades: []domain.Trade{
			{PortfolioID: "p1", Code: "000001", Side: domain.TradeSideBuy, Amount: 1000, Shares: &shares, Fee: 5, TradeDate: "2026-01-05"},
			{PortfolioID: "p1", Code: "000001", Side: domain.TradeSideSell, Amount: 1200, Shares: &shares, Fee: 2, TradeDate: "2026-02-05"},
		}},
	}
	if extra != nil {
		extra(&args)
	}
	return NewAskService(args)
}

// The whole point of the account scope: 「我一共交了多少手续费」 had no context to be
// answered from, so the assistant said it could not answer.
func TestAskAccountAnswersFromEveryBookAndTheWholeLedger(t *testing.T) {
	gen := &stubAskAccountGenerator{answer: "一共 7 元手续费。"}
	service := askAccountServiceWith(gen, nil)

	result, err := service.AskAccount(context.Background(), "u1", AskCommand{Question: "我一共交了多少手续费？"})
	if err != nil {
		t.Fatalf("AskAccount: %v", err)
	}
	if result.Answer == "" {
		t.Fatal("答案未返回")
	}
	if len(gen.gotCtx.Books) != 2 {
		t.Fatalf("上下文应含两本账，得到 %+v", gen.gotCtx.Books)
	}
	if gen.gotCtx.HeldAmount != 10000 {
		t.Fatalf("持有合计期望 10000，得到 %.2f", gen.gotCtx.HeldAmount)
	}
	if gen.gotCtx.FeeTotal == nil || *gen.gotCtx.FeeTotal != 7 {
		t.Fatalf("手续费合计期望 7，得到 %v", gen.gotCtx.FeeTotal)
	}
	// 落袋 193（1200−2 回款 − 1000+5 成本）+ 浮盈 800（+1000 与 −200）。
	if gen.gotCtx.RealizedPnL == nil || *gen.gotCtx.RealizedPnL != 193 {
		t.Fatalf("落袋期望 193，得到 %v", gen.gotCtx.RealizedPnL)
	}
	if gen.gotCtx.TotalPnL == nil || *gen.gotCtx.TotalPnL != 993 {
		t.Fatalf("总盈亏期望 993，得到 %v", gen.gotCtx.TotalPnL)
	}
	if gen.gotAsked != "我一共交了多少手续费？" {
		t.Fatalf("问题应原样传下去，得到 %q", gen.gotAsked)
	}
}

// A ledger read that failed must not be presented as an account with no trades:
// that answer sends the user off to record trades they already recorded.
func TestAskAccountDoesNotPassOffAFailedLedgerReadAsAnEmptyLedger(t *testing.T) {
	gen := &stubAskAccountGenerator{answer: "ok"}
	service := askAccountServiceWith(gen, func(args *AskServiceArgs) {
		args.AccountTrades = stubAskAccountLedger{err: errors.New("数据库超时")}
	})

	result, err := service.AskAccount(context.Background(), "u1", AskCommand{Question: "我一共赚了多少？"})
	if err != nil {
		t.Fatalf("AskAccount: %v", err)
	}
	// The books are still readable, so the turn is still worth answering.
	if gen.callCount != 1 {
		t.Fatalf("流水读不到不应放弃整轮，实际调用 %d 次", gen.callCount)
	}
	if gen.gotCtx.RealizedPnL != nil || gen.gotCtx.TotalPnL != nil {
		t.Fatalf("读失败时不应发布落袋/总盈亏，得到 %v/%v", gen.gotCtx.RealizedPnL, gen.gotCtx.TotalPnL)
	}
	joined := strings.Join(result.ContextNotes, " ")
	if !strings.Contains(joined, "没读出来") {
		t.Fatalf("读失败必须明说，得到 %v", result.ContextNotes)
	}
	if strings.Contains(joined, "没有任何交易流水") {
		t.Fatalf("读失败不能说成没有流水，得到 %v", result.ContextNotes)
	}
	if !strings.Contains(strings.Join(gen.gotCtx.Notes, " "), "没读出来") {
		t.Fatal("同一条说明必须也进到给模型的上下文里，否则它不会说出来")
	}
}

func TestAskAccountRejectsAnEmptyOrOversizedQuestion(t *testing.T) {
	gen := &stubAskAccountGenerator{answer: "ok"}
	service := askAccountServiceWith(gen, nil)

	if _, err := service.AskAccount(context.Background(), "u1", AskCommand{Question: "   "}); err == nil {
		t.Fatal("空问题应被拒绝")
	}
	long := strings.Repeat("问", MaxAskQuestionRunes+1)
	if _, err := service.AskAccount(context.Background(), "u1", AskCommand{Question: long}); err == nil {
		t.Fatal("超长问题应被拒绝")
	}
	if gen.callCount != 0 {
		t.Fatalf("不合法的问题不应到达模型，实际调用 %d 次", gen.callCount)
	}
}

func TestAskAccountRequiresAUsableAIConfig(t *testing.T) {
	gen := &stubAskAccountGenerator{answer: "ok"}
	service := askAccountServiceWith(gen, func(args *AskServiceArgs) {
		args.Config = stubAskConfig{config: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}}
	})

	_, err := service.AskAccount(context.Background(), "u1", AskCommand{Question: "问"})
	if !errors.Is(err, domain.ErrInvalidAIConfig) {
		t.Fatalf("没有可用 AI 配置时应报配置错误，得到 %v", err)
	}
	if gen.callCount != 0 {
		t.Fatal("配置无效时不应调用模型")
	}
}

// Without the books there is nothing for an account-wide answer to rest on, so
// this one does fail the turn rather than answering from an empty account.
func TestAskAccountPropagatesTheBookListError(t *testing.T) {
	wanted := errors.New("读不到组合")
	gen := &stubAskAccountGenerator{answer: "ok"}
	service := askAccountServiceWith(gen, func(args *AskServiceArgs) {
		args.AllPortfolios = stubAskAccountBooks{err: wanted}
	})

	if _, err := service.AskAccount(context.Background(), "u1",
		AskCommand{Question: "问"}); !errors.Is(err, wanted) {
		t.Fatalf("仓库错误应原样传出，得到 %v", err)
	}
	if gen.callCount != 0 {
		t.Fatal("读不到组合时不应调用模型")
	}
}

func TestAskAccountKeepsOnlyTheMostRecentTurns(t *testing.T) {
	gen := &stubAskAccountGenerator{answer: "ok"}
	service := askAccountServiceWith(gen, nil)

	history := []AskTurn{}
	for i := 0; i < MaxAskHistoryTurns+3; i++ {
		history = append(history, AskTurn{Question: "q", Answer: "a"})
	}
	if _, err := service.AskAccount(context.Background(), "u1",
		AskCommand{Question: "那第二个呢", History: history}); err != nil {
		t.Fatalf("AskAccount: %v", err)
	}
	if len(gen.gotTurns) != MaxAskHistoryTurns {
		t.Fatalf("对话轮次上限是 %d，得到 %d", MaxAskHistoryTurns, len(gen.gotTurns))
	}
}

// An account-wide question reaching a build with no account generator wired must
// say so rather than answering from nothing.
func TestAskAccountRefusesWhenNotWired(t *testing.T) {
	service := NewAskService(AskServiceArgs{Config: stubAskConfig{config: validAIConfig()}})
	if _, err := service.AskAccount(context.Background(), "u1", AskCommand{Question: "问"}); err == nil {
		t.Fatal("未接线时应报错，而不是给一个空账户的答案")
	}
}
