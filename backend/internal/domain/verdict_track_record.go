package domain

import "fmt"

// VerdictTrackRecord is how this account's earlier structured judgements were
// settled by the prices that followed, compressed to what a prompt can act on.
//
// The rebalance twin of this type is RebalanceTrackRecord, and the two are
// separate rather than one generic record because their breakdowns are in
// different vocabularies: a rebalance target moves a weight, a verdict names one
// of five actions and two of those are deliberately never scored. Sharing
// MinTrackRecordSample and the bucket definitions is where the overlap ends.
type VerdictTrackRecord struct {
	WindowDays int `json:"window_days"`
	// ScoredCount is everything settled; CorrectCount+WrongCount is the ratio's
	// divisor, which is smaller whenever something closed exactly flat.
	ScoredCount  int      `json:"scored_count"`
	CorrectCount int      `json:"correct_count"`
	WrongCount   int      `json:"wrong_count"`
	FlatCount    int      `json:"flat_count"`
	AccuracyPct  *float64 `json:"accuracy_pct"`
	AvgReturnPct *float64 `json:"avg_return_pct"`
	// AvgExcessReturnPct is the average return above the broad index over the same
	// windows. It is here because AccuracyPct on its own cannot tell a good call
	// from a good quarter: in a rising market every 加仓 settles correct, and a
	// record calibrated on that teaches confidence the market earned.
	AvgExcessReturnPct *float64 `json:"avg_excess_return_pct,omitempty"`
	// ConfidenceBuckets carries only bands with a sample. ByAction keeps every
	// action that occurred, including 维持/观察 with no ratio at all — "you
	// declined to commit 40 times" is the evidence the don't-force-a-direction
	// rule needs, and dropping the unscored rows would delete exactly that.
	ConfidenceBuckets []ConfidenceBucket `json:"confidence_buckets"`
	ByAction          []ActionBreakdown  `json:"by_action"`
	Note              string             `json:"note"`
}

// BuildVerdictTrackRecord compresses a settled scorecard into the record, or
// returns nil when there is not enough of one to be worth acting on.
func BuildVerdictTrackRecord(windowDays int, card VerdictScorecard) *VerdictTrackRecord {
	decided := card.CorrectCount + card.WrongCount
	if decided < MinTrackRecordSample {
		return nil
	}
	record := &VerdictTrackRecord{
		WindowDays: windowDays, ScoredCount: card.ScoredCount,
		CorrectCount: card.CorrectCount, WrongCount: card.WrongCount, FlatCount: card.FlatCount,
		AccuracyPct: card.AccuracyPct, AvgReturnPct: card.AvgReturnPct,
		AvgExcessReturnPct: card.AvgExcessReturnPct,
		ConfidenceBuckets:  []ConfidenceBucket{},
		ByAction:           card.ByAction,
	}
	for _, bucket := range card.ConfidenceBuckets {
		if bucket.Scored > 0 {
			record.ConfidenceBuckets = append(record.ConfidenceBuckets, bucket)
		}
	}
	if record.ByAction == nil {
		record.ByAction = []ActionBreakdown{}
	}
	// No single horizon to name: each judgement carries its own, so the note says
	// so rather than quoting the default as if it applied to all of them.
	record.Note = fmt.Sprintf(
		"准确率分母为 %d 条已分出对错的方向性判断（共 %d 条已结算，其中 %d 条持平——区间涨跌恰好为零，既不算判对也不算判错，不进分子也不进分母）。"+
			"统计窗口为最近 %d 天内做出的判断，每条按其各自的评估窗口（horizon_days 根净值 K 线）结算。"+
			"维持/观察没有方向，不计入准确率，它们的条数单列。样本不足的档位没有 accuracy_pct，那不是 0。avg_excess_return_pct 是扣掉同期沪深300 涨跌之后剩下的部分：准确率本身分不清「判断好」和「行情好」，牛市里每一次加仓都会被判对。它为负说明这些判断没有跑赢直接持有大盘。缺失表示取不到指数区间，不是 0。",
		decided, card.ScoredCount, card.FlatCount, windowDays)
	// The cap qualifies the ratio the prompt is about to calibrate against, so it
	// travels with it. A number measured over an unannounced subsample is exactly
	// what the confidence rule must not take at face value.
	if card.ScanTruncated {
		record.Note += " " + scanCapNote(card.ScanLimit)
	}
	return record
}
