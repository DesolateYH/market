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

// stubStreamingProvider is a provider that can hand text over in pieces.
type stubStreamingProvider struct {
	stubProviderAnalyzer
	pieces []string
}

func (s *stubStreamingProvider) GenerateTextStream(
	_ context.Context, _ string, _ string, _ domain.AIConfig, onDelta func(string),
) (string, error) {
	s.called = true
	joined := ""
	for _, piece := range s.pieces {
		joined += piece
		if onDelta != nil {
			onDelta(piece)
		}
	}
	return joined, nil
}

func TestDispatcherStreamsFromAProviderThatCan(t *testing.T) {
	acp := &stubStreamingProvider{pieces: []string{"甲", "乙"}}
	dispatcher := NewAnalyzerDispatcherWithProviders(&stubProviderAnalyzer{report: "openai"}, acp)

	var got []string
	report, err := dispatcher.GenerateTextStream(context.Background(), "system", "user", domain.AIConfig{
		Provider:  domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentCodex},
	}, func(text string) { got = append(got, text) })
	if err != nil {
		t.Fatal(err)
	}
	if report != "甲乙" || len(got) != 2 || got[0] != "甲" || got[1] != "乙" {
		t.Fatalf("report=%q deltas=%q, want the pieces handed over separately", report, got)
	}
}

// A provider that cannot stream is not broken — it answers all at once. One
// delta carrying the whole text keeps every caller on a single code path, and is
// why the OpenAI-compatible provider needed no changes.
func TestDispatcherFallsBackToOneDeltaForAProviderThatCannot(t *testing.T) {
	openAI := &stubProviderAnalyzer{report: "整段答案"}
	dispatcher := NewAnalyzerDispatcherWithProviders(openAI, &stubProviderAnalyzer{})

	var got []string
	report, err := dispatcher.GenerateTextStream(context.Background(), "system", "user", domain.AIConfig{
		BaseURL: "https://api.openai.com/v1",
		APIKey:  "secret",
	}, func(text string) { got = append(got, text) })
	if err != nil {
		t.Fatal(err)
	}
	if report != "整段答案" || len(got) != 1 || got[0] != "整段答案" {
		t.Fatalf("report=%q deltas=%q, want exactly one delta with the whole text", report, got)
	}
}

// No delta for empty text. The NDJSON writer defers the response header until the
// first delta, so an empty one would commit the response before the model has
// written anything — and with it the 200 that a later error can no longer change.
func TestDispatcherStreamEmitsNoDeltaForEmptyText(t *testing.T) {
	dispatcher := NewAnalyzerDispatcherWithProviders(&stubProviderAnalyzer{report: ""}, &stubProviderAnalyzer{})

	calls := 0
	if _, err := dispatcher.GenerateTextStream(context.Background(), "system", "user", domain.AIConfig{
		BaseURL: "https://api.openai.com/v1",
		APIKey:  "secret",
	}, func(string) { calls++ }); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("onDelta called %d times for empty text, want 0", calls)
	}
}
