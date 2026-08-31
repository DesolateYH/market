package domain

import (
	"strings"
	"testing"
)

func settledOutcomes(direction RebalanceDirection, confidence *int, returnPct float64, n int) []RebalanceTargetOutcome {
	out := make([]RebalanceTargetOutcome, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, rebalanceOutcome(direction, confidence, returnPct))
	}
	return out
}

// Under the floor the record is withheld entirely rather than shipped with a
// caveat. A prompt shown "你过去 3 次对了 1 次" will act on it, and three samples
// cannot support any change of behaviour.
func TestBuildRebalanceTrackRecordWithholdsATinySample(t *testing.T) {
	outcomes := settledOutcomes(RebalanceDirectionIncrease, intPtr(85), 3, MinTrackRecordSample-1)
	card := SummarizeRebalanceTargets(outcomes, nil)
	if got := BuildRebalanceTrackRecord(90, 20, card); got != nil {
		t.Fatalf("样本不足时应完全不给记录，得到 %+v", got)
	}
}

func TestBuildRebalanceTrackRecordCarriesItsDenominatorWithTheRatio(t *testing.T) {
	outcomes := append(
		settledOutcomes(RebalanceDirectionIncrease, intPtr(85), 3, 6),
		settledOutcomes(RebalanceDirectionIncrease, intPtr(85), -3, 6)...,
	)
	card := SummarizeRebalanceTargets(outcomes, nil)
	record := BuildRebalanceTrackRecord(90, 20, card)
	if record == nil {
		t.Fatal("12 条已结算应给出记录")
	}
	if record.WindowDays != 90 || record.HorizonDays != 20 {
		t.Fatalf("窗口与评估周期要跟着记录走：%+v", record)
	}
	if record.CorrectCount != 6 || record.WrongCount != 6 {
		t.Fatalf("对错计数错了：%+v", record)
	}
	if record.AccuracyPct == nil || *record.AccuracyPct != 50 {
		t.Fatalf("准确率应为 50%%，得到 %v", record.AccuracyPct)
	}
	// The note has to travel with the numbers: a ratio in a prompt with no
	// denominator beside it is read as a fact about the world.
	for _, want := range []string{"12", "90", "20"} {
		if !strings.Contains(record.Note, want) {
			t.Fatalf("口径说明缺少 %q：%s", want, record.Note)
		}
	}
}

// The bucket split is the only part of this that can change behaviour: a high
// band less accurate than a low one says the confidence scale itself is wrong.
func TestBuildRebalanceTrackRecordKeepsTheConfidenceSplit(t *testing.T) {
	outcomes := append(
		settledOutcomes(RebalanceDirectionIncrease, intPtr(90), -3, 6),
		settledOutcomes(RebalanceDirectionIncrease, intPtr(40), 4, 6)...,
	)
	card := SummarizeRebalanceTargets(outcomes, nil)
	record := BuildRebalanceTrackRecord(90, 20, card)
	if record == nil {
		t.Fatal("12 条已结算应给出记录")
	}
	if len(record.ConfidenceBuckets) != 2 {
		t.Fatalf("只保留有样本的档位，得到 %+v", record.ConfidenceBuckets)
	}
	var low, high *ConfidenceBucket
	for i := range record.ConfidenceBuckets {
		switch record.ConfidenceBuckets[i].Min {
		case 0:
			low = &record.ConfidenceBuckets[i]
		case 80:
			high = &record.ConfidenceBuckets[i]
		}
	}
	if low == nil || high == nil {
		t.Fatalf("低档与高档都该在：%+v", record.ConfidenceBuckets)
	}
	if low.AccuracyPct == nil || *low.AccuracyPct != 100 || high.AccuracyPct == nil || *high.AccuracyPct != 0 {
		t.Fatalf("两档准确率应原样带出：%+v", record.ConfidenceBuckets)
	}
}

// An empty bucket in the payload invites the model to reason about a band it has
// no evidence for.
func TestBuildRebalanceTrackRecordDropsBandsAndDirectionsWithNoSample(t *testing.T) {
	outcomes := settledOutcomes(RebalanceDirectionIncrease, intPtr(85), 3, 12)
	card := SummarizeRebalanceTargets(outcomes, nil)
	record := BuildRebalanceTrackRecord(90, 20, card)
	if record == nil {
		t.Fatal("12 条已结算应给出记录")
	}
	for _, bucket := range record.ConfidenceBuckets {
		if bucket.Scored == 0 {
			t.Fatalf("空档位不该进提示词：%+v", bucket)
		}
	}
	for _, row := range record.ByDirection {
		if row.Scored == 0 {
			t.Fatalf("没有已结算样本的方向不该进提示词：%+v", row)
		}
	}
	if len(record.ByDirection) != 1 || record.ByDirection[0].Direction != RebalanceDirectionIncrease {
		t.Fatalf("只有加仓有样本：%+v", record.ByDirection)
	}
}

// Exactly-flat settlements are in ScoredCount but in neither half of the ratio.
// Sending the accuracy without saying so would make the two numbers look wrong.
func TestBuildRebalanceTrackRecordCountsTheFlatOnesApart(t *testing.T) {
	outcomes := append(
		settledOutcomes(RebalanceDirectionIncrease, intPtr(85), 3, 10),
		settledOutcomes(RebalanceDirectionIncrease, intPtr(85), 0, 4)...,
	)
	card := SummarizeRebalanceTargets(outcomes, nil)
	record := BuildRebalanceTrackRecord(90, 20, card)
	if record == nil {
		t.Fatal("10 条分出对错的应给出记录")
	}
	if record.FlatCount != 4 || record.ScoredCount != 14 {
		t.Fatalf("持平应单列：%+v", record)
	}
	if !strings.Contains(record.Note, "持平") {
		t.Fatalf("口径说明要提到持平不计对错：%s", record.Note)
	}
}
