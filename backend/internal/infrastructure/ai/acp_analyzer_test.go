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
