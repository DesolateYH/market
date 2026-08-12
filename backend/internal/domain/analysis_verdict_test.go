package domain

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func verdictOutcome(action VerdictAction, confidence int, returnPct float64) VerdictOutcome {
	return VerdictOutcome{
		Code:       "110022",
		Action:     action,
		Confidence: confidence,
		ReturnPct:  returnPct,
		Correct:    ScoreVerdict(action, returnPct),
	}
}

func TestScoreVerdictSettlesDirectionAgainstTheMove(t *testing.T) {
	cases := []struct {
		action    VerdictAction
		returnPct float64
		want      *bool
	}{
		{VerdictActionAdd, 5, boolPtr(true)},
		{VerdictActionAdd, -5, boolPtr(false)},
		{VerdictActionTrim, -5, boolPtr(true)},
		{VerdictActionTrim, 5, boolPtr(false)},
		{VerdictActionExit, -8, boolPtr(true)},
		{VerdictActionExit, 8, boolPtr(false)},
	}
	for _, tc := range cases {
		got := ScoreVerdict(tc.action, tc.returnPct)
		if got == nil || *got != *tc.want {
			t.Fatalf("%s %+.1f%%：期望 %v，得到 %v", tc.action, tc.returnPct, *tc.want, got)
		}
	}
}

// hold and watch make no claim a price can settle. Scoring them needs an
// invented "flat enough" threshold, and whichever number is chosen, most
// judgements land on its generous side — the accuracy figure would then mostly
// measure how often the model declined to commit.
func TestScoreVerdictNeverScoresHoldOrWatch(t *testing.T) {
	for _, action := range []VerdictAction{VerdictActionHold, VerdictActionWatch} {
		for _, returnPct := range []float64{-10, 0, 10} {
			if got := ScoreVerdict(action, returnPct); got != nil {
				t.Fatalf("%s 在 %+.0f%% 下不应被判定对错，得到 %v", action, returnPct, *got)
			}
		}
	}
}

// Exactly zero stays in the denominator (it did happen) but goes to neither
// side (crediting it would be a coin flip dressed as a result).
func TestScoreVerdictLeavesAnExactlyFlatMoveUndecided(t *testing.T) {
	if got := ScoreVerdict(VerdictActionAdd, 0); got != nil {
		t.Fatalf("零涨跌不应判对错，得到 %v", *got)
	}

	card := SummarizeVerdicts([]VerdictOutcome{verdictOutcome(VerdictActionAdd, 70, 0)}, nil)
	if card.ScoredCount != 1 {
		t.Fatalf("零涨跌应计入分母，得到 %d", card.ScoredCount)
	}
	if card.FlatCount != 1 || card.CorrectCount != 0 || card.WrongCount != 0 {
		t.Fatalf("零涨跌应只计入 flat，得到 correct=%d wrong=%d flat=%d",
			card.CorrectCount, card.WrongCount, card.FlatCount)
	}
	// All-flat means nothing was settled. Reporting 0% here would read as
	// "wrong every time" about judgements a price never decided.
	if card.AccuracyPct != nil {
		t.Fatalf("全是零涨跌时不应给出准确率，得到 %v", *card.AccuracyPct)
	}
}

// A flat outcome must not drag the ratio down. Nine right and one flat is 100%
// of what was settled, plus a visible "1 条恰好持平" — not 90%.
func TestSummarizeVerdictsKeepsFlatOutOfBothHalvesOfTheRatio(t *testing.T) {
	outcomes := []VerdictOutcome{}
	for i := 0; i < 9; i++ {
		outcomes = append(outcomes, verdictOutcome(VerdictActionAdd, 80, 3))
	}
	outcomes = append(outcomes, verdictOutcome(VerdictActionAdd, 80, 0))

	card := SummarizeVerdicts(outcomes, nil)

	if card.AccuracyPct == nil || *card.AccuracyPct != 100 {
		t.Fatalf("准确率应为 100%%（9 对 0 错），得到 %v", card.AccuracyPct)
	}
	if card.FlatCount != 1 {
		t.Fatalf("持平应单独计为 1，得到 %d", card.FlatCount)
	}
	if !strings.Contains(card.DenominatorNote, "恰好持平不计对错") {
		t.Fatalf("分母说明必须提到持平被单列，得到 %q", card.DenominatorNote)
	}
}

func TestSummarizeVerdictsKeepsHoldAndWatchOutOfTheAccuracyDenominator(t *testing.T) {
	outcomes := []VerdictOutcome{
		verdictOutcome(VerdictActionAdd, 80, 6),
		verdictOutcome(VerdictActionTrim, 70, -3),
	}
	skipped := []VerdictSkip{
		{Action: VerdictActionHold, Kind: VerdictSkipNotDirectional, Reason: "维持无方向"},
		{Action: VerdictActionWatch, Kind: VerdictSkipNotDirectional, Reason: "观察无方向"},
		{Action: VerdictActionWatch, Kind: VerdictSkipNotDirectional, Reason: "观察无方向"},
	}

	card := SummarizeVerdicts(outcomes, skipped)

	if card.ScoredCount != 2 {
		t.Fatalf("方向性判断只有 2 条，得到 %d", card.ScoredCount)
	}
	if card.NotDirectionalCount != 3 {
		t.Fatalf("维持/观察应单独计数为 3，得到 %d", card.NotDirectionalCount)
	}
	if card.VerdictsTotal != 5 {
		t.Fatalf("总条数应为 5，得到 %d", card.VerdictsTotal)
	}
	if card.AccuracyPct == nil || *card.AccuracyPct != 100 {
		t.Fatalf("两条都对，准确率应为 100%%，得到 %v", card.AccuracyPct)
	}
	if !strings.Contains(card.DenominatorNote, "维持/观察不计方向") {
		t.Fatalf("分母说明必须写清排除了什么，得到 %q", card.DenominatorNote)
	}
}

func TestSummarizeVerdictsSeparatesPendingFromPermanentlyExcluded(t *testing.T) {
	card := SummarizeVerdicts(nil, []VerdictSkip{
		{Action: VerdictActionAdd, Kind: VerdictSkipNotDue},
		{Action: VerdictActionAdd, Kind: VerdictSkipNoEntryNav},
		{Action: VerdictActionTrim, Kind: VerdictSkipNavUnavailable},
	})

	if card.PendingCount != 1 {
		t.Fatalf("还不到评估时点的应为 1，得到 %d", card.PendingCount)
	}
	// "will be answerable later" and "never will be" must not be one number: the
	// first shrinks on its own, the second needs a fix.
	if card.ExcludedCount != 2 {
		t.Fatalf("无法评估的应为 2，得到 %d", card.ExcludedCount)
	}
	if card.AccuracyPct != nil {
		t.Fatalf("没有样本时不应给出准确率，得到 %v", *card.AccuracyPct)
	}
}

// The bucket table is the point of recording confidence at all. If the high
// bucket is less accurate than the low one, the model is confidently wrong —
// far more useful than an overall figure that averages the two together.
func TestSummarizeVerdictsBucketsByConfidence(t *testing.T) {
	outcomes := []VerdictOutcome{}
	for i := 0; i < 5; i++ {
		outcomes = append(outcomes, verdictOutcome(VerdictActionAdd, 90, 4)) // 高：全对
	}
	for i := 0; i < 5; i++ {
		outcomes = append(outcomes, verdictOutcome(VerdictActionAdd, 30, -4)) // 低：全错
	}

	card := SummarizeVerdicts(outcomes, nil)

	var high, low *ConfidenceBucket
	for i := range card.ConfidenceBuckets {
		switch card.ConfidenceBuckets[i].Min {
		case 80:
			high = &card.ConfidenceBuckets[i]
		case 0:
			low = &card.ConfidenceBuckets[i]
		}
	}
	if high == nil || low == nil {
		t.Fatalf("应有高/低置信度分桶，得到 %+v", card.ConfidenceBuckets)
	}
	if high.AccuracyPct == nil || *high.AccuracyPct != 100 {
		t.Fatalf("高置信度桶期望 100%%，得到 %v", high.AccuracyPct)
	}
	if low.AccuracyPct == nil || *low.AccuracyPct != 0 {
		t.Fatalf("低置信度桶期望 0%%，得到 %v", low.AccuracyPct)
	}
}

// Two of three reads as 67% and invites exactly the conclusion three samples
// cannot support. The count still shows; the percentage does not.
func TestConfidenceBucketHidesTheRateBelowTheSampleFloor(t *testing.T) {
	outcomes := []VerdictOutcome{}
	for i := 0; i < MinConfidenceBucketSample-1; i++ {
		outcomes = append(outcomes, verdictOutcome(VerdictActionAdd, 90, 4))
	}

	card := SummarizeVerdicts(outcomes, nil)

	for _, bucket := range card.ConfidenceBuckets {
		if bucket.Min != 80 {
			continue
		}
		if bucket.Scored != MinConfidenceBucketSample-1 {
			t.Fatalf("条数应照常显示，得到 %d", bucket.Scored)
		}
		if bucket.AccuracyPct != nil {
			t.Fatalf("样本不足 %d 时不应给出比例，得到 %.1f", MinConfidenceBucketSample, *bucket.AccuracyPct)
		}
		return
	}
	t.Fatal("未找到高置信度分桶")
}

func TestConfidenceBucketShowsTheRateAtExactlyTheSampleFloor(t *testing.T) {
	outcomes := []VerdictOutcome{}
	for i := 0; i < MinConfidenceBucketSample; i++ {
		outcomes = append(outcomes, verdictOutcome(VerdictActionAdd, 90, 4))
	}

	card := SummarizeVerdicts(outcomes, nil)
	for _, bucket := range card.ConfidenceBuckets {
		if bucket.Min == 80 && bucket.AccuracyPct == nil {
			t.Fatalf("恰好达到 %d 条应给出比例", MinConfidenceBucketSample)
		}
	}
}

func TestSummarizeVerdictsBreaksDownByAction(t *testing.T) {
	card := SummarizeVerdicts([]VerdictOutcome{
		verdictOutcome(VerdictActionAdd, 80, 6),
		verdictOutcome(VerdictActionAdd, 80, -2),
		verdictOutcome(VerdictActionTrim, 60, -4),
	}, []VerdictSkip{{Action: VerdictActionHold, Kind: VerdictSkipNotDirectional}})

	byAction := map[VerdictAction]ActionBreakdown{}
	for _, row := range card.ByAction {
		byAction[row.Action] = row
	}
	add := byAction[VerdictActionAdd]
	if add.Scored != 2 || add.CorrectCount != 1 || add.AccuracyPct == nil || *add.AccuracyPct != 50 {
		t.Fatalf("加仓一对一错应为 50%%，得到 %+v", add)
	}
	hold, ok := byAction[VerdictActionHold]
	if !ok {
		t.Fatal("维持也应出现在拆分里（只是没有准确率）")
	}
	if hold.Total != 1 || hold.Scored != 0 || hold.AccuracyPct != nil {
		t.Fatalf("维持应只有条数，没有准确率，得到 %+v", hold)
	}
}

func TestSummarizeVerdictsAlwaysCarriesItsCaveats(t *testing.T) {
	card := SummarizeVerdicts(nil, nil)
	joined := strings.Join(card.Caveats, " ")
	for _, needle := range []string{"维持与观察", "累计净值", "第 N 根 K 线", "不是「照着做能赚多少」"} {
		if !strings.Contains(joined, needle) {
			t.Fatalf("口径说明缺少 %q：%v", needle, card.Caveats)
		}
	}
}

func TestNormalizeVerdictDraftRepairsWhatItCanAndRejectsWhatItCannot(t *testing.T) {
	fixed, err := NormalizeVerdictDraft(VerdictDraft{
		Code: " 110022 ", Action: VerdictActionAdd, Confidence: 140, HorizonDays: 0,
		KeyAssumption: "  白酒动销回暖  ",
	})
	if err != nil {
		t.Fatalf("可修复的草稿不应报错: %v", err)
	}
	if fixed.Code != "110022" || fixed.Confidence != 100 || fixed.HorizonDays != DefaultVerdictHorizonDays {
		t.Fatalf("修复结果不对: %+v", fixed)
	}
	if fixed.KeyAssumption != "白酒动销回暖" {
		t.Fatalf("关键假设应去掉首尾空白，得到 %q", fixed.KeyAssumption)
	}

	if _, err := NormalizeVerdictDraft(VerdictDraft{Action: VerdictActionAdd}); !errors.Is(err, ErrInvalidVerdict) {
		t.Fatalf("没有代码的判断无法对账，应拒绝，得到 %v", err)
	}
	if _, err := NormalizeVerdictDraft(VerdictDraft{Code: "110022", Action: "买"}); !errors.Is(err, ErrInvalidVerdict) {
		t.Fatalf("词表之外的动作应拒绝，得到 %v", err)
	}
}

func TestNormalizeVerdictDraftCapsTheHorizon(t *testing.T) {
	fixed, err := NormalizeVerdictDraft(VerdictDraft{Code: "110022", Action: VerdictActionHold, HorizonDays: 9999})
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if fixed.HorizonDays != MaxVerdictHorizonDays {
		t.Fatalf("评估窗口应被封顶到 %d，得到 %d", MaxVerdictHorizonDays, fixed.HorizonDays)
	}
}

func TestSortVerdictsPutsActionableFirst(t *testing.T) {
	verdicts := []Verdict{
		{Code: "a", Action: VerdictActionHold, Confidence: 90},
		{Code: "b", Action: VerdictActionAdd, Confidence: 50},
		{Code: "c", Action: VerdictActionExit, Confidence: 60},
		{Code: "d", Action: VerdictActionAdd, Confidence: 80},
	}
	SortVerdicts(verdicts)

	got := []string{}
	for _, verdict := range verdicts {
		got = append(got, verdict.Code)
	}
	want := []string{"c", "d", "b", "a"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("排序期望 %v，得到 %v", want, got)
		}
	}
}

func TestSummarizeVerdictsAveragesTheRealizedMove(t *testing.T) {
	card := SummarizeVerdicts([]VerdictOutcome{
		verdictOutcome(VerdictActionAdd, 80, 6),
		verdictOutcome(VerdictActionAdd, 80, -2),
	}, nil)
	if card.AvgReturnPct == nil || math.Abs(*card.AvgReturnPct-2) > 0.001 {
		t.Fatalf("平均区间收益期望 2%%，得到 %v", card.AvgReturnPct)
	}
}

func boolPtr(v bool) *bool { return &v }
