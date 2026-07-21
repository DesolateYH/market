package ai

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func TestACPAnalyzerAppliesModelConfigOption(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake agent uses sh")
	}
	dir := t.TempDir()
	agentPath := filepath.Join(dir, "fake-acp-agent.sh")
	setFile := filepath.Join(dir, "setconfig.json")
	script := `#!/bin/sh
read line
printf '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false}}}\n'
read line
printf '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"sess-test","configOptions":[{"type":"select","id":"model","category":"model","name":"Model","currentValue":"a","options":[{"value":"gpt-5","name":"GPT-5"}]}]}}\n'
read line
echo "$line" > ` + setFile + `
printf '{"jsonrpc":"2.0","id":3,"result":{}}\n'
read line
printf '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"sess-test","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"ok"}}}}\n'
printf '{"jsonrpc":"2.0","id":4,"result":{}}\n'
while read line; do :; done
`
	if err := os.WriteFile(agentPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	analyzer := NewACPAnalyzer()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := analyzer.GenerateText(ctx, "sys", "user", domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:          domain.AIACPAgentCustom,
			Command:        agentPath,
			TimeoutSeconds: 3,
			Model:          "gpt-5",
		},
	})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	got, err := os.ReadFile(setFile)
	if err != nil {
		t.Fatalf("set_config_option not sent: %v", err)
	}
	s := string(got)
	if !strings.Contains(s, "set_config_option") || !strings.Contains(s, `"configId":"model"`) || !strings.Contains(s, `"value":"gpt-5"`) {
		t.Fatalf("unexpected set_config_option payload: %s", s)
	}
}

func TestACPAnalyzerSkipsUnavailableModelValue(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake agent uses sh")
	}
	dir := t.TempDir()
	agentPath := filepath.Join(dir, "fake-acp-agent.sh")
	setFile := filepath.Join(dir, "setconfig.json")
	script := `#!/bin/sh
read line
printf '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false}}}\n'
read line
printf '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"sess-test","configOptions":[{"type":"select","id":"model","category":"model","name":"Model","currentValue":"gpt-5","options":[{"value":"gpt-5","name":"GPT-5"}]}]}}\n'
read line
printf '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"sess-test","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"ok"}}}}\n'
printf '{"jsonrpc":"2.0","id":3,"result":{}}\n'
while read line; do :; done
`
	if err := os.WriteFile(agentPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	analyzer := NewACPAnalyzer()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	report, err := analyzer.GenerateText(ctx, "sys", "user", domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:          domain.AIACPAgentCustom,
			Command:        agentPath,
			TimeoutSeconds: 3,
			Model:          "nonexistent",
		},
	})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	if report != "ok" {
		t.Fatalf("unexpected report: %q", report)
	}
	if _, err := os.Stat(setFile); !os.IsNotExist(err) {
		t.Fatalf("set_config_option should NOT have been sent")
	}
}

func TestACPAnalyzerProbeOptions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake agent uses sh")
	}
	dir := t.TempDir()
	agentPath := filepath.Join(dir, "fake-acp-agent.sh")
	script := `#!/bin/sh
read line
printf '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false}}}\n'
read line
printf '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"sess-test","configOptions":[{"type":"select","id":"model","category":"model","name":"Model","currentValue":"gpt-5","options":[{"value":"gpt-5","name":"GPT-5"},{"value":"o3","name":"O3"}]},{"type":"select","id":"reasoning","category":"thought_level","name":"Reasoning","currentValue":"medium","options":[{"value":"low","name":"Low"},{"value":"high","name":"High"}]}]}}\n'
while read line; do :; done
`
	if err := os.WriteFile(agentPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	analyzer := NewACPAnalyzer()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	opts, err := analyzer.ProbeOptions(ctx, domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:          domain.AIACPAgentCustom,
			Command:        agentPath,
			TimeoutSeconds: 3,
		},
	})
	if err != nil {
		t.Fatalf("ProbeOptions: %v", err)
	}
	if len(opts) != 2 {
		t.Fatalf("expected 2 options, got %d: %+v", len(opts), opts)
	}
	var model *domain.ACPProbedOption
	for i := range opts {
		if opts[i].Category == "model" {
			model = &opts[i]
		}
	}
	if model == nil {
		t.Fatal("no model option")
	}
	if model.CurrentValue != "gpt-5" || len(model.Values) != 2 || model.Values[1].ID != "o3" {
		t.Fatalf("unexpected model option: %+v", model)
	}
}

func TestWithProbeFallbackClaudeFillsMissingCategories(t *testing.T) {
	got := withProbeFallback(domain.AIACPAgentClaudeCode, nil)
	byCat := map[string]domain.ACPProbedOption{}
	for _, o := range got {
		byCat[o.Category] = o
	}
	model, ok := byCat["model"]
	if !ok {
		t.Fatal("expected hardcoded model option for claude")
	}
	if model.CurrentValue != "default" || len(model.Values) != 6 || model.Values[0].ID != "default" {
		t.Fatalf("unexpected fallback model option: %+v", model)
	}
	// 新阵容必须以完整模型 id 提供（别名映射停在旧模型，见 claudeCodeFallbackOptions 注释）。
	ids := map[string]bool{}
	for _, v := range model.Values {
		ids[v.ID] = true
	}
	for _, want := range []string{"claude-fable-5", "claude-opus-4-8", "claude-sonnet-5"} {
		if !ids[want] {
			t.Fatalf("fallback model values missing %q: %+v", want, model.Values)
		}
	}
	thought, ok := byCat["thought_level"]
	if !ok {
		t.Fatal("expected hardcoded thought_level option for claude")
	}
	// Claude's effort parameter has five levels: low/medium/high/xhigh/max, default high.
	if thought.CurrentValue != "high" || len(thought.Values) != 5 {
		t.Fatalf("unexpected fallback thought_level option: %+v", thought)
	}
	wantEffort := []string{"low", "medium", "high", "xhigh", "max"}
	for i, want := range wantEffort {
		if thought.Values[i].ID != want {
			t.Fatalf("effort level %d = %q, want %q", i, thought.Values[i].ID, want)
		}
	}
}

func TestWithProbeFallbackKeepsProbedAndOnlyFillsGaps(t *testing.T) {
	probed := []domain.ACPProbedOption{
		{ID: "model", Category: "model", Name: "Model", CurrentValue: "real", Values: []domain.ACPProbedValue{{ID: "real", Name: "Real"}}},
	}
	got := withProbeFallback(domain.AIACPAgentClaudeCode, probed)
	if len(got) != 2 {
		t.Fatalf("expected probed model kept + thought_level added, got %d: %+v", len(got), got)
	}
	for _, o := range got {
		if o.Category == "model" && o.CurrentValue != "real" {
			t.Fatalf("probed model option must win over fallback: %+v", o)
		}
	}
}

func TestWithProbeFallbackSkipsNonClaudeAgents(t *testing.T) {
	for _, agent := range []domain.AIACPAgent{domain.AIACPAgentCodex, domain.AIACPAgentCustom} {
		if got := withProbeFallback(agent, nil); len(got) != 0 {
			t.Fatalf("agent %q must not get fallback options, got %+v", agent, got)
		}
	}
}

func TestACPAnalyzerProbeOptionsClaudeShortCircuits(t *testing.T) {
	// claude-code must return the fixed enum without launching a session. We give
	// it a tiny timeout and a bogus command: if it tried to probe it would error
	// or hang; instead it returns the hardcoded options instantly.
	analyzer := NewACPAnalyzer()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	opts, err := analyzer.ProbeOptions(ctx, domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:          domain.AIACPAgentClaudeCode,
			Command:        "/nonexistent/should-not-run",
			TimeoutSeconds: 1,
		},
	})
	if err != nil {
		t.Fatalf("ProbeOptions: %v", err)
	}
	want := claudeCodeFallbackOptions()
	if len(opts) != len(want) {
		t.Fatalf("expected %d fixed options, got %d: %+v", len(want), len(opts), opts)
	}
	byCat := map[string]domain.ACPProbedOption{}
	for _, o := range opts {
		byCat[o.Category] = o
	}
	if m, ok := byCat["model"]; !ok || m.CurrentValue != "default" || len(m.Values) != 6 {
		t.Fatalf("unexpected model option: %+v", byCat["model"])
	}
	if _, ok := byCat["thought_level"]; !ok {
		t.Fatalf("missing thought_level option: %+v", opts)
	}
}

func TestACPAnalyzerAnalyzePortfolioWithFakeAgent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake agent uses sh")
	}
	dir := t.TempDir()
	agentPath := filepath.Join(dir, "fake-acp-agent.sh")
	script := `#!/bin/sh
read line
printf '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false}}}\n'
read line
printf '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"sess-test"}}\n'
read line
printf '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"sess-test","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"# ACP Report\\n"}}}}\n'
printf '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"sess-test","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"分析完成"}}}}\n'
printf '{"jsonrpc":"2.0","id":3,"result":{}}\n'
while read line; do :; done
`
	if err := os.WriteFile(agentPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	analyzer := NewACPAnalyzer()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	report, err := analyzer.AnalyzePortfolio(ctx, domain.PortfolioAnalysis{
		Summary: domain.PortfolioSummary{TotalAmount: 100, HoldingsCount: 1},
		Holdings: []domain.AnalyzedHolding{
			{Code: "AAPL", Amount: 100, Allocation: 1},
		},
	}, domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:          domain.AIACPAgentCustom,
			Command:        agentPath,
			TimeoutSeconds: 3,
		},
	})
	if err != nil {
		t.Fatalf("AnalyzePortfolio: %v", err)
	}
	if !strings.Contains(report, "# ACP Report") || !strings.Contains(report, "分析完成") {
		t.Fatalf("unexpected report: %q", report)
	}
}

// claude-code-acp only honors model selection via its private session/set_model
// request (it exposes no ACP configOptions). The fake agent below impersonates
// the global claude-code-acp binary via PATH and records the set_model payload.
// This test also guards the reflect-based acpRawConnection against SDK upgrades.
func TestClaudeCodeModelSentViaSetModel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake agent uses sh")
	}
	dir := t.TempDir()
	setFile := filepath.Join(dir, "setmodel.json")
	script := `#!/bin/sh
read line
printf '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false}}}\n'
read line
printf '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"sess-test"}}\n'
read line
echo "$line" > ` + setFile + `
printf '{"jsonrpc":"2.0","id":3,"result":{}}\n'
read line
printf '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"sess-test","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"ok"}}}}\n'
printf '{"jsonrpc":"2.0","id":4,"result":{}}\n'
while read line; do :; done
`
	if err := os.WriteFile(filepath.Join(dir, "claude-code-acp"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	analyzer := NewACPAnalyzer()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	report, err := analyzer.GenerateText(ctx, "sys", "user", domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:          domain.AIACPAgentClaudeCode,
			TimeoutSeconds: 3,
			Model:          "claude-opus-4-8",
		},
	})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	if report != "ok" {
		t.Fatalf("unexpected report: %q", report)
	}
	got, err := os.ReadFile(setFile)
	if err != nil {
		t.Fatalf("session/set_model not sent: %v", err)
	}
	s := string(got)
	if !strings.Contains(s, `"session/set_model"`) || !strings.Contains(s, `"modelId":"claude-opus-4-8"`) || !strings.Contains(s, `"sessionId":"sess-test"`) {
		t.Fatalf("unexpected set_model payload: %s", s)
	}
}

// With model ""/"default" no set_model request must be sent — the fake agent
// answers the prompt as request id 3 and would stall if an extra request came first.
func TestClaudeCodeDefaultModelSkipsSetModel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake agent uses sh")
	}
	dir := t.TempDir()
	script := `#!/bin/sh
read line
printf '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false}}}\n'
read line
printf '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"sess-test"}}\n'
read line
printf '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"sess-test","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"ok"}}}}\n'
printf '{"jsonrpc":"2.0","id":3,"result":{}}\n'
while read line; do :; done
`
	if err := os.WriteFile(filepath.Join(dir, "claude-code-acp"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	analyzer := NewACPAnalyzer()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	report, err := analyzer.GenerateText(ctx, "sys", "user", domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:          domain.AIACPAgentClaudeCode,
			TimeoutSeconds: 3,
			Model:          "default",
		},
	})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	if report != "ok" {
		t.Fatalf("unexpected report: %q", report)
	}
}

// The production image bakes the ACP agents as global binaries; launching them
// directly (instead of `npx -y pkg@ver`) removes the per-call npm registry
// round-trip that dies when the foreign proxy hiccups.
func TestResolveAgentCommandPrefersGlobalBin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("PATH/exec semantics differ on windows")
	}
	dir := t.TempDir()
	binPath := filepath.Join(dir, "claude-code-acp")
	if err := os.WriteFile(binPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	cmd, args := resolveAgentCommand(domain.AIConfig{
		Provider:  domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentClaudeCode},
	})
	if cmd != binPath || len(args) != 0 {
		t.Fatalf("expected global bin %q with no args, got %q %v", binPath, cmd, args)
	}
}

func TestResolveAgentCommandFallsBackToNpx(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("PATH/exec semantics differ on windows")
	}
	t.Setenv("PATH", t.TempDir()) // no global bin anywhere

	cmd, args := resolveAgentCommand(domain.AIConfig{
		Provider:  domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentClaudeCode},
	})
	if cmd != "npx" || len(args) != 2 || args[1] != "@zed-industries/claude-code-acp@0.16.2" {
		t.Fatalf("expected npx fallback, got %q %v", cmd, args)
	}
}

func TestResolveAgentCommandKeepsCustomCommand(t *testing.T) {
	cmd, args := resolveAgentCommand(domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:   domain.AIACPAgentCustom,
			Command: "/opt/my-agent",
			Args:    []string{"--flag"},
		},
	})
	if cmd != "/opt/my-agent" || len(args) != 1 || args[0] != "--flag" {
		t.Fatalf("custom command must pass through, got %q %v", cmd, args)
	}
}

// claude-code-acp refuses to launch when CLAUDECODE is set (nested-session guard).
// startACPSession must strip CLAUDECODE from the child env so a backend started
// inside a Claude Code session can still spawn the agent.
func TestACPSessionStripsClaudecodeFromChildEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake agent uses sh")
	}
	dir := t.TempDir()
	agentPath := filepath.Join(dir, "fake-acp-agent.sh")
	envFile := filepath.Join(dir, "env.txt")
	// The fake agent records the CLAUDECODE it sees, then speaks a minimal session.
	script := `#!/bin/sh
printf 'CLAUDECODE=[%s]\n' "$CLAUDECODE" > ` + envFile + `
read line
printf '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false}}}\n'
read line
printf '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"sess-test"}}\n'
read line
printf '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"sess-test","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"ok"}}}}\n'
printf '{"jsonrpc":"2.0","id":3,"result":{}}\n'
while read line; do :; done
`
	if err := os.WriteFile(agentPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDECODE", "1") // simulate running inside a Claude Code session

	analyzer := NewACPAnalyzer()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := analyzer.GenerateText(ctx, "sys", "user", domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:          domain.AIACPAgentCustom,
			Command:        agentPath,
			TimeoutSeconds: 3,
		},
	}); err != nil {
		t.Fatalf("GenerateText: %v", err)
	}

	got, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("agent did not record env: %v", err)
	}
	if !strings.Contains(string(got), "CLAUDECODE=[]") {
		t.Fatalf("CLAUDECODE not stripped from child env: %q", string(got))
	}
}
