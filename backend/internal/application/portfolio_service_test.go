package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type fakeMarketDataProvider struct {
	quotes map[string]domain.AssetQuote
	errs   map[string]error
}

func (f fakeMarketDataProvider) Quote(_ context.Context, code string, _ string) (domain.AssetQuote, error) {
	if err, ok := f.errs[code]; ok {
		return domain.AssetQuote{}, err
	}
	return f.quotes[code], nil
}

type fakeAIAnalyzer struct {
	report string
	err    error
}

func (f fakeAIAnalyzer) AnalyzePortfolio(_ context.Context, analysis domain.PortfolioAnalysis, _ domain.AIConfig) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	if analysis.Summary.TotalAmount != 1000 {
		return "", errors.New("summary was not populated before AI analysis")
	}
	return f.report, nil
}

func TestAnalyzePortfolioReturnsWarningsForMarketDataFailures(t *testing.T) {
	holding, err := domain.NewHolding("AAPL", 1000)
	if err != nil {
		t.Fatalf("expected holding: %v", err)
	}

	service := application.NewPortfolioService(application.PortfolioServiceArgs{
		MarketDataProvider: fakeMarketDataProvider{
			errs: map[string]error{"AAPL": errors.New("provider unavailable")},
		},
		AIAnalyzer: fakeAIAnalyzer{report: "analysis report"},
	})

	analysis, err := service.AnalyzePortfolio(context.Background(), application.AnalyzePortfolioCommand{
		Holdings: []domain.Holding{holding},
		AIConfig: domain.AIConfig{
			BaseURL:   "https://api.openai.com/v1",
			APIKey:    "test-key",
			ModelName: "gpt-4o",
		},
	})
	if err != nil {
		t.Fatalf("expected analysis despite quote warning, got error: %v", err)
	}

	if analysis.Report != "analysis report" {
		t.Fatalf("expected AI report, got %q", analysis.Report)
	}
	if len(analysis.Warnings) != 1 || !strings.Contains(analysis.Warnings[0], "AAPL") {
		t.Fatalf("expected warning for AAPL quote failure, got %#v", analysis.Warnings)
	}
	if analysis.Summary.HoldingsCount != 1 {
		t.Fatalf("expected 1 holding, got %d", analysis.Summary.HoldingsCount)
	}
}
