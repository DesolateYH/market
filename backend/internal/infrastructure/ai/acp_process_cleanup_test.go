//go:build !windows

package ai

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"market-backend/internal/domain"
)

// The ACP agent may spawn its own child processes (e.g. codex spawns MCP workers)
// that outlive the agent and keep the stdout pipe open. cleanup() must kill the
// whole process group, not just the direct child, so no orphans linger.
func TestACPSessionKillsChildProcessTree(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("process-group kill is unix-only")
	}
	dir := t.TempDir()
	agentPath := filepath.Join(dir, "fake-acp-agent.sh")
	pidFile := filepath.Join(dir, "grandchild.pid")
	// The fake agent spawns a long-lived background grandchild and records its PID,
	// then speaks a minimal session. The grandchild must be reaped by cleanup().
	script := `#!/bin/sh
sleep 60 &
echo $! > ` + pidFile + `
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

	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("grandchild pid not recorded: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatalf("bad pid %q: %v", raw, err)
	}

	// After GenerateText returns, cleanup() has run. Poll briefly for the
	// grandchild to disappear (signal 0 probes liveness without killing).
	for i := 0; i < 40; i++ {
		if err := syscall.Kill(pid, 0); err != nil {
			return // process gone — success
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL) // don't leak the sleep if the test fails
	t.Fatalf("grandchild process %d still alive after cleanup", pid)
}
