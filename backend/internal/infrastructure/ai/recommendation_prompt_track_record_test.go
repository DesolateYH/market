package ai

import (
	"strings"
	"testing"

	"market-backend/internal/domain"
)

func trackRecordInput() domain.RecommendationInput {
	accuracy := 41.2
	return domain.RecommendationInput{TrackRecord: &domain.RebalanceTrackRecord{
		WindowDays: 180, HorizonDays: 20, ScoredCount: 17, CorrectCount: 7, WrongCount: 10,
		AccuracyPct: &accuracy,
		Note:        "准确率分母为 17 个已分出对错的方向性目标",
	}}
}

func TestRecommendationTargetsPromptCarriesTheTrackRecord(t *testing.T) {
	prompt := buildRecommendationTargetsPrompt(trackRecordInput())

	if !strings.Contains(prompt, `"track_record"`) {
		t.Fatalf("历史结算结果没有进入输入载荷:\n%s", prompt)
	}
	if !strings.Contains(prompt, "41.2") {
		t.Fatalf("历史准确率没有进入输入载荷:\n%s", prompt)
	}
	// The denominator has to travel with the ratio: a bare 41% in a prompt is
	// read as a fact about the world.
	if !strings.Contains(prompt, "准确率分母为 17 个") {
		t.Fatalf("口径说明没有跟着数字一起送:\n%s", prompt)
	}
}

// The only thing the record is allowed to change is the confidence scale. Left
// unconstrained it becomes evidence for a position — "我过去准确率高，所以这只可以重
// 仓" — which is a claim about a fund built from a fact about the model.
func TestRecommendationTargetsPromptFencesOffWhatTheTrackRecordMayDo(t *testing.T) {
	prompt := buildRecommendationTargetsPrompt(trackRecordInput())

	for _, needle := range []string{
		"track_record",
		"只用于校准 confidence",
		"不得把它当作对市场的预测",
		"不得在 reason/risk_note 里引用",
		"样本不足的档位没有 accuracy_pct",
		"track_record 缺失",
	} {
		if !strings.Contains(prompt, needle) {
			t.Fatalf("提示词缺少约束 %q:\n%s", needle, prompt)
		}
	}
}

// Absent means "not enough history yet", and the payload must not fabricate an
// empty record for the model to reason about.
func TestRecommendationTargetsPromptOmitsAnAbsentTrackRecord(t *testing.T) {
	prompt := buildRecommendationTargetsPrompt(domain.RecommendationInput{})

	if strings.Contains(prompt, `"track_record"`) {
		t.Fatalf("没有历史记录时不该出现空的 track_record 字段:\n%s", prompt)
	}
	// The rule itself stays: it is what tells the model to say nothing about a
	// record it was not given.
	if !strings.Contains(prompt, "track_record 缺失") {
		t.Fatalf("缺失时的禁令必须一直在:\n%s", prompt)
	}
}

// The report call explains targets that are already fixed. Handing it the track
// record invites it to narrate the model's own hit rate as if it were evidence
// about the holdings.
func TestRecommendationReportPromptDoesNotDiscussTheTrackRecord(t *testing.T) {
	prompt := buildRecommendationReportPrompt(trackRecordInput(), nil)

	if strings.Contains(prompt, "只用于校准 confidence") {
		t.Fatalf("报告提示词不该带校准指令:\n%s", prompt)
	}
	if strings.Contains(prompt, `"track_record"`) {
		t.Fatalf("报告提示词不该带历史结算结果:\n%s", prompt)
	}
}
