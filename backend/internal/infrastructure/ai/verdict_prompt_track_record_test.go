package ai

import (
	"strings"
	"testing"

	"market-backend/internal/domain"
)

func verdictTrackRecord() *domain.VerdictTrackRecord {
	accuracy := 38.5
	return &domain.VerdictTrackRecord{
		WindowDays: 180, ScoredCount: 26, CorrectCount: 10, WrongCount: 16,
		AccuracyPct: &accuracy,
		ByAction: []domain.ActionBreakdown{
			{Action: domain.VerdictActionAdd, Label: "加仓", Total: 20, Scored: 18, DecidedCount: 18, CorrectCount: 6},
			{Action: domain.VerdictActionHold, Label: "维持", Total: 9},
		},
		Note: "准确率分母为 26 条已分出对错的方向性判断",
	}
}

func TestVerdictPromptCarriesTheTrackRecord(t *testing.T) {
	prompt, err := buildVerdictUserPrompt(domain.PortfolioAnalysis{}, verdictTrackRecord())
	if err != nil {
		t.Fatalf("buildVerdictUserPrompt: %v", err)
	}
	if !strings.Contains(prompt, `"track_record"`) {
		t.Fatalf("历史结算结果没有进入输入载荷:\n%s", prompt)
	}
	if !strings.Contains(prompt, "38.5") {
		t.Fatalf("历史准确率没有进入输入载荷:\n%s", prompt)
	}
	// The denominator travels with the ratio: a bare 38% reads as a fact about
	// the world.
	if !strings.Contains(prompt, "准确率分母为 26 条") {
		t.Fatalf("口径说明没有跟着数字一起送:\n%s", prompt)
	}
	// The analysis stays addressable by name now that it shares the payload.
	if !strings.Contains(prompt, `"analysis"`) {
		t.Fatalf("本次分析应仍在载荷里且可指名:\n%s", prompt)
	}
}

// Left unconstrained the record becomes evidence about a holding, built out of a
// fact about the model. The one behaviour it is allowed to change is how freely
// a direction and a high confidence get handed out.
func TestVerdictPromptFencesOffWhatTheTrackRecordMayDo(t *testing.T) {
	prompt, err := buildVerdictUserPrompt(domain.PortfolioAnalysis{}, verdictTrackRecord())
	if err != nil {
		t.Fatalf("buildVerdictUserPrompt: %v", err)
	}
	for _, needle := range []string{
		"只用于校准 confidence 与是否给方向",
		"不得把它当作对市场的预测",
		"不得在 rationale/key_assumption 里引用",
		"样本不足的档位没有 accuracy_pct",
		"track_record 缺失",
	} {
		if !strings.Contains(prompt, needle) {
			t.Fatalf("提示词缺少约束 %q:\n%s", needle, prompt)
		}
	}
}

func TestVerdictPromptOmitsAnAbsentTrackRecord(t *testing.T) {
	prompt, err := buildVerdictUserPrompt(domain.PortfolioAnalysis{}, nil)
	if err != nil {
		t.Fatalf("buildVerdictUserPrompt: %v", err)
	}
	if strings.Contains(prompt, `"track_record"`) {
		t.Fatalf("没有历史记录时不该出现空的 track_record 字段:\n%s", prompt)
	}
	if !strings.Contains(prompt, "track_record 缺失") {
		t.Fatalf("缺失时的禁令必须一直在:\n%s", prompt)
	}
}
