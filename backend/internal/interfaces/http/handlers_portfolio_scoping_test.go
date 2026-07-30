package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

// A portfolio-scoped list on an id that does not exist (deleted, or another
// account's) answered 200 [] — indistinguishable from "this portfolio has no
// history yet", so a stale link showed an empty page instead of saying the
// portfolio is gone. The same bug was fixed for /performance; these two were
// missed.
func TestPortfolioScopedListsAre404ForAnUnknownPortfolio(t *testing.T) {
	for _, path := range []string{
		"/api/portfolios/missing/runs",
		"/api/portfolios/missing/recommendations",
	} {
		t.Run(path, func(t *testing.T) {
			r := newTestRouter(RouterArgs{
				PortfolioHandler: NewPortfolioHandler(
					&fakePortfolioMgmt{getErr: repository.ErrNotFound},
					&fakeAnalysisUC{}, &fakeHistory{},
				),
				RecommendationHandler: NewRecommendationHandler(
					&fakeRecommendationUseCase{},
					&fakePortfolioMgmt{getErr: repository.ErrNotFound},
				),
				AllowedOrigins: []string{"*"},
			})
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("%s: status=%d body=%s, want 404", path, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestPortfolioScopedListsStillWorkForARealPortfolio(t *testing.T) {
	existing := &fakePortfolioMgmt{getResult: domain.Portfolio{ID: "p1", Name: "P"}}
	r := newTestRouter(RouterArgs{
		PortfolioHandler: NewPortfolioHandler(existing, &fakeAnalysisUC{},
			&fakeHistory{summaries: []repository.RunSummary{{ID: "r1"}}}),
		RecommendationHandler: NewRecommendationHandler(&fakeRecommendationUseCase{}, existing),
		AllowedOrigins:        []string{"*"},
	})
	for _, path := range []string{"/api/portfolios/p1/runs", "/api/portfolios/p1/recommendations"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status=%d body=%s", path, rec.Code, rec.Body.String())
		}
	}
}

// A 404 body reaches the user through getApiErrorMessage, so the sentinel has
// to be in the UI's language like every other domain error.
func TestNotFoundMessageIsInChinese(t *testing.T) {
	r := newTestRouter(RouterArgs{
		PortfolioHandler: NewPortfolioHandler(&fakePortfolioMgmt{getErr: repository.ErrNotFound},
			&fakeAnalysisUC{}, &fakeHistory{}),
		AllowedOrigins: []string{"*"},
	})
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/missing", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	body := rec.Body.String()
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d", rec.Code)
	}
	if !containsRune(body, '不') {
		t.Fatalf("404 body has no Chinese text: %s", body)
	}
}

func containsRune(s string, r rune) bool {
	for _, c := range s {
		if c == r {
			return true
		}
	}
	return false
}
