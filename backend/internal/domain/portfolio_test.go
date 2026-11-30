package domain_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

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
	if err == nil || !strings.Contains(err.Error(), "金额") {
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
	if len(args) != 2 || args[1] != "@agentclientprotocol/claude-agent-acp@0.70.0" {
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

func TestAIConfigModelLabel(t *testing.T) {
	cases := []struct {
		name string
		cfg  domain.AIConfig
		want string
	}{
		{"openai with model", domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, ModelName: "gpt-4o-mini"}, "gpt-4o-mini"},
		{"openai empty model", domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}, "未配置"},
		{"claude default", domain.AIConfig{Provider: domain.AIProviderACP, ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentClaudeCode}}, "默认（agent 决定）"},
		{"claude opus 1m alias", domain.AIConfig{Provider: domain.AIProviderACP, ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentClaudeCode, Model: "opus[1m]"}}, "Opus（1M 上下文）"},
		{"claude sonnet alias", domain.AIConfig{Provider: domain.AIProviderACP, ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentClaudeCode, Model: "sonnet"}}, "Sonnet"},
		{"claude haiku alias", domain.AIConfig{Provider: domain.AIProviderACP, ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentClaudeCode, Model: "haiku"}}, "Haiku"},
		// 完整模型 id 也被 agent 接受（历史配置里存的就是这种），此时原样显示而不是猜代际。
		{"claude full model id", domain.AIConfig{Provider: domain.AIProviderACP, ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentClaudeCode, Model: "claude-sonnet-5"}}, "claude-sonnet-5"},
		{"codex with model", domain.AIConfig{Provider: domain.AIProviderACP, ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentCodex, Model: "gpt-5"}}, "gpt-5"},
		{"codex empty", domain.AIConfig{Provider: domain.AIProviderACP, ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentCodex}}, "Codex"},
		{"custom acp", domain.AIConfig{Provider: domain.AIProviderACP, ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentCustom}}, "自定义 ACP"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.cfg.ModelLabel(); got != tc.want {
				t.Fatalf("ModelLabel() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAIConfigValidateMessagesAreActionable(t *testing.T) {
	// These strings reach the user verbatim: the task centre, the job run log
	// and the settings page all render them.
	cases := []struct {
		name string
		cfg  domain.AIConfig
		want string
	}{
		{"missing key", domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, BaseURL: "https://x"}, "API Key"},
		{"missing base url", domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, APIKey: "sk"}, "Base URL"},
		{"missing acp command", domain.AIConfig{Provider: domain.AIProviderACP}, "ACP 启动命令"},
		{"bad provider", domain.AIConfig{Provider: "bogus"}, "provider"},
	}
	for _, tc := range cases {
		err := tc.cfg.Validate()
		if err == nil {
			t.Fatalf("%s: expected an error", tc.name)
		}
		if !errors.Is(err, domain.ErrInvalidAIConfig) {
			t.Fatalf("%s: expected ErrInvalidAIConfig, got %v", tc.name, err)
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: expected the message to mention %q, got %q", tc.name, tc.want, err.Error())
		}
	}
}

// A live ACP run streams session updates the whole time it works, so silence —
// not elapsed time — is what tells a hung agent apart from a slow one. Timeout()
// is only the backstop, and StallTimeout() must never outlive it or a user who
// tightens the ceiling would get no stall detection at all.
func TestACPConfigStallTimeoutStaysUnderTheCeiling(t *testing.T) {
	// An unbounded ceiling leaves the stall window at its default.
	defaultStall := domain.ACPConfig{}.StallTimeout()
	cases := []struct {
		name        string
		seconds     int
		wantCeiling time.Duration
		wantStall   time.Duration
	}{
		// The default is read from the type rather than copied in: this table is
		// about the clamping rule, and duplicating the number is what turned
		// tuning the window into a failing test that had found nothing.
		{"unset uses generous ceiling", 0, 15 * time.Minute, defaultStall},
		{"ceiling above stall keeps stall", 600, 10 * time.Minute, defaultStall},
		{"ceiling below stall clamps stall", 45, 45 * time.Second, 45 * time.Second},
	}
	for _, tc := range cases {
		cfg := domain.ACPConfig{TimeoutSeconds: tc.seconds}
		if got := cfg.Timeout(); got != tc.wantCeiling {
			t.Fatalf("%s: Timeout() = %s, want %s", tc.name, got, tc.wantCeiling)
		}
		if got := cfg.StallTimeout(); got != tc.wantStall {
			t.Fatalf("%s: StallTimeout() = %s, want %s", tc.name, got, tc.wantStall)
		}
		if cfg.StallTimeout() > cfg.Timeout() {
			t.Fatalf("%s: stall %s outlives ceiling %s", tc.name, cfg.StallTimeout(), cfg.Timeout())
		}
	}
}

// opencode 自己就是 ACP agent：命令是 `opencode acp`，不经过 npx 适配器包。
func TestOpenCodeACPCommandAndLabel(t *testing.T) {
	cfg := domain.AIConfig{Provider: domain.AIProviderACP, ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentOpenCode}}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	cmd, args := cfg.ACPConfig.CommandLine()
	if cmd != "opencode" || len(args) != 1 || args[0] != "acp" {
		t.Fatalf("CommandLine() = %q %v, want opencode [acp]", cmd, args)
	}
	if got := cfg.ModelLabel(); got != "OpenCode（默认模型）" {
		t.Errorf("ModelLabel() = %q", got)
	}
	cfg.ACPConfig.Model = "opencode-go/deepseek-v4.1-flash"
	if got := cfg.ModelLabel(); got != "opencode-go/deepseek-v4.1-flash" {
		t.Errorf("ModelLabel() = %q", got)
	}
}
