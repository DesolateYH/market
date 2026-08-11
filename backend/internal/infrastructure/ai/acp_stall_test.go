package ai

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"

	acp "github.com/coder/acp-go-sdk"
)

func acpThoughtNotification() acp.SessionNotification {
	return acp.SessionNotification{
		SessionId: "sess-test",
		Update: acp.SessionUpdate{
			AgentThoughtChunk: &acp.SessionUpdateAgentThoughtChunk{Content: acp.TextBlock("正在思考")},
		},
	}
}

// writeFakeAgent drops a shell agent that speaks just enough ACP over stdio to
// reach session/prompt, then hands control to body.
func writeFakeAgent(t *testing.T, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell fake agent uses sh")
	}
	path := filepath.Join(t.TempDir(), "fake-acp-agent.sh")
	script := `#!/bin/sh
read line
printf '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false}}}\n'
read line
printf '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"sess-test"}}\n'
read line
` + body
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func chunk(text string) string {
	return `printf '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"sess-test","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"` + text + `"}}}}\n'` + "\n"
}

func acpTextConfig(t *testing.T, command string, timeoutSeconds int) domain.AIConfig {
	t.Helper()
	return domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:          domain.AIACPAgentCustom,
			Command:        command,
			TimeoutSeconds: timeoutSeconds,
		},
	}
}

// A hung agent used to sit undetected until the whole wall-clock budget ran
// out — 300s in production, and it reported nothing about why. Silence is the
// signal, so the watchdog must fire on the stall window and say so, long before
// the ceiling.
func TestACPPromptFailsFastWhenAgentGoesSilent(t *testing.T) {
	agent := writeFakeAgent(t, chunk("开始分析")+"while read line; do :; done\n")

	analyzer := ACPAnalyzer{stall: 300 * time.Millisecond}
	// Ceiling far above the stall window: if the stall watchdog is what fires,
	// this test finishes in well under a second.
	config := acpTextConfig(t, agent, 30)

	start := time.Now()
	_, err := analyzer.GenerateText(context.Background(), "system", "user", config)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected the silent agent to be reported as stalled")
	}
	if !errors.Is(err, errACPStalled) {
		t.Fatalf("expected errACPStalled, got %v", err)
	}
	if elapsed > 5*time.Second {
		t.Fatalf("stall took %s to detect; the ceiling fired instead of the watchdog", elapsed)
	}
	if !strings.Contains(err.Error(), "静默") {
		t.Fatalf("error should say the agent went quiet, got %q", err.Error())
	}
}

// The bug this whole change exists for: a generation that keeps streaming is
// working, however long it takes, and must not be killed for being slow.
func TestACPPromptSurvivesRunLongerThanTheStallWindow(t *testing.T) {
	body := `i=0
while [ $i -lt 12 ]; do
  ` + chunk("片段") + `  sleep 0.1
  i=$((i+1))
done
printf '{"jsonrpc":"2.0","id":3,"result":{}}\n'
while read line; do :; done
`
	agent := writeFakeAgent(t, body)

	// Total run (~1.2s) is triple the stall window, but no single gap reaches
	// it, so the run must be left alone.
	analyzer := ACPAnalyzer{stall: 400 * time.Millisecond}
	config := acpTextConfig(t, agent, 0)

	report, err := analyzer.GenerateText(context.Background(), "system", "user", config)
	if err != nil {
		t.Fatalf("a continuously streaming run was killed: %v", err)
	}
	if strings.Count(report, "片段") != 12 {
		t.Fatalf("expected all 12 streamed chunks, got %q", report)
	}
}

// The ceiling is still a real backstop: an agent that chatters forever without
// ever answering would otherwise hold a task worker indefinitely.
func TestACPPromptCeilingStopsAnEndlesslyChatteringAgent(t *testing.T) {
	body := `while true; do
  ` + chunk("噪音") + `  sleep 0.05
done
`
	agent := writeFakeAgent(t, body)

	// Stall window it will never hit, so only the ceiling can end this.
	analyzer := ACPAnalyzer{stall: 30 * time.Second}
	config := acpTextConfig(t, agent, 1)

	start := time.Now()
	_, err := analyzer.GenerateText(context.Background(), "system", "user", config)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected the ceiling to stop the run")
	}
	if !errors.Is(err, errACPCeiling) {
		t.Fatalf("expected errACPCeiling, got %v", err)
	}
	if elapsed > 10*time.Second {
		t.Fatalf("ceiling took %s to fire", elapsed)
	}
	if !strings.Contains(err.Error(), "Timeout Seconds") {
		t.Fatalf("error should point at the setting that raises the ceiling, got %q", err.Error())
	}
}

// Every session update counts as a heartbeat, not just the ones that carry
// report text: an agent working through tool calls or thinking is alive even
// though Report() has not grown.
func TestACPSessionUpdateCountsNonTextUpdatesAsActivity(t *testing.T) {
	client := &acpAnalysisClient{}
	client.touch()
	before := client.lastSeen()

	time.Sleep(10 * time.Millisecond)
	if err := client.SessionUpdate(context.Background(), acpThoughtNotification()); err != nil {
		t.Fatalf("SessionUpdate: %v", err)
	}

	if !client.lastSeen().After(before) {
		t.Fatal("a thought chunk should count as activity")
	}
	if client.Report() != "" {
		t.Fatalf("a thought chunk must not enter the report, got %q", client.Report())
	}
}
