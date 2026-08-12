package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type stubAskGenerator struct {
	answer    string
	err       error
	gotCtx    domain.AskContext
	gotTurns  []domain.AskTurn
	gotAsked  string
	callCount int
}

func (s *stubAskGenerator) Ask(_ context.Context, askCtx domain.AskContext, history []domain.AskTurn,
	question string, _ domain.AIConfig) (string, error) {
	s.callCount++
	s.gotCtx, s.gotTurns, s.gotAsked = askCtx, history, question
	return s.answer, s.err
}

type stubAskConfig struct{ config domain.AIConfig }

func (s stubAskConfig) GetAIConfig(context.Context, string) (domain.AIConfig, error) {
	return s.config, nil
}
func (s stubAskConfig) GetSourceConfig(context.Context) (domain.SourceConfig, error) {
	return domain.DefaultSourceConfig(), nil
}

type stubAskQuotes struct{ failFor map[string]bool }

func (s stubAskQuotes) Quote(_ context.Context, code, _ string) (domain.AssetQuote, error) {
	if s.failFor[code] {
		return domain.AssetQuote{}, errors.New("上游超时")
	}
	return domain.AssetQuote{Code: code, Name: "基金" + code, Source: "stub"}, nil
}

type stubAskLookThrough struct{ result domain.LookThroughResult }

func (s stubAskLookThrough) LookThroughHoldings(context.Context, []domain.Holding) domain.LookThroughResult {
	return s.result
}

func validAIConfig() domain.AIConfig {
	return domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, APIKey: "k", BaseURL: "http://x"}
}

func askServiceWith(gen *stubAskGenerator, extra func(*AskServiceArgs)) *AskService {
	args := AskServiceArgs{
		Portfolios: &stubLookThroughPortfolios{portfolio: domain.Portfolio{
			ID: "p1", Name: "核心组合",
			Holdings: []domain.Holding{{Code: "110022", Amount: 6000}, {Code: "005827", Amount: 4000}},
		}},
		Quotes:    stubAskQuotes{},
		Config:    stubAskConfig{config: validAIConfig()},
		Generator: gen,
	}
	if extra != nil {
		extra(&args)
	}
	return NewAskService(args)
}

func TestAskBuildsTheSnapshotItAnswersFrom(t *testing.T) {
	gen := &stubAskGenerator{answer: "你的组合里 110022 占 60%。"}
	service := askServiceWith(gen, nil)

	result, err := service.Ask(context.Background(), "u1", AskCommand{PortfolioID: "p1", Question: "哪个占比最大？"})
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if result.Answer == "" {
		t.Fatal("答案未返回")
	}
	if gen.gotCtx.PortfolioName != "核心组合" || len(gen.gotCtx.Holdings) != 2 {
		t.Fatalf("上下文未装配持仓: %+v", gen.gotCtx)
	}
	if gen.gotCtx.Summary.TotalAmount != 10000 {
		t.Fatalf("总额期望 10000，得到 %.2f", gen.gotCtx.Summary.TotalAmount)
	}
	if gen.gotCtx.Holdings[0].Allocation != 0.6 {
		t.Fatalf("占比期望 0.6，得到 %.4f", gen.gotCtx.Holdings[0].Allocation)
	}
}

// "3 只取不到行情" leaves the reader unable to tell whether the one they asked
// about was among them.
func TestAskNamesTheHoldingsWithNoQuoteRatherThanCountingThem(t *testing.T) {
	gen := &stubAskGenerator{answer: "ok"}
	service := askServiceWith(gen, func(args *AskServiceArgs) {
		args.Quotes = stubAskQuotes{failFor: map[string]bool{"005827": true}}
	})

	result, err := service.Ask(context.Background(), "u1", AskCommand{PortfolioID: "p1", Question: "怎么样？"})
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	joined := strings.Join(result.ContextNotes, " ")
	if !strings.Contains(joined, "005827") {
		t.Fatalf("取不到行情的持仓应被点名，得到 %v", result.ContextNotes)
	}
	if !strings.Contains(strings.Join(gen.gotCtx.Notes, " "), "005827") {
		t.Fatal("同一条说明必须也进到给模型的上下文里，否则它不会说出来")
	}
}

func TestAskCarriesTheLookThroughCoverageCaveat(t *testing.T) {
	gen := &stubAskGenerator{answer: "ok"}
	service := askServiceWith(gen, func(args *AskServiceArgs) {
		args.LookThrough = stubAskLookThrough{result: domain.LookThroughResult{
			CoveredAmount: 10000, WeightedCoveragePct: 56.2, OldestReportDate: "2026-06-30",
			Stocks: []domain.LookThroughStock{{StockCode: "600519", Amount: 900, WeightPct: 9}},
		}}
	})

	if _, err := service.Ask(context.Background(), "u1", AskCommand{PortfolioID: "p1", Question: "底层持股？"}); err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if gen.gotCtx.LookThrough == nil {
		t.Fatal("穿透结果应进上下文")
	}
	if !strings.Contains(strings.Join(gen.gotCtx.Notes, " "), "56.2%") {
		t.Fatalf("覆盖率必须跟着穿透数据一起进上下文，得到 %v", gen.gotCtx.Notes)
	}
}

// Without the note the model treats the absence as "no exposure" rather than
// "not visible", and answers a sector question it has no basis for.
func TestAskSaysWhenThereIsNoLookThroughToAnswerFrom(t *testing.T) {
	gen := &stubAskGenerator{answer: "ok"}
	service := askServiceWith(gen, func(args *AskServiceArgs) {
		args.LookThrough = stubAskLookThrough{result: domain.LookThroughResult{}}
	})

	if _, err := service.Ask(context.Background(), "u1", AskCommand{PortfolioID: "p1", Question: "行业分布？"}); err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if !strings.Contains(strings.Join(gen.gotCtx.Notes, " "), "没有可用的基金持仓穿透数据") {
		t.Fatalf("缺穿透数据必须明说，得到 %v", gen.gotCtx.Notes)
	}
}

// The snapshot has to stay at the front of the prompt; an unbounded transcript
// would push it out and the answers would drift off the data.
func TestAskKeepsOnlyTheMostRecentTurns(t *testing.T) {
	gen := &stubAskGenerator{answer: "ok"}
	service := askServiceWith(gen, nil)

	history := []AskTurn{}
	for i := 0; i < MaxAskHistoryTurns+4; i++ {
		history = append(history, AskTurn{Question: "q", Answer: "a"})
	}
	history[len(history)-1] = AskTurn{Question: "最后一问", Answer: "最后一答"}

	if _, err := service.Ask(context.Background(), "u1",
		AskCommand{PortfolioID: "p1", Question: "那第二个呢", History: history}); err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if len(gen.gotTurns) != MaxAskHistoryTurns {
		t.Fatalf("对话轮次上限是 %d，得到 %d", MaxAskHistoryTurns, len(gen.gotTurns))
	}
	if gen.gotTurns[len(gen.gotTurns)-1].Question != "最后一问" {
		t.Fatal("保留的应是最近几轮，而不是最早几轮")
	}
}

func TestAskDropsHalfEmptyTurns(t *testing.T) {
	gen := &stubAskGenerator{answer: "ok"}
	service := askServiceWith(gen, nil)

	if _, err := service.Ask(context.Background(), "u1", AskCommand{
		PortfolioID: "p1", Question: "问",
		// A turn whose answer never arrived (the request failed) would otherwise
		// reach the model as a question the assistant ignored.
		History: []AskTurn{{Question: "有答的", Answer: "答"}, {Question: "没答的", Answer: "  "}},
	}); err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if len(gen.gotTurns) != 1 || gen.gotTurns[0].Question != "有答的" {
		t.Fatalf("半截对话应被丢掉，得到 %+v", gen.gotTurns)
	}
}

func TestAskRejectsAnEmptyOrOversizedQuestion(t *testing.T) {
	gen := &stubAskGenerator{answer: "ok"}
	service := askServiceWith(gen, nil)

	if _, err := service.Ask(context.Background(), "u1", AskCommand{PortfolioID: "p1", Question: "   "}); err == nil {
		t.Fatal("空问题应被拒绝")
	}
	long := strings.Repeat("问", MaxAskQuestionRunes+1)
	if _, err := service.Ask(context.Background(), "u1", AskCommand{PortfolioID: "p1", Question: long}); err == nil {
		t.Fatal("超长问题应被拒绝")
	}
	if gen.callCount != 0 {
		t.Fatalf("不合法的问题不应到达模型，实际调用 %d 次", gen.callCount)
	}
}

func TestAskRequiresAUsableAIConfig(t *testing.T) {
	gen := &stubAskGenerator{answer: "ok"}
	service := askServiceWith(gen, func(args *AskServiceArgs) {
		args.Config = stubAskConfig{config: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}}
	})

	_, err := service.Ask(context.Background(), "u1", AskCommand{PortfolioID: "p1", Question: "问"})
	if !errors.Is(err, domain.ErrInvalidAIConfig) {
		t.Fatalf("没有可用 AI 配置时应报配置错误，得到 %v", err)
	}
	if gen.callCount != 0 {
		t.Fatal("配置无效时不应调用模型")
	}
}

func TestAskPropagatesTheRepositoryError(t *testing.T) {
	wanted := errors.New("组合不存在")
	service := NewAskService(AskServiceArgs{
		Portfolios: &stubLookThroughPortfolios{err: wanted},
		Config:     stubAskConfig{config: validAIConfig()},
		Generator:  &stubAskGenerator{},
	})

	if _, err := service.Ask(context.Background(), "u1",
		AskCommand{PortfolioID: "gone", Question: "问"}); !errors.Is(err, wanted) {
		t.Fatalf("仓库错误应原样传出，得到 %v", err)
	}
}

type stubAskVerdicts struct{ byCode map[string][]domain.Verdict }

func (s stubAskVerdicts) ListByCode(_ context.Context, _, code string, _ int) ([]domain.Verdict, error) {
	return s.byCode[code], nil
}

func TestAskCarriesTheLatestVerdictPerHolding(t *testing.T) {
	gen := &stubAskGenerator{answer: "ok"}
	service := askServiceWith(gen, func(args *AskServiceArgs) {
		args.Verdicts = stubAskVerdicts{byCode: map[string][]domain.Verdict{
			"110022": {{Code: "110022", Action: domain.VerdictActionTrim, Confidence: 70, CreatedAt: time.Now()}},
		}}
	})

	if _, err := service.Ask(context.Background(), "u1",
		AskCommand{PortfolioID: "p1", Question: "上次分析怎么说的"}); err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if len(gen.gotCtx.LatestVerdicts) != 1 || gen.gotCtx.LatestVerdicts[0].Code != "110022" {
		t.Fatalf("最近一次判断应进上下文: %+v", gen.gotCtx.LatestVerdicts)
	}
}
