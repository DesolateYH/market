package ai

import (
	"context"
	"fmt"

	"market-backend/internal/domain"
)

type ProviderAnalyzer interface {
	AnalyzePortfolio(ctx context.Context, analysis domain.PortfolioAnalysis, config domain.AIConfig) (string, error)
	GenerateText(ctx context.Context, systemPrompt string, userPrompt string, config domain.AIConfig) (string, error)
}

// TextStreamer is the optional streaming half of ProviderAnalyzer: a provider
// that can hand text over as the model writes it, rather than only when it is
// finished.
//
// Optional on purpose. A provider that answers all at once is not broken, and
// making this part of ProviderAnalyzer would force a streaming implementation
// onto every provider and every test stub that never needs one.
type TextStreamer interface {
	GenerateTextStream(ctx context.Context, systemPrompt string, userPrompt string,
		config domain.AIConfig, onDelta func(string)) (string, error)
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

// pick resolves the configured provider. Shared so the three entry points below
// cannot drift into different answers for the same config.
func (d AnalyzerDispatcher) pick(config domain.AIConfig) (ProviderAnalyzer, error) {
	switch config.NormalizedProvider() {
	case domain.AIProviderOpenAICompatible:
		return d.openAICompatible, nil
	case domain.AIProviderACP:
		return d.acp, nil
	default:
		return nil, fmt.Errorf("%w: unsupported provider %q", domain.ErrInvalidAIConfig, config.Provider)
	}
}

func (d AnalyzerDispatcher) GenerateText(ctx context.Context, systemPrompt string, userPrompt string, config domain.AIConfig) (string, error) {
	provider, err := d.pick(config)
	if err != nil {
		return "", err
	}
	return provider.GenerateText(ctx, systemPrompt, userPrompt, config)
}

// GenerateTextStream answers and hands the answer over in pieces where the
// provider supports it.
//
// A provider that cannot stream still gets one delta carrying the whole text, so
// callers have a single code path and the OpenAI-compatible provider needed no
// changes. Empty text produces no delta at all: the HTTP writer defers its
// response header until the first one, and committing a 200 before the model has
// written anything would forfeit the real status code for a later failure.
func (d AnalyzerDispatcher) GenerateTextStream(ctx context.Context, systemPrompt string, userPrompt string,
	config domain.AIConfig, onDelta func(string)) (string, error) {
	provider, err := d.pick(config)
	if err != nil {
		return "", err
	}
	if streamer, ok := provider.(TextStreamer); ok {
		return streamer.GenerateTextStream(ctx, systemPrompt, userPrompt, config, onDelta)
	}
	text, err := provider.GenerateText(ctx, systemPrompt, userPrompt, config)
	if err == nil && text != "" && onDelta != nil {
		onDelta(text)
	}
	return text, err
}

func (d AnalyzerDispatcher) AnalyzePortfolio(ctx context.Context, analysis domain.PortfolioAnalysis, config domain.AIConfig) (string, error) {
	provider, err := d.pick(config)
	if err != nil {
		return "", err
	}
	return provider.AnalyzePortfolio(ctx, analysis, config)
}
