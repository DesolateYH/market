package ai

import (
	"context"
	"encoding/json"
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

// A value missing from the advertised list is still sent: the list is what the
// dropdown shows, not what the agent accepts. claude-agent-acp advertises four
// aliases but honors full model ids too, so filtering client-side would silently
// downgrade every config that stored one. If the agent really rejects it, the
// run continues on the agent's default — the rejection is logged, not fatal.
func TestACPAnalyzerSendsAModelValueTheAgentDidNotAdvertise(t *testing.T) {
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
echo "$line" > ` + setFile + `
printf '{"jsonrpc":"2.0","id":3,"error":{"code":-32603,"message":"Invalid value for config option model: unlisted"}}\n'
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
	report, err := analyzer.GenerateText(ctx, "sys", "user", domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:          domain.AIACPAgentCustom,
			Command:        agentPath,
			TimeoutSeconds: 3,
			Model:          "unlisted",
		},
	})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	if report != "ok" {
		t.Fatalf("a rejected config option must not fail the run, got report %q", report)
	}
	got, err := os.ReadFile(setFile)
	if err != nil {
		t.Fatalf("set_config_option not sent: %v", err)
	}
	if s := string(got); !strings.Contains(s, `"value":"unlisted"`) {
		t.Fatalf("unexpected set_config_option payload: %s", s)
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

// claude no longer short-circuits to a hardcoded option list: claude-agent-acp
// returns real configOptions from session/new, so the probe must actually launch
// the agent and report what that build offers. The fake below impersonates the
// global claude-agent-acp binary via PATH.
func TestACPAnalyzerProbeOptionsLaunchesTheClaudeAgent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake agent uses sh")
	}
	dir := t.TempDir()
	script := `#!/bin/sh
read line
printf '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false}}}\n'
read line
printf '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"sess-test","configOptions":[{"type":"select","id":"model","category":"model","name":"Model","currentValue":"default","options":[{"value":"default","name":"Default (recommended)"},{"value":"sonnet","name":"Sonnet"}]},{"type":"select","id":"effort","category":"thought_level","name":"Effort","currentValue":"high","options":[{"value":"low","name":"Low"},{"value":"max","name":"Max"}]}]}}\n'
while read line; do :; done
`
	if err := os.WriteFile(filepath.Join(dir, "claude-agent-acp"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	analyzer := NewACPAnalyzer()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	opts, err := analyzer.ProbeOptions(ctx, domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:          domain.AIACPAgentClaudeCode,
			TimeoutSeconds: 3,
		},
	})
	if err != nil {
		t.Fatalf("ProbeOptions: %v", err)
	}
	byCat := map[string]domain.ACPProbedOption{}
	for _, o := range opts {
		byCat[o.Category] = o
	}
	model, ok := byCat["model"]
	if !ok {
		t.Fatalf("no model option probed: %+v", opts)
	}
	if model.CurrentValue != "default" || len(model.Values) != 2 || model.Values[1].ID != "sonnet" {
		t.Fatalf("model option must come from the agent, got %+v", model)
	}
	thought, ok := byCat["thought_level"]
	if !ok {
		t.Fatalf("no thought_level option probed: %+v", opts)
	}
	if thought.ID != "effort" || thought.CurrentValue != "high" {
		t.Fatalf("thought_level option must come from the agent, got %+v", thought)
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

// The private session/set_model request is gone: claude-agent-acp exposes model
// and effort as ordinary ACP configOptions, so claude takes the same path every
// other agent takes. This test pins that — the fake impersonates the global
// claude-agent-acp binary and records what arrives.
func TestClaudeAgentModelSentViaStandardConfigOption(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake agent uses sh")
	}
	dir := t.TempDir()
	setFile := filepath.Join(dir, "setconfig.json")
	script := `#!/bin/sh
read line
printf '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false}}}\n'
read line
printf '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"sess-test","configOptions":[{"type":"select","id":"model","category":"model","name":"Model","currentValue":"default","options":[{"value":"default","name":"Default"},{"value":"sonnet","name":"Sonnet"}]}]}}\n'
read line
echo "$line" > ` + setFile + `
printf '{"jsonrpc":"2.0","id":3,"result":{"configOptions":[]}}\n'
read line
printf '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"sess-test","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"ok"}}}}\n'
printf '{"jsonrpc":"2.0","id":4,"result":{}}\n'
while read line; do :; done
`
	if err := os.WriteFile(filepath.Join(dir, "claude-agent-acp"), []byte(script), 0o755); err != nil {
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
			Model:          "sonnet",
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
		t.Fatalf("set_config_option not sent: %v", err)
	}
	s := string(got)
	if strings.Contains(s, "set_model") {
		t.Fatalf("the private set_model request must be gone: %s", s)
	}
	if !strings.Contains(s, `"session/set_config_option"`) || !strings.Contains(s, `"configId":"model"`) || !strings.Contains(s, `"value":"sonnet"`) {
		t.Fatalf("unexpected set_config_option payload: %s", s)
	}
}

// An unset model leaves the agent alone. "default" is now a real selectable value
// (the agent picks), so "" is the only "don't touch it" signal left — the fake
// advertises a model option and would record any request that arrived.
func TestACPAnalyzerSendsNothingWhenNoModelIsChosen(t *testing.T) {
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
printf '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"sess-test","configOptions":[{"type":"select","id":"model","category":"model","name":"Model","currentValue":"default","options":[{"value":"default","name":"Default"}]}]}}\n'
read line
case "$line" in *set_config_option*) echo "$line" > ` + setFile + ` ;; esac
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
		},
	})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	if report != "ok" {
		t.Fatalf("unexpected report: %q", report)
	}
	if _, err := os.Stat(setFile); !os.IsNotExist(err) {
		t.Fatalf("no config option must be sent when none is configured")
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
	binPath := filepath.Join(dir, "claude-agent-acp")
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
	if cmd != "npx" || len(args) != 2 || args[1] != "@agentclientprotocol/claude-agent-acp@0.70.0" {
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

// session/new must carry an absolute cwd. claude-agent-acp rejects an empty one
// outright ("`cwd` must be an absolute path, but received: ") where the old
// claude-code-acp accepted it — and every stored config has cwd empty, so without
// this the migration would have taken the whole AI feature down at handshake.
func TestACPSessionSendsAnAbsoluteScratchCwdWhenNoneIsConfigured(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake agent uses sh")
	}
	dir := t.TempDir()
	agentPath := filepath.Join(dir, "fake-acp-agent.sh")
	sessionFile := filepath.Join(dir, "newsession.json")
	script := `#!/bin/sh
read line
printf '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false}}}\n'
read line
echo "$line" > ` + sessionFile + `
printf '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"sess-test"}}\n'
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

	raw, err := os.ReadFile(sessionFile)
	if err != nil {
		t.Fatalf("session/new not sent: %v", err)
	}
	var sent struct {
		Params struct {
			Cwd string `json:"cwd"`
		} `json:"params"`
	}
	if err := json.Unmarshal(raw, &sent); err != nil {
		t.Fatalf("session/new is not JSON: %v\n%s", err, raw)
	}
	if sent.Params.Cwd == "" || !filepath.IsAbs(sent.Params.Cwd) {
		t.Fatalf("cwd must be a non-empty absolute path, got %q", sent.Params.Cwd)
	}
	// The scratch directory belongs to the session and must not outlive it.
	if _, err := os.Stat(sent.Params.Cwd); !os.IsNotExist(err) {
		t.Fatalf("scratch cwd %q survived cleanup (stat err = %v)", sent.Params.Cwd, err)
	}
}

// A configured cwd is honored as-is (made absolute), not replaced by the scratch dir.
func TestACPSessionKeepsTheConfiguredCwd(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake agent uses sh")
	}
	dir := t.TempDir()
	agentPath := filepath.Join(dir, "fake-acp-agent.sh")
	sessionFile := filepath.Join(dir, "newsession.json")
	want := t.TempDir()
	script := `#!/bin/sh
read line
printf '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false}}}\n'
read line
echo "$line" > ` + sessionFile + `
printf '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"sess-test"}}\n'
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
	if _, err := analyzer.GenerateText(ctx, "sys", "user", domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:          domain.AIACPAgentCustom,
			Command:        agentPath,
			Cwd:            want,
			TimeoutSeconds: 3,
		},
	}); err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	raw, err := os.ReadFile(sessionFile)
	if err != nil {
		t.Fatalf("session/new not sent: %v", err)
	}
	if !strings.Contains(string(raw), want) {
		t.Fatalf("configured cwd %q not sent: %s", want, raw)
	}
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("a configured cwd must not be deleted: %v", err)
	}
}

// The Claude ACP agent refuses to launch when CLAUDECODE is set (nested-session guard).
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
