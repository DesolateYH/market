package ai

import (
	"context"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

func TestPickSectorsParsesDraft(t *testing.T) {
	generator := &fakeRecommendationGenerator{
		response: "```json\n{\"picks\":[{\"key\":\"yiyao\",\"reason\":\"资金回流\"}],\"warnings\":[]}\n```",
	}
	draft, err := NewSectorPickStructurerWithGenerator(generator).PickSectors(context.Background(), domain.SectorPickInput{
		Uncovered: []domain.Industry{{Key: "yiyao", Label: "医药医疗"}},
	}, domain.AIConfig{})
	if err != nil {
		t.Fatalf("PickSectors: %v", err)
	}
	if len(draft.Picks) != 1 || draft.Picks[0].Key != "yiyao" || draft.Picks[0].Reason != "资金回流" {
		t.Fatalf("解析结果不对：%+v", draft)
	}
}

func TestPickSectorsPromptCarriesUncoveredAndAllowsEmpty(t *testing.T) {
	generator := &fakeRecommendationGenerator{response: `{"picks":[]}`}
	draft, err := NewSectorPickStructurerWithGenerator(generator).PickSectors(context.Background(), domain.SectorPickInput{
		CoveredLabels: []string{"半导体/芯片"},
		Uncovered:     []domain.Industry{{Key: "yiyao", Label: "医药医疗"}},
	}, domain.AIConfig{})
	if err != nil {
		t.Fatalf("空 picks 是合法答案：%v", err)
	}
	if len(draft.Picks) != 0 {
		t.Fatalf("不应无中生有：%+v", draft)
	}
	for _, want := range []string{"yiyao", "医药医疗", "半导体/芯片", "空数组"} {
		if !strings.Contains(generator.user, want) {
			t.Fatalf("prompt 缺少 %q：%s", want, generator.user)
		}
	}
	if !strings.Contains(generator.system, "编造") {
		t.Fatalf("system prompt 缺少禁止编造数据的约束：%q", generator.system)
	}
}

// The registry's search keywords are an implementation detail of how the
// candidate pool gets built; leaking them invites the model to reason about
// them instead of about the sector.
func TestPickSectorsDoesNotLeakSearchKeywords(t *testing.T) {
	generator := &fakeRecommendationGenerator{response: `{"picks":[]}`}
	if _, err := NewSectorPickStructurerWithGenerator(generator).PickSectors(context.Background(), domain.SectorPickInput{
		Uncovered: []domain.Industry{{Key: "yiyao", Label: "医药医疗", Keywords: []string{"创新药"}}},
	}, domain.AIConfig{}); err != nil {
		t.Fatalf("PickSectors: %v", err)
	}
	if strings.Contains(generator.user, "创新药") {
		t.Fatalf("搜索关键词不应进入 prompt：%s", generator.user)
	}
}
