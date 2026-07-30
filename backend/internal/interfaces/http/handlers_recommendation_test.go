package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeRecommendationUseCase struct {
	executeErr error
}

func newFakeRecommendationUseCase() *fakeRecommendationUseCase {
	return &fakeRecommendationUseCase{}
}

func (f *fakeRecommendationUseCase) Generate(_ context.Context, _ string, args application.GenerateRecommendationArgs) (string, error) {
	if args.PortfolioID != "p1" {
		return "", application.ErrPortfolioNotFound
	}
	return "r1", nil
}

func (f *fakeRecommendationUseCase) ListByPortfolio(_ context.Context, _ string, portfolioID string, _ int) ([]repository.RecommendationRunSummary, error) {
	return []repository.RecommendationRunSummary{{
		ID: "r1", PortfolioID: portfolioID, Status: domain.RecommendationRunCompleted, ActionsCount: 2,
	}}, nil
}

func (f *fakeRecommendationUseCase) Get(_ context.Context, _ string, id string) (domain.RecommendationRun, error) {
	return domain.RecommendationRun{
		ID: id, PortfolioID: "p1", Status: domain.RecommendationRunCompleted,
		Actions: []domain.RecommendationAction{{Type: domain.RecommendationActionBuy, Code: "510300", Amount: 100, Executable: true}},
	}, nil
}

func (f *fakeRecommendationUseCase) Execute(_ context.Context, _ string, _ string) error {
	return f.executeErr
}

func TestRecommendationHandlerGenerateListGetExecute(t *testing.T) {
	useCase := newFakeRecommendationUseCase()
	router := newTestRouter(RouterArgs{
		RecommendationHandler: NewRecommendationHandler(useCase, nil),
		AllowedOrigins:        []string{"http://localhost:5173"},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/portfolios/p1/recommendations", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d body=%s", rec.Code, rec.Body.String())
	}
	var created map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created["id"] != "r1" {
		t.Fatalf("unexpected create response: %#v", created)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/portfolios/p1/recommendations", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected list 200, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/recommendation-runs/r1", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected get 200, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/recommendation-runs/r1/execute", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected execute 200, got %d", rec.Code)
	}
}

func TestRecommendationHandlerExecuteConflict(t *testing.T) {
	useCase := newFakeRecommendationUseCase()
	useCase.executeErr = application.ErrRecommendationConflict
	router := newTestRouter(RouterArgs{RecommendationHandler: NewRecommendationHandler(useCase, nil), AllowedOrigins: []string{"http://localhost:5173"}})
	req := httptest.NewRequest(http.MethodPost, "/api/recommendation-runs/r1/execute", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d body=%s", rec.Code, rec.Body.String())
	}
}
