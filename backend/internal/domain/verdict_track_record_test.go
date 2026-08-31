package domain

import (
	"strings"
	"testing"
)

func settledVerdicts(action VerdictAction, confidence int, returnPct float64, n int) []VerdictOutcome {
	out := make([]VerdictOutcome, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, verdictOutcome(action, confidence, returnPct))
	}
	return out
}

// Same floor as the rebalance side, for the same reason: a prompt shown three
// samples will act on them.
func TestBuildVerdictTrackRecordWithholdsATinySample(t *testing.T) {
	card := SummarizeVerdicts(settledVerdicts(VerdictActionAdd, 85, 3, MinTrackRecordSample-1), nil)
	if got := BuildVerdictTrackRecord(180, card); got != nil {
		t.Fatalf("样本不足时应完全不给记录，得到 %+v", got)
	}
}

func TestBuildVerdictTrackRecordCarriesItsDenominatorWithTheRatio(t *testing.T) {
	outcomes := append(
		settledVerdicts(VerdictActionAdd, 85, 3, 6),
		settledVerdicts(VerdictActionAdd, 85, -3, 6)...,
	)
	record := BuildVerdictTrackRecord(180, SummarizeVerdicts(outcomes, nil))
	if record == nil {
		t.Fatal("12 条已结算应给出记录")
	}
	if record.WindowDays != 180 || record.CorrectCount != 6 || record.WrongCount != 6 {
		t.Fatalf("计数或窗口错了：%+v", record)
	}
	if record.AccuracyPct == nil || *record.AccuracyPct != 50 {
		t.Fatalf("准确率应为 50%%，得到 %v", record.AccuracyPct)
	}
	for _, want := range []string{"12", "180"} {
		if !strings.Contains(record.Note, want) {
			t.Fatalf("口径说明缺少 %q：%s", want, record.Note)
		}
	}
	// Verdicts carry their own horizon, so there is no single window to name and
	// the note must not invent one.
	if !strings.Contains(record.Note, "各自的评估窗口") {
		t.Fatalf("口径说明要说明窗口是逐条的：%s", record.Note)
	}
}

// 维持/观察 are counted but never scored. Their row has to survive into the
// record, because "you declined to commit 40 times" is exactly the thing the
// prompt's don't-force-a-direction rule needs evidence for.
func TestBuildVerdictTrackRecordKeepsUnscoredActionsWithTheirCounts(t *testing.T) {
	outcomes := settledVerdicts(VerdictActionAdd, 85, 3, 12)
	skipped := make([]VerdictSkip, 0, 8)
	for i := 0; i < 8; i++ {
		skipped = append(skipped, VerdictSkip{Action: VerdictActionHold, Kind: VerdictSkipNotDirectional})
	}
	record := BuildVerdictTrackRecord(180, SummarizeVerdicts(outcomes, skipped))
	if record == nil {
		t.Fatal("12 条已结算应给出记录")
	}
	var hold *ActionBreakdown
	for i := range record.ByAction {
		if record.ByAction[i].Action == VerdictActionHold {
			hold = &record.ByAction[i]
		}
	}
	if hold == nil || hold.Total != 8 || hold.Scored != 0 || hold.AccuracyPct != nil {
		t.Fatalf("维持行应带条数、不带准确率：%+v", record.ByAction)
	}
}

// An empty band invites reasoning about evidence that is not there.
func TestBuildVerdictTrackRecordDropsConfidenceBandsWithNoSample(t *testing.T) {
	record := BuildVerdictTrackRecord(180, SummarizeVerdicts(settledVerdicts(VerdictActionAdd, 85, 3, 12), nil))
	if record == nil {
		t.Fatal("12 条已结算应给出记录")
	}
	for _, bucket := range record.ConfidenceBuckets {
		if bucket.Scored == 0 {
			t.Fatalf("空档位不该进提示词：%+v", bucket)
		}
	}
	if len(record.ConfidenceBuckets) != 1 {
		t.Fatalf("只有高档有样本：%+v", record.ConfidenceBuckets)
	}
}
