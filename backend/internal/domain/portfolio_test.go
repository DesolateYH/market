package domain_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

func TestNewHoldingNormalizesCodeAndRejectsInvalidAmount(t *testing.T) {
	holding, err := domain.NewHolding("  aapl  ", 1200.50)
	if err != nil {
		t.Fatalf("expected valid holding, got error: %v", err)
	}

	if holding.Code != "AAPL" {
		t.Fatalf("expected normalized code AAPL, got %q", holding.Code)
	}
	if holding.Amount != 1200.50 {
		t.Fatalf("expected amount 1200.50, got %f", holding.Amount)
	}

	_, err = domain.NewHolding("005827", 0)
	if err == nil || !strings.Contains(err.Error(), "amount") {
		t.Fatalf("expected amount validation error, got %v", err)
	}
}

func TestNormalizeCodeConvertsShanghaiSuffixForTuShare(t *testing.T) {
	code := domain.NormalizeTuShareCode("600519.SS")
	if code != "600519.SH" {
		t.Fatalf("expected 600519.SH, got %q", code)
	}
}

func TestAIConfigValidateOpenAICompatible(t *testing.T) {
	cfg := domain.AIConfig{
		Provider:  domain.AIProviderOpenAICompatible,
		BaseURL:   "https://api.openai.com/v1",
		APIKey:    "secret",
		ModelName: "gpt-4o-mini",
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestAIConfigValidateDefaultsProviderToOpenAICompatible(t *testing.T) {
	cfg := domain.AIConfig{
		BaseURL: "https://api.openai.com/v1",
		APIKey:  "secret",
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.NormalizedProvider() != domain.AIProviderOpenAICompatible {
		t.Fatalf("expected default provider %q, got %q", domain.AIProviderOpenAICompatible, cfg.NormalizedProvider())
	}
}

func TestAIConfigValidateACPRequiresCommand(t *testing.T) {
	cfg := domain.AIConfig{Provider: domain.AIProviderACP}
	err := cfg.Validate()
	if err == nil {
		t.Fatal("expected validation error")
	}
	if !errors.Is(err, domain.ErrInvalidAIConfig) {
		t.Fatalf("expected ErrInvalidAIConfig, got %v", err)
	}
}

func TestAIConfigValidateACPAllowsCodexPreset(t *testing.T) {
	cfg := domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent: domain.AIACPAgentCodex,
		},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	cmd, args := cfg.ACPConfig.CommandLine()
	if cmd != "npx" {
		t.Fatalf("expected npx command, got %q", cmd)
	}
	if len(args) != 2 || args[1] != "@zed-industries/codex-acp@0.16.0" {
		t.Fatalf("unexpected args: %+v", args)
	}
}

func TestAIConfigValidateACPAllowsClaudeCodePreset(t *testing.T) {
	cfg := domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent: domain.AIACPAgentClaudeCode,
		},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	cmd, args := cfg.ACPConfig.CommandLine()
	if cmd != "npx" {
		t.Fatalf("expected npx command, got %q", cmd)
	}
	if len(args) != 2 || args[1] != "@zed-industries/claude-code-acp@0.16.2" {
		t.Fatalf("unexpected args: %+v", args)
	}
}

func TestACPConfigModelThoughtLevelRoundTrip(t *testing.T) {
	cfg := domain.ACPConfig{
		Agent:        domain.AIACPAgentCodex,
		Model:        "gpt-5-codex",
		ThoughtLevel: "high",
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got domain.ACPConfig
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Model != "gpt-5-codex" || got.ThoughtLevel != "high" {
		t.Fatalf("round trip lost fields: %+v", got)
	}
	// 旧配置（无新字段）反序列化应得到空串，不报错
	var legacy domain.ACPConfig
	if err := json.Unmarshal([]byte(`{"agent":"codex_cli"}`), &legacy); err != nil {
		t.Fatalf("legacy unmarshal: %v", err)
	}
	if legacy.Model != "" || legacy.ThoughtLevel != "" {
		t.Fatalf("legacy should default empty, got %+v", legacy)
	}
}
