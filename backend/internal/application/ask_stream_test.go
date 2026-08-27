package application

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
)

// stubStreamingAskGenerator can hand the answer over in pieces.
type stubStreamingAskGenerator struct {
	stubAskGenerator
	pieces []string
}

func (s *stubStreamingAskGenerator) AskStream(_ context.Context, askCtx domain.AskContext,
	history []domain.AskTurn, question string, _ domain.AIConfig, onDelta func(string)) (string, error) {
	s.callCount++
	s.gotCtx, s.gotTurns, s.gotAsked = askCtx, history, question
	if s.err != nil {
		return "", s.err
	}
	joined := ""
	for _, piece := range s.pieces {
		joined += piece
		if onDelta != nil {
			onDelta(piece)
		}
	}
	return joined, nil
}

func TestAskServiceStreamPassesDeltasThrough(t *testing.T) {
	gen := &stubStreamingAskGenerator{pieces: []string{"最危险的是", "白酒指数。"}}
	service := askServiceWith(&gen.stubAskGenerator, func(args *AskServiceArgs) { args.Generator = gen })

	var got []string
	result, err := service.AskStream(context.Background(), "u1", AskCommand{
		PortfolioID: "p1", Question: "哪个持仓风险最大？",
	}, func(text string) { got = append(got, text) })
	if err != nil {
		t.Fatalf("AskStream: %v", err)
	}
	if len(got) != 2 || got[0] != "最危险的是" || got[1] != "白酒指数。" {
		t.Fatalf("deltas = %q, want each piece separately", got)
	}
	if result.Answer != "最危险的是白酒指数。" {
		t.Fatalf("Answer = %q, want the joined text", result.Answer)
	}
	if result.ContextNotes == nil {
		t.Fatal("ContextNotes must be assembled the same way the non-streaming path assembles them")
	}
}

// A generator that cannot stream still works, and its caller still gets one
// delta. This is what lets every existing AskGenerator fake stay as it is.
func TestAskServiceStreamFallsBackForANonStreamingGenerator(t *testing.T) {
	gen := &stubAskGenerator{answer: "整段答案"}
	service := askServiceWith(gen, nil)

	var got []string
	result, err := service.AskStream(context.Background(), "u1", AskCommand{
		PortfolioID: "p1", Question: "问题",
	}, func(text string) { got = append(got, text) })
	if err != nil {
		t.Fatalf("AskStream: %v", err)
	}
	if len(got) != 1 || got[0] != "整段答案" {
		t.Fatalf("deltas = %q, want exactly one carrying the whole answer", got)
	}
	if result.Answer != "整段答案" {
		t.Fatalf("Answer = %q", result.Answer)
	}
}

// Ask now delegates to AskStream with a nil callback. Its behaviour must not have
// moved: the non-streaming path is what every scheduled job still uses.
func TestAskStillAnswersWithoutAStream(t *testing.T) {
	gen := &stubAskGenerator{answer: "答案"}
	service := askServiceWith(gen, nil)

	result, err := service.Ask(context.Background(), "u1", AskCommand{PortfolioID: "p1", Question: "问题"})
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if result.Answer != "答案" || gen.callCount != 1 {
		t.Fatalf("Answer = %q calls = %d", result.Answer, gen.callCount)
	}
}

// An error must surface unchanged through the streaming path, and must not have
// produced a delta first — the HTTP layer decides between a real status code and
// an in-band error on exactly that distinction.
func TestAskServiceStreamReportsAnErrorWithoutAnyDelta(t *testing.T) {
	gen := &stubStreamingAskGenerator{stubAskGenerator: stubAskGenerator{err: errors.New("上游炸了")}}
	service := askServiceWith(&gen.stubAskGenerator, func(args *AskServiceArgs) { args.Generator = gen })

	calls := 0
	_, err := service.AskStream(context.Background(), "u1", AskCommand{
		PortfolioID: "p1", Question: "问题",
	}, func(string) { calls++ })
	if err == nil {
		t.Fatal("want the generator's error")
	}
	if calls != 0 {
		t.Fatalf("onDelta called %d times on a failed call, want 0", calls)
	}
}
