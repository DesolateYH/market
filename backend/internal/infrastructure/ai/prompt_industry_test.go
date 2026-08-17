package ai

import (
	"strings"
	"testing"

	"market-backend/internal/domain"
)

// Same failure mode as the look-through, one level up: given fund names and no
// classification, a model will talk confidently about sector exposure it made
// up. Saying the evidence is absent is the only thing that stops it.
func TestPortfolioPromptSaysWhenThereIsNoIndustryMix(t *testing.T) {
	system, _, err := BuildPortfolioAnalysisMessages(domain.PortfolioAnalysis{})
	if err != nil {
		t.Fatalf("构造提示词失败: %v", err)
	}
	if !strings.Contains(system, "未取到行业归类") {
		t.Fatal("缺少行业分布时，系统提示词必须明说")
	}
}

func TestPortfolioPromptCarriesTheIndustryMixAndItsDenominator(t *testing.T) {
	analysis := domain.PortfolioAnalysis{
		IndustryMix: &domain.IndustryMix{
			TotalAmount:      10000,
			ClassifiedAmount: 3800,
			Slices:           []domain.IndustrySlice{{Industry: "白酒Ⅱ", Amount: 3800, WeightPct: 38, ViaCodes: []string{"600519"}}},
			Uncategorized:    []domain.UncategorizedAmount{{Code: "110022", Name: "基金未披露部分", Amount: 6200, Reason: "只披露十大重仓"}},
		},
	}
	system, user, err := BuildPortfolioAnalysisMessages(analysis)
	if err != nil {
		t.Fatalf("构造提示词失败: %v", err)
	}
	if strings.Contains(system, "未取到行业归类") {
		t.Fatal("有行业分布时不应附加缺失说明")
	}
	// The denominator is the whole point: 38% of the book, not 38% of what could
	// be classified, and the unclassified rest is not "no exposure".
	if !strings.Contains(system, "classified_amount") || !strings.Contains(system, "uncategorized") {
		t.Fatal("系统提示词必须解释行业占比的分母与未归类部分")
	}
	if !strings.Contains(user, "白酒") || !strings.Contains(user, "industry_mix") {
		t.Fatal("行业分布必须进到用户消息里")
	}
}
