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
	for _, sourceResult := range analysis.SourceResults {
		if sourceResult.Name == "Fed Watch" && sourceResult.Status != domain.SourceResultStatusSuccess {
			return "", errors.New("web source was not collected before AI analysis")
		}
	}
	return f.report, nil
}

type fakeSourceCollector struct {
	results []domain.SourceResult
}

func (f fakeSourceCollector) Collect(_ context.Context, config domain.SourceConfig, _ domain.AIConfig, _ []domain.Holding) []domain.SourceResult {
	if len(config.InformationSources) == 0 {
		return nil
	}
	return f.results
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

func TestAnalyzePortfolioReportsProgressStages(t *testing.T) {
	holdingA, _ := domain.NewHolding("AAPL", 600)
	holdingB, _ := domain.NewHolding("MSFT", 400)

	service := application.NewPortfolioService(application.PortfolioServiceArgs{
		MarketDataProvider: fakeMarketDataProvider{
			quotes: map[string]domain.AssetQuote{
				"AAPL": {Source: "YahooFinance", Code: "AAPL", Price: 100},
				"MSFT": {Source: "YahooFinance", Code: "MSFT", Price: 200},
			},
		},
		AIAnalyzer: fakeAIAnalyzer{report: "analysis report"},
	})

	var events []domain.AnalysisProgress
	_, err := service.AnalyzePortfolio(context.Background(), application.AnalyzePortfolioCommand{
		Holdings: []domain.Holding{holdingA, holdingB},
		AIConfig: domain.AIConfig{
			BaseURL:   "https://api.openai.com/v1",
			APIKey:    "test-key",
			ModelName: "gpt-4o",
		},
		SourceConfig: domain.SourceConfig{MarketQuotesEnabled: true},
		OnProgress: func(p domain.AnalysisProgress) {
			events = append(events, p)
		},
	})
	if err != nil {
		t.Fatalf("expected analysis, got error: %v", err)
	}

	want := []domain.AnalysisProgress{
		{Stage: domain.StageQuotes, Current: 1, Total: 2},
		{Stage: domain.StageQuotes, Current: 2, Total: 2},
		{Stage: domain.StageSources},
		{Stage: domain.StageAI},
	}
	if len(events) != len(want) {
		t.Fatalf("expected %d progress events, got %d: %#v", len(want), len(events), events)
	}
	for i, w := range want {
		got := events[i]
		if got.Stage != w.Stage || got.Current != w.Current || got.Total != w.Total {
			t.Fatalf("event %d: expected %+v, got %+v", i, w, got)
		}
		if got.Message == "" {
			t.Fatalf("event %d: expected non-empty message, got %+v", i, got)
		}
	}
}

func TestAnalyzePortfolioWithoutProgressCallbackDoesNotPanic(t *testing.T) {
	holding, _ := domain.NewHolding("AAPL", 1000)

	service := application.NewPortfolioService(application.PortfolioServiceArgs{
		MarketDataProvider: fakeMarketDataProvider{
			quotes: map[string]domain.AssetQuote{"AAPL": {Code: "AAPL", Price: 100}},
		},
		AIAnalyzer: fakeAIAnalyzer{report: "analysis report"},
	})

	_, err := service.AnalyzePortfolio(context.Background(), application.AnalyzePortfolioCommand{
		Holdings: []domain.Holding{holding},
		AIConfig: domain.AIConfig{BaseURL: "https://api.openai.com/v1", APIKey: "k", ModelName: "m"},
	})
	if err != nil {
		t.Fatalf("expected analysis, got error: %v", err)
	}
}

func TestAnalyzePortfolioCollectsConfiguredWebSources(t *testing.T) {
	holding, err := domain.NewHolding("AAPL", 1000)
	if err != nil {
		t.Fatalf("expected holding: %v", err)
	}

	service := application.NewPortfolioService(application.PortfolioServiceArgs{
		MarketDataProvider: fakeMarketDataProvider{
			quotes: map[string]domain.AssetQuote{
				"AAPL": {Source: "YahooFinance", Code: "AAPL", Name: "AAPL", Price: 100},
			},
		},
		SourceCollector: fakeSourceCollector{results: []domain.SourceResult{
			{
				ID:      "fed",
				Name:    "Fed Watch",
				Type:    domain.InformationSourceTypeWebURL,
				Status:  domain.SourceResultStatusSuccess,
				URL:     "https://example.com/fed",
				Title:   "Fed update",
				Summary: "Rates remain in focus.",
			},
		}},
		AIAnalyzer: fakeAIAnalyzer{report: "analysis report"},
	})

	analysis, err := service.AnalyzePortfolio(context.Background(), application.AnalyzePortfolioCommand{
		Holdings: []domain.Holding{holding},
		AIConfig: domain.AIConfig{
			BaseURL:   "https://api.openai.com/v1",
			APIKey:    "test-key",
			ModelName: "gpt-4o",
		},
		SourceConfig: domain.SourceConfig{
			MarketQuotesEnabled: true,
			InformationSources: []domain.InformationSource{
				{ID: "fed", Name: "Fed Watch", Type: domain.InformationSourceTypeWebURL, Enabled: true, URL: "https://example.com/fed"},
			},
		},
	})
	if err != nil {
		t.Fatalf("expected analysis with web source, got error: %v", err)
	}

	if len(analysis.SourceResults) != 1 {
		t.Fatalf("expected one source result, got %#v", analysis.SourceResults)
	}
	if analysis.SourceResults[0].Summary != "Rates remain in focus." {
		t.Fatalf("unexpected source summary: %#v", analysis.SourceResults[0])
	}
}
