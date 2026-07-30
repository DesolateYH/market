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

type fakePerfUC struct{ perf application.Performance }

func (f fakePerfUC) Series(_ context.Context, _, _, _, _ string) (application.Performance, error) {
	return f.perf, nil
}

// existingPortfolio / missingPortfolios stand in for the portfolio store the
// performance handler consults before answering.
type existingPortfolio struct{}

func (existingPortfolio) Get(_ context.Context, _, id string) (domain.Portfolio, error) {
	return domain.Portfolio{ID: id}, nil
}

type missingPortfolios struct{}

func (missingPortfolios) Get(_ context.Context, _, _ string) (domain.Portfolio, error) {
	return domain.Portfolio{}, repository.ErrNotFound
}

type fakeDashUC struct{ ov application.Overview }

func (f fakeDashUC) GetOverview(_ context.Context, _ string) (application.Overview, error) {
	return f.ov, nil
}

func newPerfRouter(t *testing.T, perf application.Performance, ov application.Overview) http.Handler {
	t.Helper()
	return newTestRouter(RouterArgs{
		PortfolioUseCase:   settingsTestPortfolioUseCase{},
		SettingsUseCase:    &fakeSettings{},
		PerformanceHandler: NewPerformanceHandler(fakePerfUC{perf: perf}, existingPortfolio{}),
		DashboardHandler:   NewDashboardHandler(fakeDashUC{ov: ov}),
		AllowedOrigins:     []string{"*"},
	})
}

func TestGetPerformance(t *testing.T) {
	r := newPerfRouter(t, application.Performance{CumulativeReturnPct: 12.5, MaxDrawdownPct: 4.0, Count: 3}, application.Overview{})
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/p1/performance?range=30d", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var perf application.Performance
	json.Unmarshal(rec.Body.Bytes(), &perf)
	if perf.CumulativeReturnPct != 12.5 || perf.Count != 3 {
		t.Fatalf("unexpected perf: %+v", perf)
	}
}

func TestGetDashboardOverview(t *testing.T) {
	r := newPerfRouter(t, application.Performance{}, application.Overview{PortfolioCount: 4, TotalInvested: 1000})
	req := httptest.NewRequest(http.MethodGet, "/api/dashboard/overview", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var ov application.Overview
	json.Unmarshal(rec.Body.Bytes(), &ov)
	if ov.PortfolioCount != 4 || ov.TotalInvested != 1000 {
		t.Fatalf("unexpected overview: %+v", ov)
	}
}

// The series comes from completed analysis runs, and a portfolio that does not
// exist (or belongs to someone else) simply has none — so the endpoint answered
// 200 with an empty chart. Deleting a portfolio with its 表现 page open, or
// following a stale link, then showed 暂无数据 as if the portfolio were merely
// un-analysed.
func TestGetPerformanceUnknownPortfolioIs404(t *testing.T) {
	r := newTestRouter(RouterArgs{
		PortfolioUseCase:   settingsTestPortfolioUseCase{},
		SettingsUseCase:    &fakeSettings{},
		PerformanceHandler: NewPerformanceHandler(fakePerfUC{}, missingPortfolios{}),
		AllowedOrigins:     []string{"*"},
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/portfolios/gone/performance", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d body=%s", rec.Code, rec.Body.String())
	}
}
