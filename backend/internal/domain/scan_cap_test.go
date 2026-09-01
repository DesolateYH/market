package domain

import (
	"strings"
	"testing"
)

/*
A scorecard that ran out of scan says so.

Both scorecards read at most 500 rows, newest first, out of a window the reader
chose — up to two years. An account that runs a scheduled analysis across a few
books passes 500 well inside that, and the rows kept are the most recent ones. So
the page said 共 500 条判断，统计窗口最近 730 天 while measuring the last three
months. Every count on it, and the accuracy computed from them, described a
sample nobody was told about.

This is the same rule the rest of the app already follows for skipped rows —
dropping them silently shrinks the denominator without saying so — applied one
level up, to rows that never reached the settlement at all.
*/
func TestVerdictScorecardSaysWhenTheScanRanOut(t *testing.T) {
	card := SummarizeVerdicts(settledVerdicts(VerdictActionAdd, 85, 3, 12), nil)
	capped := card.NoteScanCap(500)

	if !capped.ScanTruncated {
		t.Fatal("scan_truncated 必须为真，前端要靠它决定是否提示")
	}
	if !strings.Contains(capped.DenominatorNote, "500") {
		t.Fatalf("分母说明里必须点名上限：%q", capped.DenominatorNote)
	}
	// The original note is a statement about the sample, and the cap is a
	// qualification of it — it has to travel with it, not replace it.
	if !strings.Contains(capped.DenominatorNote, card.DenominatorNote) {
		t.Fatalf("原有口径被覆盖了：%q", capped.DenominatorNote)
	}
	if len(capped.Caveats) != len(card.Caveats)+1 {
		t.Fatalf("caveats = %d 条，应比原来多一条", len(capped.Caveats))
	}
	// Untouched unless it actually ran out.
	if card.ScanTruncated {
		t.Fatal("没截断的记分卡不该标记为截断")
	}
}

func TestRebalanceScorecardSaysWhenTheScanRanOut(t *testing.T) {
	card := SummarizeRebalanceTargets(settledOutcomes(RebalanceDirectionIncrease, intPtr(85), 3, 12), nil)
	capped := card.NoteScanCap(500)

	if !capped.ScanTruncated {
		t.Fatal("scan_truncated 必须为真")
	}
	if !strings.Contains(capped.DenominatorNote, "500") {
		t.Fatalf("分母说明里必须点名上限：%q", capped.DenominatorNote)
	}
	if !strings.Contains(capped.DenominatorNote, card.DenominatorNote) {
		t.Fatalf("原有口径被覆盖了：%q", capped.DenominatorNote)
	}
	if len(capped.Caveats) != len(card.Caveats)+1 {
		t.Fatalf("caveats = %d 条，应比原来多一条", len(capped.Caveats))
	}
}

/*
And the prompt hears about it too.

The track record note is what the model is told to read the accuracy's terms out
of. A ratio measured over an unannounced subsample is exactly the kind of number
the confidence calibration must not take at face value.
*/
func TestTrackRecordNotesCarryTheScanCap(t *testing.T) {
	verdict := BuildVerdictTrackRecord(730,
		SummarizeVerdicts(settledVerdicts(VerdictActionAdd, 85, 3, 12), nil).NoteScanCap(500))
	if verdict == nil {
		t.Fatal("12 条已分对错应当足以产出 track record")
	}
	if !strings.Contains(verdict.Note, "500") {
		t.Fatalf("判断 track record 的 note 没有带上扫描上限：%q", verdict.Note)
	}

	rebalance := BuildRebalanceTrackRecord(730, 20,
		SummarizeRebalanceTargets(settledOutcomes(RebalanceDirectionIncrease, intPtr(85), 3, 12), nil).NoteScanCap(500))
	if rebalance == nil {
		t.Fatal("12 条已分对错应当足以产出 track record")
	}
	if !strings.Contains(rebalance.Note, "500") {
		t.Fatalf("调仓 track record 的 note 没有带上扫描上限：%q", rebalance.Note)
	}
}
