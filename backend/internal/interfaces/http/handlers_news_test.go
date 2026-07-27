package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

type fakeNewsUC struct {
	items             []domain.NewsItem
	listSource        string
	listCat           string
	listKeyword       string
	relevantLimit     int
	relevantPortfolio string
	refreshed         bool
	err               error
}

func (f *fakeNewsUC) ListRelevantFor(_ context.Context, _, portfolioID string, limit int) ([]domain.NewsItem, error) {
	f.relevantLimit, f.relevantPortfolio = limit, portfolioID
	return f.items, f.err
}

func (f *fakeNewsUC) List(_ context.Context, source, category, keyword string, _ int) ([]domain.NewsItem, error) {
	f.listSource, f.listCat, f.listKeyword = source, category, keyword
	return f.items, f.err
}
func (f *fakeNewsUC) Sources() ([]domain.NewsSource, []string) {
	return []domain.NewsSource{{Key: "sina", Label: "新浪财经"}}, []string{"macro"}
}
func (f *fakeNewsUC) RefreshAll(_ context.Context) (int, []string, error) {
	f.refreshed = true
	return 3, []string{"one warning"}, f.err
}

func newNewsRouter(t *testing.T, nuc *fakeNewsUC) http.Handler {
	t.Helper()
	return newTestRouter(RouterArgs{
		PortfolioUseCase:    settingsTestPortfolioUseCase{},
		SettingsUseCase:     &fakeSettings{},
		AlertHandler:        NewAlertHandler(&fakeAlertUC{}),
		NotificationHandler: NewNotificationHandler(&fakeNotifUC{}),
		NewsHandler:         NewNewsHandler(nuc),
		AllowedOrigins:      []string{"*"},
	})
}

func TestListNewsForwardsFilters(t *testing.T) {
	nuc := &fakeNewsUC{items: []domain.NewsItem{{ID: "n1", Title: "央行降准"}}}
	r := newNewsRouter(t, nuc)
	req := httptest.NewRequest(http.MethodGet, "/api/news?source=sina&category=macro", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "央行降准") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if nuc.listSource != "sina" || nuc.listCat != "macro" {
		t.Fatalf("filters not forwarded: source=%q category=%q", nuc.listSource, nuc.listCat)
	}
}

func TestListNewsForwardsTrimmedKeyword(t *testing.T) {
	nuc := &fakeNewsUC{}
	r := newNewsRouter(t, nuc)
	req := httptest.NewRequest(http.MethodGet, "/api/news?q=%20%E5%85%89%E4%BC%8F%20", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if nuc.listKeyword != "光伏" {
		t.Fatalf("keyword not forwarded/trimmed: %q", nuc.listKeyword)
	}
}

func TestListNewsRejectsOverlongKeyword(t *testing.T) {
	nuc := &fakeNewsUC{}
	r := newNewsRouter(t, nuc)
	req := httptest.NewRequest(http.MethodGet, "/api/news?q="+strings.Repeat("a", 65), nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", rec.Code, rec.Body.String())
	}
	if nuc.listKeyword != "" {
		t.Fatalf("expected no downstream call, got keyword %q", nuc.listKeyword)
	}
}

func TestListNewsInternalErrorIsGeneric(t *testing.T) {
	nuc := &fakeNewsUC{err: errors.New("sql: secret detail")}
	r := newNewsRouter(t, nuc)
	req := httptest.NewRequest(http.MethodGet, "/api/news", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("internal detail leaked: %s", rec.Body.String())
	}
}

func TestNewsSources(t *testing.T) {
	r := newNewsRouter(t, &fakeNewsUC{})
	req := httptest.NewRequest(http.MethodGet, "/api/news/sources", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "新浪财经") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestNewsRefresh(t *testing.T) {
	nuc := &fakeNewsUC{}
	r := newNewsRouter(t, nuc)
	req := httptest.NewRequest(http.MethodPost, "/api/news/refresh", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !nuc.refreshed {
		t.Fatalf("status=%d refreshed=%v body=%s", rec.Code, nuc.refreshed, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "one warning") {
		t.Fatalf("expected warnings in body, got %s", rec.Body.String())
	}
}

func TestListRelevantNewsForwardsTheLimit(t *testing.T) {
	nuc := &fakeNewsUC{items: []domain.NewsItem{{ID: "n1", Title: "贵州茅台三季报"}}}
	r := newNewsRouter(t, nuc)
	req := httptest.NewRequest(http.MethodGet, "/api/news/relevant?limit=5", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "贵州茅台三季报") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if nuc.relevantLimit != 5 {
		t.Fatalf("limit not forwarded, got %d", nuc.relevantLimit)
	}
}

func TestListRelevantNewsForwardsThePortfolioFilter(t *testing.T) {
	nuc := &fakeNewsUC{}
	r := newNewsRouter(t, nuc)
	req := httptest.NewRequest(http.MethodGet, "/api/news/relevant?portfolio_id=p7", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || nuc.relevantPortfolio != "p7" {
		t.Fatalf("status=%d portfolio=%q", rec.Code, nuc.relevantPortfolio)
	}
}

func TestListRelevantNewsInternalErrorIsGeneric(t *testing.T) {
	nuc := &fakeNewsUC{err: errors.New("sql: secret detail")}
	r := newNewsRouter(t, nuc)
	req := httptest.NewRequest(http.MethodGet, "/api/news/relevant", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
