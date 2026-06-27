package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/application/task"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeIndustryUseCase struct{}

func (f *fakeIndustryUseCase) Get(_ context.Context, _, id string) (domain.IndustryFundRun, error) {
	return domain.IndustryFundRun{
		ID: id, IndustryKey: "baijiu", IndustryLabel: "食品饮料/白酒", Status: domain.IndustryRunCompleted,
		Picks: []domain.IndustryFundPick{{Code: "161725", Name: "招商中证白酒指数C", Reason: "龙头", Position: 0}},
	}, nil
}

func (f *fakeIndustryUseCase) ListRecent(_ context.Context, _ string, _ int) ([]repository.IndustryRunSummary, error) {
	return []repository.IndustryRunSummary{{ID: "ir1", IndustryKey: "baijiu", IndustryLabel: "食品饮料/白酒", Status: domain.IndustryRunCompleted, PicksCount: 1}}, nil
}

func TestIndustryHandlerIndustriesGetAndList(t *testing.T) {
	router := newTestRouter(RouterArgs{
		IndustryFundHandler: NewIndustryFundHandler(&fakeIndustryUseCase{}),
		AllowedOrigins:      []string{"http://localhost:5173"},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/industries", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "baijiu") {
		t.Fatalf("industries: code=%d body=%s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/industry-recommendation-runs", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: code=%d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/industry-recommendation-runs/ir1", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "161725") {
		t.Fatalf("get: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestEnqueueIndustryRecommendationValidatesIndustry(t *testing.T) {
	reg := task.New(task.Config{Workers: 1, Executors: task.Executors{}})
	router := newTestRouter(RouterArgs{
		TaskHandler:         NewTaskHandler(reg, nil),
		IndustryFundHandler: NewIndustryFundHandler(&fakeIndustryUseCase{}),
		AllowedOrigins:      []string{"http://localhost:5173"},
	})

	bad := httptest.NewRequest(http.MethodPost, "/api/industry-recommendations/async", strings.NewReader(`{"industry":"nope"}`))
	bad.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, bad)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown industry, got %d", rec.Code)
	}

	good := httptest.NewRequest(http.MethodPost, "/api/industry-recommendations/async", strings.NewReader(`{"industry":"baijiu"}`))
	good.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, good)
	if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), "task_id") {
		t.Fatalf("expected 202 with task_id, got %d body=%s", rec.Code, rec.Body.String())
	}
}
