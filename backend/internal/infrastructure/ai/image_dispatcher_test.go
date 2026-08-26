package ai

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type stubImageAnalyzer struct {
	called bool
	report string
}

func (s *stubImageAnalyzer) GenerateFromImage(_ context.Context, _ string, _ string, _ application.ImportImage, _ domain.AIConfig) (string, error) {
	s.called = true
	return s.report, nil
}

// The screenshot importer used to gate itself on provider == openai_compatible,
// because that was the only provider with an image path at all. Routing images
// the same way text is routed is what lets the importer stop asking.
func TestImageAnalyzerDispatcherRoutesOpenAICompatibleByDefault(t *testing.T) {
	openAI := &stubImageAnalyzer{report: "openai"}
	acp := &stubImageAnalyzer{report: "acp"}
	dispatcher := NewImageAnalyzerDispatcherWithProviders(openAI, acp)

	report, err := dispatcher.GenerateFromImage(context.Background(), "sys", "user", application.ImportImage{}, domain.AIConfig{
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

func TestImageAnalyzerDispatcherRoutesACP(t *testing.T) {
	openAI := &stubImageAnalyzer{report: "openai"}
	acp := &stubImageAnalyzer{report: "acp"}
	dispatcher := NewImageAnalyzerDispatcherWithProviders(openAI, acp)

	report, err := dispatcher.GenerateFromImage(context.Background(), "sys", "user", application.ImportImage{}, domain.AIConfig{
		Provider:  domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{Agent: "claude-code"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if report != "acp" || !acp.called || openAI.called {
		t.Fatalf("unexpected route: report=%q openai=%v acp=%v", report, openAI.called, acp.called)
	}
}

func TestImageAnalyzerDispatcherRejectsUnknownProvider(t *testing.T) {
	dispatcher := NewImageAnalyzerDispatcherWithProviders(&stubImageAnalyzer{}, &stubImageAnalyzer{})

	_, err := dispatcher.GenerateFromImage(context.Background(), "sys", "user", application.ImportImage{}, domain.AIConfig{
		Provider: domain.AIProvider("gemini"),
	})
	if !errors.Is(err, domain.ErrInvalidAIConfig) {
		t.Fatalf("want ErrInvalidAIConfig, got %v", err)
	}
}
