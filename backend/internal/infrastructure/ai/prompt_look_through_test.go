package ai

import (
	"strings"
	"testing"

	"market-backend/internal/domain"
)

// The model must be told the evidence is missing, not merely left without it.
// Given holdings and no underlying data it will discuss sector exposure
// inferred from fund names, which reads exactly like a real look-through.
func TestPortfolioPromptSaysWhenThereIsNoLookThrough(t *testing.T) {
	system, _, err := BuildPortfolioAnalysisMessages(domain.PortfolioAnalysis{})
	if err != nil {
		t.Fatalf("构造提示词失败: %v", err)
	}
	if !strings.Contains(system, "未取到任何基金的持仓穿透数据") {
		t.Fatal("缺少穿透数据时，系统提示词必须明说")
	}
	if !strings.Contains(system, "不要推测底层个股") {
		t.Fatal("缺少穿透数据时必须禁止模型自行推测底层暴露")
	}
}

// An empty result is not the same as no field: a look-through that resolved
// nothing carries the same risk of being filled in by the model.
func TestPortfolioPromptTreatsAnEmptyLookThroughAsMissing(t *testing.T) {
	system, _, err := BuildPortfolioAnalysisMessages(domain.PortfolioAnalysis{
		LookThrough: &domain.LookThroughResult{
			UncoveredFunds: []domain.UncoveredFund{{Code: "999999", Reason: "上游返回 404"}},
		},
	})
	if err != nil {
		t.Fatalf("构造提示词失败: %v", err)
	}
	if !strings.Contains(system, "未取到任何基金的持仓穿透数据") {
		t.Fatal("空的穿透结果应与缺失同等对待")
	}
}

func TestPortfolioPromptCarriesTheLookThroughAndItsCoverageCaveat(t *testing.T) {
	analysis := domain.PortfolioAnalysis{
		LookThrough: &domain.LookThroughResult{
			CoveredAmount:       10000,
			WeightedCoveragePct: 62.5,
			Stocks: []domain.LookThroughStock{
				{StockCode: "600519", StockName: "贵州茅台", Amount: 1800, WeightPct: 18, ViaFunds: []string{"110022"}},
			},
		},
	}
	system, user, err := BuildPortfolioAnalysisMessages(analysis)
	if err != nil {
		t.Fatalf("构造提示词失败: %v", err)
	}
	if strings.Contains(system, "未取到任何基金的持仓穿透数据") {
		t.Fatal("有穿透数据时不应附加缺失说明")
	}
	if !strings.Contains(system, "必须在结论旁写明覆盖率") {
		t.Fatal("系统提示词必须要求把覆盖率跟着结论一起给出")
	}
	if !strings.Contains(user, "600519") || !strings.Contains(user, "weighted_coverage_pct") {
		t.Fatal("穿透结果与覆盖率都必须进到用户消息里")
	}
}
