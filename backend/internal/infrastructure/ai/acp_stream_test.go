package ai

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"market-backend/internal/domain"

	acp "github.com/coder/acp-go-sdk"
)

// textChunk builds the notification an agent sends for one piece of report text.
func textChunk(text string) acp.SessionNotification {
	return acp.SessionNotification{
		SessionId: "sess-test",
		Update: acp.SessionUpdate{
			AgentMessageChunk: &acp.SessionUpdateAgentMessageChunk{
				Content: acp.TextBlock(text),
			},
		},
	}
}

// The whole point of streaming: the text is handed over while the agent is still
// writing, not collected and returned at the end. A report that only arrives
// complete is what made a slow answer indistinguishable from a hung one.
func TestACPGenerateTextStreamHandsOverEachChunkAsItArrives(t *testing.T) {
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
printf '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"sess-test","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"甲"}}}}\n'
printf '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"sess-test","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"乙"}}}}\n'
printf '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"sess-test","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"丙"}}}}\n'
printf '{"jsonrpc":"2.0","id":3,"result":{}}\n'
while read line; do :; done
`
	if err := os.WriteFile(agentPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var got []string
	analyzer := NewACPAnalyzer()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	report, err := analyzer.GenerateTextStream(ctx, "sys", "user", domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:          domain.AIACPAgentCustom,
			Command:        agentPath,
			TimeoutSeconds: 3,
		},
	}, func(text string) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, text)
	})
	if err != nil {
		t.Fatalf("GenerateTextStream: %v", err)
	}
	if report != "甲乙丙" {
		t.Fatalf("full report = %q, want 甲乙丙", report)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 3 || got[0] != "甲" || got[1] != "乙" || got[2] != "丙" {
		t.Fatalf("onDelta got %q, want each chunk separately", got)
	}
}

// A nil callback is the non-streaming case, and it must not panic — every other
// caller of startACPSession passes nil.
func TestACPGenerateTextStreamAcceptsANilCallback(t *testing.T) {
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
	report, err := analyzer.GenerateTextStream(ctx, "sys", "user", domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:          domain.AIACPAgentCustom,
			Command:        agentPath,
			TimeoutSeconds: 3,
		},
	}, nil)
	if err != nil || report != "ok" {
		t.Fatalf("GenerateTextStream with nil callback: report=%q err=%v", report, err)
	}
}

/*
onDelta must not run while SessionUpdate holds the client's mutex.

It writes the HTTP response and can block on a slow reader. Under the lock that
would also block the stall watchdog's lastSeen(), so a slow reader would be
diagnosed as a hung agent and killed as one.

The test states the invariant directly: a callback that touches the same mutex
deadlocks if it is called from inside the locked section, because sync.Mutex is
not reentrant. A hang, not a slow path — hence the timeout rather than a bare
call.
*/
func TestACPClientCallbackRunsOutsideTheClientLock(t *testing.T) {
	client := &acpAnalysisClient{}
	done := make(chan struct{})
	client.onDelta = func(string) {
		_ = client.lastSeen()
		close(done)
	}
	go func() { _ = client.SessionUpdate(context.Background(), textChunk("甲")) }()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("onDelta was called while holding acpAnalysisClient.mu — deadlocked")
	}
}

// Non-text updates are heartbeats, not report content. Emitting a delta for them
// would put empty strings on the wire and commit the HTTP response before the
// model has written anything, which is exactly what the deferred-header rule in
// the NDJSON writer depends on not happening.
func TestACPClientEmitsNoDeltaForANonTextUpdate(t *testing.T) {
	client := &acpAnalysisClient{}
	calls := 0
	client.onDelta = func(string) { calls++ }
	if err := client.SessionUpdate(context.Background(), acp.SessionNotification{
		SessionId: "sess-test",
		Update: acp.SessionUpdate{
			AgentThoughtChunk: &acp.SessionUpdateAgentThoughtChunk{Content: acp.TextBlock("thinking")},
		},
	}); err != nil {
		t.Fatalf("SessionUpdate: %v", err)
	}
	if calls != 0 {
		t.Fatalf("onDelta called %d times for a thought chunk, want 0", calls)
	}
}
