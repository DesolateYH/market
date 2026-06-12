package httpapi

import (
	"bytes"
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

// streamPortfolioUseCase emits progress events before returning a result.
type streamPortfolioUseCase struct {
	err error
}

func (streamPortfolioUseCase) GetQuote(context.Context, string, string) (domain.AssetQuote, error) {
	return domain.AssetQuote{}, nil
}

func (s streamPortfolioUseCase) AnalyzePortfolio(_ context.Context, cmd application.AnalyzePortfolioCommand) (domain.PortfolioAnalysis, error) {
	if cmd.OnProgress != nil {
		cmd.OnProgress(domain.AnalysisProgress{Stage: domain.StageQuotes, Message: "获取行情 AAPL (1/1)", Current: 1, Total: 1})
		cmd.OnProgress(domain.AnalysisProgress{Stage: domain.StageAI, Message: "AI 生成分析报告"})
	}
	if s.err != nil {
		return domain.PortfolioAnalysis{}, s.err
	}
	return domain.PortfolioAnalysis{Report: "# report"}, nil
}

type sseEvent struct {
	name string
	data string
}

func parseSSE(t *testing.T, body string) []sseEvent {
	t.Helper()
	var events []sseEvent
	for _, block := range strings.Split(strings.TrimSpace(body), "\n\n") {
		var ev sseEvent
		for _, line := range strings.Split(block, "\n") {
			if rest, ok := strings.CutPrefix(line, "event: "); ok {
				ev.name = rest
			}
			if rest, ok := strings.CutPrefix(line, "data: "); ok {
				ev.data = rest
			}
		}
		if ev.name != "" || ev.data != "" {
			events = append(events, ev)
		}
	}
	return events
}

func streamRouter(uc PortfolioUseCase, an *fakeAnalysisUC) http.Handler {
	return NewRouter(RouterArgs{
		PortfolioUseCase: uc,
		SettingsUseCase:  &fakeSettings{},
		PortfolioHandler: NewPortfolioHandler(&fakePortfolioMgmt{}, an, &fakeHistory{}),
		WatchlistHandler: NewWatchlistHandler(&fakeWatchlistUC{}),
		AllowedOrigins:   []string{"*"},
	})
}

func analyzeStreamRequest(t *testing.T) *http.Request {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"holdings":  []map[string]any{{"code": "AAPL", "amount": 1000}},
		"ai_config": map[string]any{"base_url": "https://x", "api_key": "k", "model_name": "m"},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/portfolio/analyze/stream", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return req
}

func TestAnalyzeStreamEmitsProgressAndResult(t *testing.T) {
	r := streamRouter(streamPortfolioUseCase{}, &fakeAnalysisUC{})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, analyzeStreamRequest(t))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("expected text/event-stream, got %q", ct)
	}

	events := parseSSE(t, rec.Body.String())
	if len(events) != 3 {
		t.Fatalf("expected 3 events, got %d: %#v", len(events), events)
	}
	if events[0].name != "progress" || events[1].name != "progress" {
		t.Fatalf("expected progress events first, got %#v", events)
	}
	var first domain.AnalysisProgress
	if err := json.Unmarshal([]byte(events[0].data), &first); err != nil {
		t.Fatalf("progress data not JSON: %v", err)
	}
	if first.Stage != domain.StageQuotes || first.Current != 1 || first.Total != 1 {
		t.Fatalf("unexpected first progress: %+v", first)
	}
	if events[2].name != "result" {
		t.Fatalf("expected final result event, got %#v", events[2])
	}
	var analysis domain.PortfolioAnalysis
	if err := json.Unmarshal([]byte(events[2].data), &analysis); err != nil {
		t.Fatalf("result data not JSON: %v", err)
	}
	if analysis.Report != "# report" {
		t.Fatalf("unexpected report: %q", analysis.Report)
	}
}

func TestAnalyzeStreamEmitsErrorEvent(t *testing.T) {
	r := streamRouter(streamPortfolioUseCase{err: errors.New("openai down")}, &fakeAnalysisUC{})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, analyzeStreamRequest(t))

	events := parseSSE(t, rec.Body.String())
	last := events[len(events)-1]
	if last.name != "error" {
		t.Fatalf("expected error event, got %#v", events)
	}
	if !strings.Contains(last.data, "openai down") {
		t.Fatalf("expected error message in data, got %q", last.data)
	}
}

func TestAnalyzeStreamRejectsInvalidBody(t *testing.T) {
	r := streamRouter(streamPortfolioUseCase{}, &fakeAnalysisUC{})
	req := httptest.NewRequest(http.MethodPost, "/api/portfolio/analyze/stream", strings.NewReader(`{"holdings":[]}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 before streaming starts, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestPortfolioAnalyzeStreamEmitsProgressAndRunID(t *testing.T) {
	an := &fakeAnalysisUC{runID: "run-9"}
	r := streamRouter(streamPortfolioUseCase{}, an)
	req := httptest.NewRequest(http.MethodPost, "/api/portfolios/p1/analyze/stream", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	events := parseSSE(t, rec.Body.String())
	if len(events) < 2 {
		t.Fatalf("expected progress + result events, got %#v", events)
	}
	if events[0].name != "progress" {
		t.Fatalf("expected progress first, got %#v", events[0])
	}
	last := events[len(events)-1]
	if last.name != "result" || !strings.Contains(last.data, "run-9") {
		t.Fatalf("expected result with run id, got %#v", last)
	}
}
