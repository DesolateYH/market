package domain

import (
	"strings"
	"testing"
)

func intPtr(v int) *int { return &v }

func rebalanceOutcome(direction RebalanceDirection, confidence *int, returnPct float64) RebalanceTargetOutcome {
	return RebalanceTargetOutcome{
		RunID: "run-1", Code: "110022", Direction: direction, Confidence: confidence,
		ReturnPct: returnPct, Correct: ScoreRebalanceTarget(direction, returnPct),
	}
}

// The direction is the gap between the two weights, not the buy/sell type the
// action row ended up with — every risk control downstream rewrites that type
// while leaving the weights alone.
func TestRebalanceDirectionOfReadsTheWeightGap(t *testing.T) {
	cases := []struct {
		name                        string
		currentWeight, targetWeight float64
		want                        RebalanceDirection
	}{
		{"新建仓位", 0, 0.05, RebalanceDirectionIncrease},
		{"加仓", 0.10, 0.15, RebalanceDirectionIncrease},
		{"减仓", 0.15, 0.10, RebalanceDirectionDecrease},
		{"清仓", 0.08, 0, RebalanceDirectionDecrease},
		{"完全不动", 0.12, 0.12, RebalanceDirectionFlat},
	}
	for _, tc := range cases {
		if got := RebalanceDirectionOf(tc.currentWeight, tc.targetWeight); got != tc.want {
			t.Fatalf("%s：期望 %s，得到 %s", tc.name, tc.want, got)
		}
	}
}

// Weights are rendered to a tenth of a percentage point, and equal-ratio scaling
// leaves float dust behind. A gap nobody can see on screen is not a claim.
func TestRebalanceDirectionOfTreatsAnInvisibleGapAsFlat(t *testing.T) {
	for _, delta := range []float64{RebalanceFlatWeightEpsilon / 2, -RebalanceFlatWeightEpsilon / 2, 1e-15} {
		if got := RebalanceDirectionOf(0.12, 0.12+delta); got != RebalanceDirectionFlat {
			t.Fatalf("差 %g 应视为维持，得到 %s", delta, got)
		}
	}
	// Just past the floor it is a real instruction again.
	if got := RebalanceDirectionOf(0.12, 0.12+RebalanceFlatWeightEpsilon*2); got != RebalanceDirectionIncrease {
		t.Fatalf("超过阈值应为加仓，得到 %s", got)
	}
}

func TestScoreRebalanceTargetSettlesDirectionAgainstTheMove(t *testing.T) {
	cases := []struct {
		direction RebalanceDirection
		returnPct float64
		want      bool
	}{
		{RebalanceDirectionIncrease, 5, true},
		{RebalanceDirectionIncrease, -5, false},
		{RebalanceDirectionDecrease, -5, true},
		{RebalanceDirectionDecrease, 5, false},
	}
	for _, tc := range cases {
		got := ScoreRebalanceTarget(tc.direction, tc.returnPct)
		if got == nil || *got != tc.want {
			t.Fatalf("%s %+.1f%%：期望 %v，得到 %v", tc.direction, tc.returnPct, tc.want, got)
		}
	}
}

// 维持 makes no claim a price can settle, and an exactly flat move settles
// nothing either way.
func TestScoreRebalanceTargetLeavesFlatUndecided(t *testing.T) {
	for _, returnPct := range []float64{-10, 0, 10} {
		if got := ScoreRebalanceTarget(RebalanceDirectionFlat, returnPct); got != nil {
			t.Fatalf("维持在 %+.0f%% 下不应判对错，得到 %v", returnPct, *got)
		}
	}
	if got := ScoreRebalanceTarget(RebalanceDirectionIncrease, 0); got != nil {
		t.Fatalf("零涨跌不应判对错，得到 %v", *got)
	}
}

func TestSummarizeRebalanceTargetsKeepsFlatOutOfTheAccuracyRatio(t *testing.T) {
	outcomes := []RebalanceTargetOutcome{
		rebalanceOutcome(RebalanceDirectionIncrease, intPtr(85), 6),
		rebalanceOutcome(RebalanceDirectionIncrease, intPtr(85), -2),
		rebalanceOutcome(RebalanceDirectionIncrease, intPtr(85), 0),
	}
	card := SummarizeRebalanceTargets(outcomes, nil)
	if card.ScoredCount != 3 || card.CorrectCount != 1 || card.WrongCount != 1 || card.FlatCount != 1 {
		t.Fatalf("计数错了：%+v", card)
	}
	if card.AccuracyPct == nil || *card.AccuracyPct != 50 {
		t.Fatalf("准确率分母应为 2（对 1 错 1），得到 %v", card.AccuracyPct)
	}
	// The average return keeps the flat one: it is a real, measured move.
	if card.AvgReturnPct == nil || *card.AvgReturnPct != round2((6-2+0)/3.0) {
		t.Fatalf("平均收益应含持平那一条，得到 %v", card.AvgReturnPct)
	}
}

// An all-flat sample has settled nothing. Reporting 0% would read as "wrong
// every time".
func TestSummarizeRebalanceTargetsWithdrawsAccuracyWhenNothingWasDecided(t *testing.T) {
	card := SummarizeRebalanceTargets([]RebalanceTargetOutcome{
		rebalanceOutcome(RebalanceDirectionIncrease, intPtr(70), 0),
	}, nil)
	if card.AccuracyPct != nil {
		t.Fatalf("全部持平时不应给准确率，得到 %v", *card.AccuracyPct)
	}
	if card.FlatCount != 1 {
		t.Fatalf("持平计数应为 1，得到 %d", card.FlatCount)
	}
}

func TestSummarizeRebalanceTargetsCountsEachSkipReasonApart(t *testing.T) {
	skipped := []RebalanceTargetSkip{
		{Direction: RebalanceDirectionFlat, Kind: RebalanceSkipNotDirectional},
		{Direction: RebalanceDirectionIncrease, Kind: RebalanceSkipNotDue},
		{Direction: RebalanceDirectionIncrease, Kind: RebalanceSkipNoEntryDate},
		{Direction: RebalanceDirectionDecrease, Kind: RebalanceSkipNavUnavailable},
	}
	card := SummarizeRebalanceTargets(nil, skipped)
	if card.NotDirectionalCount != 1 || card.PendingCount != 1 || card.ExcludedCount != 2 {
		t.Fatalf("跳过原因分类错了：%+v", card)
	}
	if card.TargetsTotal != 4 {
		t.Fatalf("总数应含全部跳过项，得到 %d", card.TargetsTotal)
	}
	for _, want := range []string{"共 4 个目标", "1 个维持原仓位", "1 个还不到评估时点", "2 个无法评估"} {
		if !strings.Contains(card.DenominatorNote, want) {
			t.Fatalf("分母说明缺少 %q：%s", want, card.DenominatorNote)
		}
	}
}

// The whole point of recording a confidence is that the buckets can disagree
// with each other — a high band that is less accurate than a low one is the
// finding, and a single blended number hides it.
func TestSummarizeRebalanceTargetsSplitsAccuracyByConfidenceBucket(t *testing.T) {
	outcomes := []RebalanceTargetOutcome{}
	for i := 0; i < 5; i++ {
		outcomes = append(outcomes, rebalanceOutcome(RebalanceDirectionIncrease, intPtr(90), -3))
	}
	for i := 0; i < 5; i++ {
		outcomes = append(outcomes, rebalanceOutcome(RebalanceDirectionIncrease, intPtr(40), 4))
	}
	card := SummarizeRebalanceTargets(outcomes, nil)
	if len(card.ConfidenceBuckets) != 3 {
		t.Fatalf("应有低/中/高三档，得到 %d", len(card.ConfidenceBuckets))
	}
	low, high := card.ConfidenceBuckets[0], card.ConfidenceBuckets[2]
	if low.AccuracyPct == nil || *low.AccuracyPct != 100 {
		t.Fatalf("低置信度档应为 100%%，得到 %v", low.AccuracyPct)
	}
	if high.AccuracyPct == nil || *high.AccuracyPct != 0 {
		t.Fatalf("高置信度档应为 0%%，得到 %v", high.AccuracyPct)
	}
	if card.ConfidenceBuckets[1].Scored != 0 {
		t.Fatalf("中间档没有样本，得到 %d", card.ConfidenceBuckets[1].Scored)
	}
}

// Below the sample floor the bucket keeps its counts and loses its percentage:
// two of three reads as 67% and invites a conclusion three samples cannot carry.
func TestSummarizeRebalanceTargetsHidesABucketRatioUnderTheSampleFloor(t *testing.T) {
	outcomes := []RebalanceTargetOutcome{}
	for i := 0; i < MinConfidenceBucketSample-1; i++ {
		outcomes = append(outcomes, rebalanceOutcome(RebalanceDirectionIncrease, intPtr(90), 3))
	}
	card := SummarizeRebalanceTargets(outcomes, nil)
	high := card.ConfidenceBuckets[2]
	if high.Scored != MinConfidenceBucketSample-1 {
		t.Fatalf("样本数应照给，得到 %d", high.Scored)
	}
	if high.AccuracyPct != nil {
		t.Fatalf("样本不足不应给比例，得到 %v", *high.AccuracyPct)
	}
}

// Targets written before the model was asked for a confidence still settle; they
// just cannot join the calibration split, and folding them into 低 would put a
// statement in the model's mouth it never made.
func TestSummarizeRebalanceTargetsKeepsUnratedTargetsOutOfEveryBucket(t *testing.T) {
	outcomes := []RebalanceTargetOutcome{
		rebalanceOutcome(RebalanceDirectionIncrease, nil, 5),
		rebalanceOutcome(RebalanceDirectionIncrease, nil, -5),
		rebalanceOutcome(RebalanceDirectionIncrease, intPtr(90), 5),
	}
	card := SummarizeRebalanceTargets(outcomes, nil)
	if card.NoConfidenceCount != 2 {
		t.Fatalf("未评级计数应为 2，得到 %d", card.NoConfidenceCount)
	}
	bucketed := 0
	for _, bucket := range card.ConfidenceBuckets {
		bucketed += bucket.Scored
	}
	if bucketed != 1 {
		t.Fatalf("只有 1 个带置信度的目标应进档，得到 %d", bucketed)
	}
	// They are still part of the headline accuracy: they were real advice.
	if card.ScoredCount != 3 || card.CorrectCount != 2 || card.WrongCount != 1 {
		t.Fatalf("未评级目标仍应计入总准确率：%+v", card)
	}
}

func TestSummarizeRebalanceTargetsBreaksDownByDirection(t *testing.T) {
	outcomes := []RebalanceTargetOutcome{
		rebalanceOutcome(RebalanceDirectionIncrease, intPtr(70), 5),
		rebalanceOutcome(RebalanceDirectionIncrease, intPtr(70), -5),
		rebalanceOutcome(RebalanceDirectionDecrease, intPtr(70), -8),
	}
	skipped := []RebalanceTargetSkip{{Direction: RebalanceDirectionFlat, Kind: RebalanceSkipNotDirectional}}
	card := SummarizeRebalanceTargets(outcomes, skipped)
	if len(card.ByDirection) != 3 {
		t.Fatalf("加仓/减仓/维持三行都应在：%+v", card.ByDirection)
	}
	increase, decrease, flat := card.ByDirection[0], card.ByDirection[1], card.ByDirection[2]
	if increase.Total != 2 || increase.DecidedCount != 2 || increase.CorrectCount != 1 {
		t.Fatalf("加仓行错了：%+v", increase)
	}
	if increase.AccuracyPct == nil || *increase.AccuracyPct != 50 {
		t.Fatalf("加仓准确率应为 50%%，得到 %v", increase.AccuracyPct)
	}
	if decrease.AccuracyPct == nil || *decrease.AccuracyPct != 100 {
		t.Fatalf("减仓准确率应为 100%%，得到 %v", decrease.AccuracyPct)
	}
	// 维持 shows its count and no ratio at all: it was never scored.
	if flat.Total != 1 || flat.Scored != 0 || flat.AccuracyPct != nil {
		t.Fatalf("维持行不应有准确率：%+v", flat)
	}
}

// The caveats are the only place the reader is told what this number is not.
func TestSummarizeRebalanceTargetsAlwaysCarriesItsCaveats(t *testing.T) {
	card := SummarizeRebalanceTargets(nil, nil)
	if len(card.Caveats) == 0 {
		t.Fatal("空样本也要带口径说明")
	}
	joined := strings.Join(card.Caveats, "\n")
	for _, want := range []string{"累计净值", "恰好为零", "追高保护"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("口径说明缺少 %q：%s", want, joined)
		}
	}
}
