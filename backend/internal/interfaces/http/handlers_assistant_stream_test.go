package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

// streamingAssistantUC hands the reply over in pieces before it returns.
type streamingAssistantUC struct {
	fakeAssistantUC
	pieces          []string
	failAfterPieces bool
}

func (f *streamingAssistantUC) TurnStream(_ context.Context, _ string,
	cmd application.AssistantTurnCommand, onDelta func(string)) (application.AssistantTurnResult, error) {
	f.turns++
	f.gotTurn = cmd
	joined := ""
	for _, piece := range f.pieces {
		joined += piece
		if onDelta != nil {
			onDelta(piece)
		}
	}
	if f.failAfterPieces {
		return application.AssistantTurnResult{}, errors.New("上游在中途断了")
	}
	if f.turnErr != nil {
		return application.AssistantTurnResult{}, f.turnErr
	}
	// The notes, like the real service, are only in the final reply.
	return application.AssistantTurnResult{
		Reply:     joined + "\n\n（覆盖 62%）",
		Proposals: []domain.Proposal{},
	}, nil
}

func postAssistantTurn(t *testing.T, uc AssistantUseCase) *httptest.ResponseRecorder {
	t.Helper()
	engine := newTestRouter(RouterArgs{
		AssistantHandler: NewAssistantHandler(uc),
		AllowedOrigins:   []string{"*"},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/assistant/turn",
		strings.NewReader(`{"message":"哪个持仓风险最大？","history":[]}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestAssistantTurnStreamsNDJSONWhenTheUseCaseCan(t *testing.T) {
	rec := postAssistantTurn(t, &streamingAssistantUC{pieces: []string{"最危险的是", "白酒指数。"}})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/x-ndjson" {
		t.Fatalf("Content-Type = %q", got)
	}
	lines := ndjsonLines(t, rec.Body.String())
	if len(lines) != 3 {
		t.Fatalf("got %d lines: %q", len(lines), rec.Body.String())
	}
	if lines[0]["text"] != "最危险的是" || lines[1]["text"] != "白酒指数。" {
		t.Fatalf("deltas = %v %v", lines[0], lines[1])
	}
	raw, err := json.Marshal(lines[2]["result"])
	if err != nil {
		t.Fatal(err)
	}
	var streamed application.AssistantTurnResult
	if err := json.Unmarshal(raw, &streamed); err != nil {
		t.Fatal(err)
	}
	// The reply carries the notes the deltas did not, so the client can replace its
	// buffer with it and end up with each part exactly once.
	if !strings.Contains(streamed.Reply, "最危险的是白酒指数。") || !strings.Contains(streamed.Reply, "覆盖 62%") {
		t.Fatalf("done.result.reply = %q", streamed.Reply)
	}
}

// The old one-shot JSON response for a use case that cannot stream. This is what
// keeps the two deploys independent.
func TestAssistantTurnKeepsPlainJSONWhenTheUseCaseCannotStream(t *testing.T) {
	rec := postAssistantTurn(t, &fakeAssistantUC{turnResult: application.AssistantTurnResult{
		Reply: "整段答案", Proposals: []domain.Proposal{},
	}})

	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	var result application.AssistantTurnResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("body is not the old shape: %v (%q)", err, rec.Body.String())
	}
	if result.Reply != "整段答案" {
		t.Fatalf("Reply = %q", result.Reply)
	}
}

func TestAssistantTurnKeepsTheStatusCodeForAFailureBeforeAnyDelta(t *testing.T) {
	rec := postAssistantTurn(t, &streamingAssistantUC{
		fakeAssistantUC: fakeAssistantUC{turnErr: domain.ErrInvalidAIConfig},
	})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
	var body errorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not the ordinary error shape: %v", err)
	}
	if body.Code != "INVALID_ARGUMENT" {
		t.Fatalf("code = %q", body.Code)
	}
}

func TestAssistantTurnReportsAFailureAfterTheFirstDeltaInBand(t *testing.T) {
	rec := postAssistantTurn(t, &streamingAssistantUC{
		pieces:          []string{"已经写了一半"},
		failAfterPieces: true,
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 — the header was already sent", rec.Code)
	}
	lines := ndjsonLines(t, rec.Body.String())
	if last := lines[len(lines)-1]; last["type"] != "error" || last["message"] == "" {
		t.Fatalf("last line = %v, want an error event with a message", last)
	}
}
