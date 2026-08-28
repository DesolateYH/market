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

// TextStreamerWithThought is the optional half of TextStreamer that can also
// hand over the model's reasoning as it writes it, not only the answer.
//
// A separate interface rather than a second method on TextStreamer for the same
// reason TextStreamer is separate from ProviderAnalyzer: only the ask panel
// wants reasoning surfaced, and every other caller of TextStreamer must keep
// working against a provider that never implements this.
type TextStreamerWithThought interface {
	GenerateTextStreamWithThought(ctx context.Context, systemPrompt string, userPrompt string,
		config domain.AIConfig, onDelta func(string), onThought func(string)) (string, error)
}

// generateMaybeStreaming asks a TextGenerator for text, streaming it if that
// generator happens to be able to.
//
// Shared by the callers that want deltas when they are available and do not care
// when they are not. The fallback emits one delta with the whole text so those
// callers have a single code path; empty text emits none, because the HTTP writer
// treats the first delta as the point of no return for the status code.
func generateMaybeStreaming(ctx context.Context, generator TextGenerator,
	systemPrompt, userPrompt string, config domain.AIConfig, onDelta func(string)) (string, error) {
	if streamer, ok := generator.(TextStreamer); ok {
		return streamer.GenerateTextStream(ctx, systemPrompt, userPrompt, config, onDelta)
	}
	text, err := generator.GenerateText(ctx, systemPrompt, userPrompt, config)
	if err == nil && text != "" && onDelta != nil {
		onDelta(text)
	}
	return text, err
}

// generateMaybeStreamingWithThought is generateMaybeStreaming plus onThought,
// for the one caller (the ask panel) that wants the model's reasoning as well
// as its answer. A generator that cannot stream thoughts still answers
// normally; onThought then simply never fires.
func generateMaybeStreamingWithThought(ctx context.Context, generator TextGenerator,
	systemPrompt, userPrompt string, config domain.AIConfig, onDelta func(string), onThought func(string)) (string, error) {
	if streamer, ok := generator.(TextStreamerWithThought); ok {
		return streamer.GenerateTextStreamWithThought(ctx, systemPrompt, userPrompt, config, onDelta, onThought)
	}
	return generateMaybeStreaming(ctx, generator, systemPrompt, userPrompt, config, onDelta)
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
	return generateMaybeStreaming(ctx, provider, systemPrompt, userPrompt, config, onDelta)
}

// GenerateTextStreamWithThought is GenerateTextStream plus onThought, forwarded
// to the resolved provider where it supports it.
func (d AnalyzerDispatcher) GenerateTextStreamWithThought(ctx context.Context, systemPrompt string, userPrompt string,
	config domain.AIConfig, onDelta func(string), onThought func(string)) (string, error) {
	provider, err := d.pick(config)
	if err != nil {
		return "", err
	}
	return generateMaybeStreamingWithThought(ctx, provider, systemPrompt, userPrompt, config, onDelta, onThought)
}

func (d AnalyzerDispatcher) AnalyzePortfolio(ctx context.Context, analysis domain.PortfolioAnalysis, config domain.AIConfig) (string, error) {
	provider, err := d.pick(config)
	if err != nil {
		return "", err
	}
	return provider.AnalyzePortfolio(ctx, analysis, config)
}
