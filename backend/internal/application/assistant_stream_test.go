package application

import (
	"context"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

// stubStreamingAssistantAsk hands the answer over in pieces, the way the real
// AskService does once an ACP agent starts writing.
type stubStreamingAssistantAsk struct {
	stubAssistantAsk
	pieces []string
}

func (s *stubStreamingAssistantAsk) AskStream(
	_ context.Context, _ string, cmd AskCommand, onDelta func(string),
) (AskResult, error) {
	s.gotCmd = cmd
	joined := ""
	for _, piece := range s.pieces {
		joined += piece
		if onDelta != nil {
			onDelta(piece)
		}
	}
	return AskResult{Answer: joined, ContextNotes: s.result.ContextNotes}, nil
}

/*
The deltas carry the answer; the notes do not.

answer() appends the snapshot's caveats to the reply after the model is done, so
「（覆盖 62%）」 exists only in the final result and never arrives as a delta. The
frontend replaces its streaming buffer with result.reply on done, which is why
that asymmetry is correct — and why it has to be pinned. Streaming the notes too
would render them twice.
*/
func TestTurnStreamStreamsTheAnswerButNotTheNotes(t *testing.T) {
	ask := &stubStreamingAssistantAsk{
		stubAssistantAsk: stubAssistantAsk{result: AskResult{ContextNotes: []string{"覆盖 62%"}}},
		pieces:           []string{"最危险的是", "白酒指数。"},
	}
	svc := NewAssistantService(AssistantServiceArgs{
		Portfolios: stubAssistantPortfolios{books: mainBook()},
		Router:     &stubRouter{route: AssistantRoute{Intent: IntentAsk, PortfolioID: "p1"}},
		Extractors: &stubExtractors{},
		Config:     stubAssistantConfig{},
		Ask:        ask,
		Now:        func() time.Time { return time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC) },
	})

	var got []string
	result, err := svc.TurnStream(context.Background(), "u1", AssistantTurnCommand{
		Message: "哪个持仓风险最大？",
	}, func(text string) { got = append(got, text) })
	if err != nil {
		t.Fatalf("TurnStream: %v", err)
	}
	if len(got) != 2 || got[0] != "最危险的是" || got[1] != "白酒指数。" {
		t.Fatalf("deltas = %q, want each piece of the answer separately", got)
	}
	for _, delta := range got {
		if strings.Contains(delta, "覆盖 62%") {
			t.Fatalf("a note leaked into a delta (%q); the frontend would render it twice", delta)
		}
	}
	if !strings.Contains(result.Reply, "最危险的是白酒指数。") || !strings.Contains(result.Reply, "覆盖 62%") {
		t.Fatalf("final reply must carry both the answer and the notes, got %q", result.Reply)
	}
}

// A proposal intent produces cards, not prose. Nothing must be streamed, or the
// drawer would show text under a turn that ends up rendering as a card.
func TestTurnStreamStreamsNothingForAProposalIntent(t *testing.T) {
	svc := turnService(
		&stubRouter{route: AssistantRoute{Intent: IntentAddTrade, PortfolioID: "p1"}},
		&stubExtractors{trades: []domain.TradeProposal{{
			Code: "110022", Side: "buy", TradeDate: "2026-08-20", Amount: 1000,
		}}},
		nil, mainBook(),
	)

	calls := 0
	if _, err := svc.TurnStream(context.Background(), "u1", AssistantTurnCommand{
		Message: "买了一千块 110022",
	}, func(string) { calls++ }); err != nil {
		t.Fatalf("TurnStream: %v", err)
	}
	if calls != 0 {
		t.Fatalf("onDelta called %d times for a proposal intent, want 0", calls)
	}
}

// Turn now delegates to TurnStream with a nil callback; its behaviour must not
// have moved.
func TestTurnDelegatesToTurnStream(t *testing.T) {
	ask := &stubAssistantAsk{result: AskResult{Answer: "答案"}}
	svc := turnService(
		&stubRouter{route: AssistantRoute{Intent: IntentAsk, PortfolioID: "p1"}},
		&stubExtractors{}, ask, mainBook(),
	)

	result, err := svc.Turn(context.Background(), "u1", AssistantTurnCommand{Message: "问题"})
	if err != nil {
		t.Fatalf("Turn: %v", err)
	}
	if result.Reply != "答案" {
		t.Fatalf("Reply = %q, want the non-streaming answer unchanged", result.Reply)
	}
}

// An account-wide question streams through the other port.
func TestTurnStreamStreamsAnAccountAnswer(t *testing.T) {
	ask := &stubStreamingAssistantAskAccount{pieces: []string{"一共赚了", "3200 元。"}}
	svc := NewAssistantService(AssistantServiceArgs{
		Portfolios: stubAssistantPortfolios{books: mainBook()},
		Router:     &stubRouter{route: AssistantRoute{Intent: IntentAskAccount}},
		Extractors: &stubExtractors{},
		Config:     stubAssistantConfig{},
		AskAccount: ask,
		Now:        func() time.Time { return time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC) },
	})

	var got []string
	result, err := svc.TurnStream(context.Background(), "u1", AssistantTurnCommand{
		Message: "我一共赚了多少？",
	}, func(text string) { got = append(got, text) })
	if err != nil {
		t.Fatalf("TurnStream: %v", err)
	}
	if len(got) != 2 || got[0] != "一共赚了" {
		t.Fatalf("deltas = %q", got)
	}
	if result.Reply != "一共赚了3200 元。" {
		t.Fatalf("Reply = %q", result.Reply)
	}
}

type stubStreamingAssistantAskAccount struct {
	stubAssistantAskAccount
	pieces []string
}

func (s *stubStreamingAssistantAskAccount) AskAccountStream(
	_ context.Context, _ string, cmd AskCommand, onDelta func(string),
) (AskResult, error) {
	s.gotCmd = cmd
	joined := ""
	for _, piece := range s.pieces {
		joined += piece
		if onDelta != nil {
			onDelta(piece)
		}
	}
	return AskResult{Answer: joined}, nil
}
