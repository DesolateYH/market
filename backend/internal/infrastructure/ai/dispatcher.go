package ai

import (
	"context"
	"fmt"

	"market-backend/internal/domain"
)

type ProviderAnalyzer interface {
	AnalyzePortfolio(ctx context.Context, analysis domain.PortfolioAnalysis, config domain.AIConfig) (string, error)
}

type AnalyzerDispatcher struct {
	openAICompatible ProviderAnalyzer
	acp              ProviderAnalyzer
}

func NewAnalyzerDispatcher() AnalyzerDispatcher {
	return NewAnalyzerDispatcherWithProviders(NewOpenAIAnalyzer(), NewACPAnalyzer())
}

func NewAnalyzerDispatcherWithProviders(openAICompatible ProviderAnalyzer, acp ProviderAnalyzer) AnalyzerDispatcher {
	return AnalyzerDispatcher{
		openAICompatible: openAICompatible,
		acp:              acp,
	}
}

func (d AnalyzerDispatcher) AnalyzePortfolio(ctx context.Context, analysis domain.PortfolioAnalysis, config domain.AIConfig) (string, error) {
	switch config.NormalizedProvider() {
	case domain.AIProviderOpenAICompatible:
		return d.openAICompatible.AnalyzePortfolio(ctx, analysis, config)
	case domain.AIProviderACP:
		return d.acp.AnalyzePortfolio(ctx, analysis, config)
	default:
		return "", fmt.Errorf("%w: unsupported provider %q", domain.ErrInvalidAIConfig, config.Provider)
	}
}
