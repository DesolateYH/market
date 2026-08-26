package ai

import (
	"context"
	"fmt"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

// ProviderImageAnalyzer is the image half of a provider, kept apart from
// ProviderAnalyzer on purpose.
//
// Adding GenerateFromImage to ProviderAnalyzer would break every test double
// that implements it, across packages that have nothing to do with images — the
// same lesson `ManagedPortfolioRepo` was split out for. A provider that cannot
// read an image simply does not implement this one.
type ProviderImageAnalyzer interface {
	GenerateFromImage(ctx context.Context, systemPrompt string, userPrompt string, img application.ImportImage, config domain.AIConfig) (string, error)
}

// ImageAnalyzerDispatcher routes one image to the configured provider, the way
// AnalyzerDispatcher routes text.
//
// Before this existed the screenshot importer gated itself on
// `provider == openai_compatible`, because OpenAIAnalyzer was the only thing in
// the repository with an image path. That check was a stand-in for "can this
// provider read a picture", and it answered no for ACP even after ACP could —
// so every screenshot on an ACP deployment went to OCR instead, silently.
type ImageAnalyzerDispatcher struct {
	openAICompatible ProviderImageAnalyzer
	acp              ProviderImageAnalyzer
}

func NewImageAnalyzerDispatcher() ImageAnalyzerDispatcher {
	return NewImageAnalyzerDispatcherWithProviders(NewOpenAIAnalyzer(), NewACPAnalyzer())
}

func NewImageAnalyzerDispatcherWithProviders(openAICompatible ProviderImageAnalyzer, acp ProviderImageAnalyzer) ImageAnalyzerDispatcher {
	return ImageAnalyzerDispatcher{openAICompatible: openAICompatible, acp: acp}
}

func (d ImageAnalyzerDispatcher) GenerateFromImage(ctx context.Context, systemPrompt string, userPrompt string, img application.ImportImage, config domain.AIConfig) (string, error) {
	switch config.NormalizedProvider() {
	case domain.AIProviderOpenAICompatible:
		return d.openAICompatible.GenerateFromImage(ctx, systemPrompt, userPrompt, img, config)
	case domain.AIProviderACP:
		return d.acp.GenerateFromImage(ctx, systemPrompt, userPrompt, img, config)
	default:
		return "", fmt.Errorf("%w：不支持的 provider %q", domain.ErrInvalidAIConfig, config.Provider)
	}
}
