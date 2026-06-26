package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	httpapi "market-backend/internal/interfaces/http"
)

type fakePortfolioUseCase struct{}

func (fakePortfolioUseCase) GetQuote(_ context.Context, code string, _ string) (domain.AssetQuote, error) {
	if code == "BAD" {
		return domain.AssetQuote{}, errors.New("not found")
	}
	return domain.AssetQuote{
		Source: "test",
		Code:   code,
		Name:   code,
		Price:  12.34,
	}, nil
}

func (fakePortfolioUseCase) AnalyzePortfolio(_ context.Context, command application.AnalyzePortfolioCommand) (domain.PortfolioAnalysis, error) {
	return domain.PortfolioAnalysis{
		Report: "report",
		Summary: domain.PortfolioSummary{
			TotalAmount:   command.Holdings[0].Amount,
			HoldingsCount: len(command.Holdings),
		},
		Warnings: []string{"risk disclosure"},
		SourceResults: []domain.SourceResult{
			{
				ID:      "macro",
				Name:    "Macro RSS",
				Type:    domain.InformationSourceTypeRSSFeed,
				Status:  domain.SourceResultStatusSuccess,
				Summary: "macro update",
			},
		},
	}, nil
}

const routerTestToken = "rt-token"

// routerTestAuth is a minimal AuthUseCase for the external router tests.
type routerTestAuth struct{}

func (routerTestAuth) Login(_ context.Context, _ string, _ application.LoginContext) (domain.User, string, error) {
	return domain.User{ID: "u", Name: "u", Role: domain.RoleUser}, routerTestToken, nil
}
func (routerTestAuth) Authenticate(_ context.Context, token string) (domain.User, error) {
	if token != routerTestToken {
		return domain.User{}, domain.ErrSessionNotFound
	}
	return domain.User{ID: "u", Name: "u", Role: domain.RoleUser}, nil
}
func (routerTestAuth) Logout(_ context.Context, _ string, _ application.LoginContext) error {
	return nil
}
func (routerTestAuth) ChangePassphrase(_ context.Context, _, _, _ string) error { return nil }

func TestRouterReturnsUnifiedValidationErrors(t *testing.T) {
	router := httpapi.NewRouter(httpapi.RouterArgs{
		PortfolioUseCase: fakePortfolioUseCase{},
		Auth:             routerTestAuth{},
		AuthHandler:      httpapi.NewAuthHandler(routerTestAuth{}),
		AllowedOrigins:   []string{"http://localhost:5173"},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/portfolio/analyze", bytes.NewBufferString(`{"holdings":[]}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+routerTestToken)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d with body %s", rec.Code, rec.Body.String())
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("expected JSON error body: %v", err)
	}
	if body["code"] != "VALIDATION_ERROR" {
		t.Fatalf("expected VALIDATION_ERROR, got %#v", body)
	}
}

func TestRouterAcceptsSourceConfigOnAnalyze(t *testing.T) {
	router := httpapi.NewRouter(httpapi.RouterArgs{
		PortfolioUseCase: fakePortfolioUseCase{},
		Auth:             routerTestAuth{},
		AuthHandler:      httpapi.NewAuthHandler(routerTestAuth{}),
		AllowedOrigins:   []string{"http://localhost:5173"},
	})

	body := []byte(`{
		"holdings":[{"code":"aapl","amount":1000}],
		"ai_config":{"base_url":"https://api.openai.com/v1","api_key":"key","model_name":"gpt-4o"},
		"source_config":{
			"market_quotes_enabled":true,
			"information_sources":[{"id":"macro","name":"Macro RSS","type":"rss_feed","enabled":true,"url":"https://example.com/rss.xml"}]
		}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/portfolio/analyze", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+routerTestToken)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d with body %s", rec.Code, rec.Body.String())
	}

	var response struct {
		SourceResults []domain.SourceResult `json:"source_results"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("expected JSON response: %v", err)
	}
	if len(response.SourceResults) != 1 || response.SourceResults[0].ID != "macro" {
		t.Fatalf("expected source result in response, got %#v", response.SourceResults)
	}
}

func TestRouterExposesQuoteEndpoint(t *testing.T) {
	router := httpapi.NewRouter(httpapi.RouterArgs{
		PortfolioUseCase: fakePortfolioUseCase{},
		Auth:             routerTestAuth{},
		AuthHandler:      httpapi.NewAuthHandler(routerTestAuth{}),
		AllowedOrigins:   []string{"http://localhost:5173"},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/assets/quote?code=aapl", nil)
	req.Header.Set("Authorization", "Bearer "+routerTestToken)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d with body %s", rec.Code, rec.Body.String())
	}

	var body struct {
		Code  string  `json:"code"`
		Price float64 `json:"price"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("expected JSON quote body: %v", err)
	}
	if body.Code != "AAPL" || body.Price != 12.34 {
		t.Fatalf("unexpected quote response: %#v", body)
	}
}

func TestRouterAllowsConfiguredLoopbackOrigin(t *testing.T) {
	router := httpapi.NewRouter(httpapi.RouterArgs{
		PortfolioUseCase: fakePortfolioUseCase{},
		Auth:             routerTestAuth{},
		AuthHandler:      httpapi.NewAuthHandler(routerTestAuth{}),
		AllowedOrigins:   []string{"http://localhost:5173", "http://127.0.0.1:5173"},
	})

	req := httptest.NewRequest(http.MethodOptions, "/api/settings", nil)
	req.Header.Set("Origin", "http://127.0.0.1:5173")
	req.Header.Set("Access-Control-Request-Method", http.MethodPut)
	req.Header.Set("Access-Control-Request-Headers", "content-type")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code == http.StatusForbidden {
		t.Fatalf("expected 127.0.0.1 origin to be allowed, got 403")
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://127.0.0.1:5173" {
		t.Fatalf("unexpected Access-Control-Allow-Origin: %q", got)
	}
}

func TestSecureRouteRejectsNoToken(t *testing.T) {
	router := httpapi.NewRouter(httpapi.RouterArgs{
		PortfolioUseCase: fakePortfolioUseCase{},
		Auth:             routerTestAuth{},
		AuthHandler:      httpapi.NewAuthHandler(routerTestAuth{}),
		AllowedOrigins:   []string{"http://localhost:5173"},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/assets/quote?code=aapl", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}
}

func TestSettingsRoutesRequireAdmin(t *testing.T) {
	router := httpapi.NewRouter(httpapi.RouterArgs{
		PortfolioUseCase: fakePortfolioUseCase{},
		Auth:             routerTestAuth{}, // role=user
		AuthHandler:      httpapi.NewAuthHandler(routerTestAuth{}),
		AllowedOrigins:   []string{"http://localhost:5173"},
	})

	for _, tc := range []struct {
		method, path string
	}{
		{http.MethodGet, "/api/settings"},
		{http.MethodPut, "/api/settings"},
		{http.MethodPost, "/api/settings/acp/probe"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(`{}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+routerTestToken)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s: expected 403 for non-admin, got %d", tc.method, tc.path, rec.Code)
		}
	}
}
