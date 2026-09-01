package domain

import "fmt"

// MinTrackRecordSample is how many settled, decided targets it takes before the
// account's own record is put in front of the model.
//
// Under it the record is withheld entirely rather than shipped with a caveat.
// A prompt told 「你过去 3 次对了 1 次」 will act on it — that is the whole point
// of sending it — and three samples cannot support a change of behaviour. The
// bucket floor inside the card is the same idea one level down.
const MinTrackRecordSample = 10

// RebalanceTrackRecord is how this account's past 调仓建议 actually turned out,
// compressed to what a prompt can act on.
//
// It exists to calibrate one field: the confidence the model puts on each
// target. A high band that has been less accurate than a low band says the
// scale itself is wrong, and that is a fact about the model's own judgement —
// not about any fund, and not about the market. The prompt has to say so, or
// the number gets cited as evidence for a position.
type RebalanceTrackRecord struct {
	WindowDays  int `json:"window_days"`
	HorizonDays int `json:"horizon_days"`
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
	// ConfidenceBuckets and ByDirection carry only the bands that have a sample.
	// An empty band in the payload invites reasoning about evidence that is not
	// there.
	ConfidenceBuckets []ConfidenceBucket            `json:"confidence_buckets"`
	ByDirection       []RebalanceDirectionBreakdown `json:"by_direction"`
	// Note travels with the numbers on purpose: a ratio in a prompt with no
	// denominator beside it is read as a fact about the world.
	Note string `json:"note"`
}

// BuildRebalanceTrackRecord compresses a settled scorecard into the record, or
// returns nil when there is not enough of one to be worth acting on.
func BuildRebalanceTrackRecord(windowDays, horizonDays int, card RebalanceScorecard) *RebalanceTrackRecord {
	decided := card.CorrectCount + card.WrongCount
	if decided < MinTrackRecordSample {
		return nil
	}
	record := &RebalanceTrackRecord{
		WindowDays: windowDays, HorizonDays: horizonDays,
		ScoredCount: card.ScoredCount, CorrectCount: card.CorrectCount,
		WrongCount: card.WrongCount, FlatCount: card.FlatCount,
		AccuracyPct: card.AccuracyPct, AvgReturnPct: card.AvgReturnPct,
		AvgExcessReturnPct: card.AvgExcessReturnPct,
		ConfidenceBuckets:  []ConfidenceBucket{},
		ByDirection:        []RebalanceDirectionBreakdown{},
	}
	for _, bucket := range card.ConfidenceBuckets {
		if bucket.Scored > 0 {
			record.ConfidenceBuckets = append(record.ConfidenceBuckets, bucket)
		}
	}
	for _, row := range card.ByDirection {
		if row.Scored > 0 {
			record.ByDirection = append(record.ByDirection, row)
		}
	}
	record.Note = fmt.Sprintf(
		"准确率分母为 %d 个已分出对错的方向性目标（共 %d 个已结算，其中 %d 个持平——区间涨跌恰好为零，既不算判对也不算判错，不进分子也不进分母）。"+
			"统计窗口为最近 %d 天内生成的建议，每个目标按其生成日之后第 %d 根净值 K 线结算。"+
			"样本不足的档位没有 accuracy_pct，那不是 0。avg_excess_return_pct 是扣掉同期沪深300 涨跌之后剩下的部分：准确率本身分不清「判断好」和「行情好」，牛市里每一次加仓都会被判对。它为负说明这些判断没有跑赢直接持有大盘。缺失表示取不到指数区间，不是 0。",
		decided, card.ScoredCount, card.FlatCount, windowDays, horizonDays)
	// The cap qualifies the ratio the prompt is about to calibrate against, so it
	// travels with it — see the verdict side for the same clause.
	if card.ScanTruncated {
		record.Note += " " + scanCapNote(card.ScanLimit)
	}
	return record
}
