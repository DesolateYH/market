package ai

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

type fakeProber struct {
	calls int
	opts  []domain.ACPProbedOption
}

func (f *fakeProber) ProbeOptions(ctx context.Context, config domain.AIConfig) ([]domain.ACPProbedOption, error) {
	f.calls++
	return f.opts, nil
}

func acpCfg(agent string) domain.AIConfig {
	return domain.AIConfig{Provider: domain.AIProviderACP, ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgent(agent)}}
}

func TestCachingProberServesFromCacheWithinTTL(t *testing.T) {
	inner := &fakeProber{opts: []domain.ACPProbedOption{{ID: "model"}}}
	now := int64(1000)
	c := NewCachingProber(inner, 600)
	c.now = func() int64 { return now }

	ctx := context.Background()
	if _, err := c.ProbeOptions(ctx, acpCfg("codex_cli")); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ProbeOptions(ctx, acpCfg("codex_cli")); err != nil {
		t.Fatal(err)
	}
	if inner.calls != 1 {
		t.Fatalf("expected 1 inner call (cache hit), got %d", inner.calls)
	}

	now = 2000 // beyond TTL(600)
	if _, err := c.ProbeOptions(ctx, acpCfg("codex_cli")); err != nil {
		t.Fatal(err)
	}
	if inner.calls != 2 {
		t.Fatalf("expected re-probe after TTL, got %d calls", inner.calls)
	}

	// different agent → different key → miss
	if _, err := c.ProbeOptions(ctx, acpCfg("claude_code_cli")); err != nil {
		t.Fatal(err)
	}
	if inner.calls != 3 {
		t.Fatalf("expected separate cache key per agent, got %d calls", inner.calls)
	}
}
