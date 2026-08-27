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

// The reader wants the call and the numbers under it, not five sections to read
// before either is clear. Where the lead-in sits is part of the contract rather
// than a style preference: the panel folds everything from the first ## down, so
// a conclusion written under a heading is a conclusion nobody sees.
func TestPortfolioAnalysisPromptLeadsWithTheConclusion(t *testing.T) {
	system, _, err := BuildPortfolioAnalysisMessages(domain.PortfolioAnalysis{})
	if err != nil {
		t.Fatalf("BuildPortfolioAnalysisMessages: %v", err)
	}
	for _, needle := range []string{
		"必须在任何 ## 标题之前", // 前端就是从第一个 ## 开始折的
		"必须带数字与口径",     // 没有数字的「集中度偏高」不构成依据
		"压缩不得牺牲口径",     // 限字最容易先牺牲掉限定语，而限定语才是依据可信的原因
	} {
		if !strings.Contains(system, needle) {
			t.Fatalf("系统提示词缺少报告形状约束 %q:\n%s", needle, system)
		}
	}
}

// The disclaimer is identical every time and three downstream channels already
// carry it (界面的 AIDisclaimer、导出的 reportForExport、报表的 reportgen.Disclaimer),
// so asking the model for it spends tokens and lets the wording drift.
func TestPortfolioAnalysisPromptDoesNotAskForADisclaimer(t *testing.T) {
	system, _, err := BuildPortfolioAnalysisMessages(domain.PortfolioAnalysis{})
	if err != nil {
		t.Fatalf("BuildPortfolioAnalysisMessages: %v", err)
	}
	if strings.Contains(system, "固定免责声明") {
		t.Fatalf("系统提示词仍在要求模型写免责声明:\n%s", system)
	}
}
