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
	}, nil
}

func TestRouterReturnsUnifiedValidationErrors(t *testing.T) {
	router := httpapi.NewRouter(httpapi.RouterArgs{
		PortfolioUseCase: fakePortfolioUseCase{},
		AllowedOrigins:   []string{"http://localhost:5173"},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/portfolio/analyze", bytes.NewBufferString(`{"holdings":[]}`))
	req.Header.Set("Content-Type", "application/json")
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

func TestRouterExposesQuoteEndpoint(t *testing.T) {
	router := httpapi.NewRouter(httpapi.RouterArgs{
		PortfolioUseCase: fakePortfolioUseCase{},
		AllowedOrigins:   []string{"http://localhost:5173"},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/assets/quote?code=aapl", nil)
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
