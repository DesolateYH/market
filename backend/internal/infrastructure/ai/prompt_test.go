package ai

import (
	"strings"
	"testing"

	"market-backend/internal/domain"
)

func TestBuildPortfolioAnalysisMessages(t *testing.T) {
	analysis := domain.PortfolioAnalysis{
		Summary: domain.PortfolioSummary{TotalAmount: 1000, HoldingsCount: 1},
		Holdings: []domain.AnalyzedHolding{
			{Code: "AAPL", Amount: 1000, Allocation: 1},
		},
		Warnings: []string{"行情数据源已关闭"},
	}

	system, user, err := BuildPortfolioAnalysisMessages(analysis)
	if err != nil {
		t.Fatalf("BuildPortfolioAnalysisMessages: %v", err)
	}
	if !strings.Contains(system, "专业、谨慎") {
		t.Fatalf("system prompt missing expected role: %s", system)
	}
	if !strings.Contains(user, "AAPL") || !strings.Contains(user, "行情数据源已关闭") {
		t.Fatalf("user prompt missing analysis json: %s", user)
	}
}
