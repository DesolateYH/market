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
	"market-backend/internal/infrastructure/repository"
)

// plainAskUseCase can only answer all at once — the shape every existing fake has.
type plainAskUseCase struct {
	result application.AskResult
	err    error
}

func (u plainAskUseCase) Ask(context.Context, string, application.AskCommand) (application.AskResult, error) {
	return u.result, u.err
}

// streamingAskUseCase hands the answer over in pieces before it returns.
type streamingAskUseCase struct {
	plainAskUseCase
	pieces []string
	// failAfterPieces makes the call fail once some text is already on the wire.
	failAfterPieces bool
}

func (u streamingAskUseCase) AskStream(_ context.Context, _ string, _ application.AskCommand,
	onDelta func(string)) (application.AskResult, error) {
	joined := ""
	for _, piece := range u.pieces {
		joined += piece
		if onDelta != nil {
			onDelta(piece)
		}
	}
	if u.failAfterPieces {
		return application.AskResult{}, errors.New("上游在中途断了")
	}
	if u.err != nil {
		return application.AskResult{}, u.err
	}
	return application.AskResult{Answer: joined, ContextNotes: u.result.ContextNotes}, nil
}

// thoughtAskUseCase hands over both reasoning and answer pieces before it
// returns — the shape that puts "thought" lines on the wire.
type thoughtAskUseCase struct {
	plainAskUseCase
	thoughts []string
	pieces   []string
}

func (u thoughtAskUseCase) AskStreamWithThought(_ context.Context, _ string, _ application.AskCommand,
	onDelta func(string), onThought func(string)) (application.AskResult, error) {
	for _, piece := range u.thoughts {
		if onThought != nil {
			onThought(piece)
		}
	}
	joined := ""
	for _, piece := range u.pieces {
		joined += piece
		if onDelta != nil {
			onDelta(piece)
		}
	}
	return application.AskResult{Answer: joined, ContextNotes: u.result.ContextNotes}, nil
}

// postAskTo drives the real router with an arbitrary use case, which the
// fakeAskUC-typed helper in handlers_ask_test.go cannot do.
func postAskTo(t *testing.T, useCase AskUseCase) *httptest.ResponseRecorder {
	t.Helper()
	engine := newTestRouter(RouterArgs{AskHandler: NewAskHandler(useCase), AllowedOrigins: []string{"*"}})
	req := httptest.NewRequest(http.MethodPost, "/api/portfolios/p1/ask",
		strings.NewReader(`{"question":"哪个风险最大？","history":[]}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestAskHandlerStreamsNDJSONWhenTheUseCaseCan(t *testing.T) {
	rec := postAskTo(t, (streamingAskUseCase{
		plainAskUseCase: plainAskUseCase{result: application.AskResult{ContextNotes: []string{"覆盖 62%"}}},
		pieces:          []string{"最危险的是", "白酒指数。"},
	}))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/x-ndjson" {
		t.Fatalf("Content-Type = %q", got)
	}
	lines := ndjsonLines(t, rec.Body.String())
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want two deltas and a done: %q", len(lines), rec.Body.String())
	}
	if lines[0]["text"] != "最危险的是" || lines[1]["text"] != "白酒指数。" {
		t.Fatalf("deltas = %v %v", lines[0], lines[1])
	}
	// The done line must be byte-identical to what the non-streaming endpoint
	// returns, because that is what lets the client's success path stay unchanged.
	raw, err := json.Marshal(lines[2]["result"])
	if err != nil {
		t.Fatal(err)
	}
	var streamed application.AskResult
	if err := json.Unmarshal(raw, &streamed); err != nil {
		t.Fatal(err)
	}
	if streamed.Answer != "最危险的是白酒指数。" || len(streamed.ContextNotes) != 1 || streamed.ContextNotes[0] != "覆盖 62%" {
		t.Fatalf("done.result = %+v", streamed)
	}
}

// The ask panel is the one caller that gets the model's reasoning: a use case
// implementing AskStreamWithThought puts "thought" lines on the wire ahead of
// the answer's "delta" lines, on their own event type.
func TestAskHandlerStreamsThoughtsSeparatelyFromTheAnswer(t *testing.T) {
	rec := postAskTo(t, (thoughtAskUseCase{
		thoughts: []string{"先看看持仓集中度……"},
		pieces:   []string{"最危险的是白酒指数。"},
	}))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	lines := ndjsonLines(t, rec.Body.String())
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want a thought, a delta and a done: %q", len(lines), rec.Body.String())
	}
	if lines[0]["type"] != "thought" || lines[0]["text"] != "先看看持仓集中度……" {
		t.Fatalf("thought line = %v", lines[0])
	}
	if lines[1]["type"] != "delta" || lines[1]["text"] != "最危险的是白酒指数。" {
		t.Fatalf("delta line = %v", lines[1])
	}
}

// A use case that cannot stream keeps the old one-shot JSON response, so a
// backend deployed ahead of the frontend — or behind it — still works.
func TestAskHandlerKeepsPlainJSONWhenTheUseCaseCannotStream(t *testing.T) {
	rec := postAskTo(t, (plainAskUseCase{
		result: application.AskResult{Answer: "整段答案", ContextNotes: []string{}},
	}))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	var result application.AskResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("body is not the old shape: %v (%q)", err, rec.Body.String())
	}
	if result.Answer != "整段答案" {
		t.Fatalf("Answer = %q", result.Answer)
	}
}

// The whole reason the stream defers its header: a failure before the first word
// keeps its real status code and the ordinary error body.
func TestAskHandlerKeepsTheStatusCodeForAFailureBeforeAnyDelta(t *testing.T) {
	rec := postAskTo(t, (streamingAskUseCase{
		plainAskUseCase: plainAskUseCase{err: repository.ErrNotFound},
	}))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	var body errorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not the ordinary error shape: %v (%q)", err, rec.Body.String())
	}
	if body.Code != "NOT_FOUND" {
		t.Fatalf("code = %q", body.Code)
	}
}

// Once text is on the wire the status is spent, so the failure has to travel
// in-band as the last line.
func TestAskHandlerReportsAFailureAfterTheFirstDeltaInBand(t *testing.T) {
	rec := postAskTo(t, (streamingAskUseCase{
		pieces:          []string{"已经写了一半"},
		failAfterPieces: true,
	}))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 — the header was already sent", rec.Code)
	}
	lines := ndjsonLines(t, rec.Body.String())
	last := lines[len(lines)-1]
	if last["type"] != "error" {
		t.Fatalf("last line = %v, want an error event", last)
	}
	if last["message"] == "" {
		t.Fatal("the error event must carry a message the reader can see")
	}
}
