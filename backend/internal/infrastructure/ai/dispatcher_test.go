package ai

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

type stubProviderAnalyzer struct {
	called bool
	report string
}

func (s *stubProviderAnalyzer) AnalyzePortfolio(_ context.Context, _ domain.PortfolioAnalysis, _ domain.AIConfig) (string, error) {
	s.called = true
	return s.report, nil
}

func (s *stubProviderAnalyzer) GenerateText(_ context.Context, _ string, _ string, _ domain.AIConfig) (string, error) {
	s.called = true
	return s.report, nil
}

func TestAnalyzerDispatcherRoutesOpenAICompatibleByDefault(t *testing.T) {
	openAI := &stubProviderAnalyzer{report: "openai"}
	acp := &stubProviderAnalyzer{report: "acp"}
	dispatcher := NewAnalyzerDispatcherWithProviders(openAI, acp)

	report, err := dispatcher.AnalyzePortfolio(context.Background(), domain.PortfolioAnalysis{}, domain.AIConfig{
		BaseURL: "https://api.openai.com/v1",
		APIKey:  "secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	if report != "openai" || !openAI.called || acp.called {
		t.Fatalf("unexpected route: report=%q openai=%v acp=%v", report, openAI.called, acp.called)
	}
}

func TestAnalyzerDispatcherRoutesGenerateTextToACP(t *testing.T) {
	openAI := &stubProviderAnalyzer{report: "openai"}
	acp := &stubProviderAnalyzer{report: "acp"}
	dispatcher := NewAnalyzerDispatcherWithProviders(openAI, acp)

	report, err := dispatcher.GenerateText(context.Background(), "system", "user", domain.AIConfig{
		Provider:  domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentCodex},
	})
	if err != nil {
		t.Fatal(err)
	}
	if report != "acp" || openAI.called || !acp.called {
		t.Fatalf("unexpected route: report=%q openai=%v acp=%v", report, openAI.called, acp.called)
	}
}

func TestAnalyzerDispatcherRoutesACP(t *testing.T) {
	openAI := &stubProviderAnalyzer{report: "openai"}
	acp := &stubProviderAnalyzer{report: "acp"}
	dispatcher := NewAnalyzerDispatcherWithProviders(openAI, acp)

	report, err := dispatcher.AnalyzePortfolio(context.Background(), domain.PortfolioAnalysis{}, domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent: domain.AIACPAgentCodex,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if report != "acp" || openAI.called || !acp.called {
		t.Fatalf("unexpected route: report=%q openai=%v acp=%v", report, openAI.called, acp.called)
	}
}
