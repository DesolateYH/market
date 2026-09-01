package domain

import "fmt"

// RebalanceDirection is which way one rebalance target bets, read off the gap
// between the weight the book holds today and the weight the advice asks for.
//
// Deliberately derived from the two weights rather than from the action row's
// buy/sell type. Every risk control downstream of the model — the chase guard,
// the turnover cap, the cash cap, the minimum trade floor — rewrites that type
// (a blocked buy ships as 观察) while leaving both weights untouched. Scoring
// the type would therefore measure how often the guards fired, and the question
// being asked here is whether the recommendation itself was right.
type RebalanceDirection string

const (
	RebalanceDirectionIncrease RebalanceDirection = "increase"
	RebalanceDirectionDecrease RebalanceDirection = "decrease"
	// RebalanceDirectionFlat is "leave it where it is" — no claim a price can
	// settle, and never scored. Same stance as hold/watch on the verdict side.
	RebalanceDirectionFlat RebalanceDirection = "flat"
)

var rebalanceDirectionLabels = map[RebalanceDirection]string{
	RebalanceDirectionIncrease: "加仓",
	RebalanceDirectionDecrease: "减仓",
	RebalanceDirectionFlat:     "维持",
}

func (d RebalanceDirection) Label() string {
	if label, ok := rebalanceDirectionLabels[d]; ok {
		return label
	}
	return string(d)
}

// Directional reports whether this direction makes a claim a future price can
// settle.
func (d RebalanceDirection) Directional() bool {
	return d == RebalanceDirectionIncrease || d == RebalanceDirectionDecrease
}

// ExpectsRise reports which way a directional target is betting.
func (d RebalanceDirection) ExpectsRise() bool { return d == RebalanceDirectionIncrease }

// RebalanceFlatWeightEpsilon is the weight gap below which the two weights are
// treated as the same number.
//
// It exists for float noise and for gaps too small to render — weights are shown
// to a tenth of a percentage point, so half of one is already invisible. It is
// NOT a judgement about which trades are worth making: a real instruction to
// trim from 10% to 9% is a real bet that the price falls, however small the sum
// involved, and 最小交易金额 already decides separately whether it ships.
const RebalanceFlatWeightEpsilon = 0.0005

// RebalanceDirectionOf reads the direction out of the pair of weights, both as
// 0-1 fractions.
func RebalanceDirectionOf(currentWeight, targetWeight float64) RebalanceDirection {
	delta := targetWeight - currentWeight
	switch {
	case delta > RebalanceFlatWeightEpsilon:
		return RebalanceDirectionIncrease
	case delta < -RebalanceFlatWeightEpsilon:
		return RebalanceDirectionDecrease
	default:
		return RebalanceDirectionFlat
	}
}

// ScoreRebalanceTarget settles a directional target against the realized move.
//
// Exactly zero is neither right nor wrong and is kept out of both halves of the
// ratio, for the reason spelled out on ScoreVerdict: an all-flat sample would
// otherwise report 0% accuracy, which reads as "wrong every time" about calls
// that were never settled at all.
func ScoreRebalanceTarget(direction RebalanceDirection, returnPct float64) *bool {
	if !direction.Directional() || returnPct == 0 {
		return nil
	}
	correct := (returnPct > 0) == direction.ExpectsRise()
	return &correct
}

// RebalanceSkipKind is why a target produced no outcome.
//
// Its own type rather than a shared one: "not directional" is a permanent
// property of the advice, "not due" answers itself with time, and the other two
// are data gaps that may or may not close. Collapsing them into one count would
// hide which of those the number is made of.
type RebalanceSkipKind string

const (
	// RebalanceSkipNotDirectional — the target keeps the weight where it is.
	RebalanceSkipNotDirectional RebalanceSkipKind = "not_directional"
	// RebalanceSkipNotDue — the horizon has not elapsed yet. Answerable later.
	RebalanceSkipNotDue RebalanceSkipKind = "not_due"
	// RebalanceSkipNotValidated — the code failed validation and shipped as a watch
	// item, so no rebalance was ever advised. Scoring it would credit or blame the
	// model for a trade the system refused to make.
	RebalanceSkipNotValidated RebalanceSkipKind = "not_validated"
	// RebalanceSkipNoCurrentWeight — nothing recorded what the book held in this
	// code at the time, so there is no gap to read a direction out of. Reading the
	// missing weight as 0 would turn every 维持 into a brand new position.
	RebalanceSkipNoCurrentWeight RebalanceSkipKind = "no_current_weight"
	// RebalanceSkipNoEntryDate — no trading day was recorded for the run, so there
	// is no bar to start counting from.
	RebalanceSkipNoEntryDate RebalanceSkipKind = "no_entry_date"
	// RebalanceSkipNavUnavailable — the net value history could not be read, or
	// the run's day falls outside it.
	RebalanceSkipNavUnavailable RebalanceSkipKind = "nav_unavailable"
)

// RebalanceTargetOutcome is one rebalance target settled against a later price.
//
// Both net values come from the same series, so ReturnPct is reproducible from
// the row. The entry net value recorded on the target itself is deliberately not
// used as the divisor: after a 份额折算 the upstream restates its whole history
// while that snapshot is not restated with it, and the two divided against each
// other would report the restatement as a return.
type RebalanceTargetOutcome struct {
	RunID         string             `json:"run_id"`
	PortfolioID   string             `json:"portfolio_id"`
	Code          string             `json:"code"`
	Name          string             `json:"name"`
	Direction     RebalanceDirection `json:"direction"`
	CurrentWeight float64            `json:"current_weight"`
	TargetWeight  float64            `json:"target_weight"`
	// Confidence is nil for every target written before the model was asked for
	// one. Those are settled and counted like any other; they just cannot take
	// part in the calibration split.
	Confidence     *int    `json:"confidence"`
	HorizonDays    int     `json:"horizon_days"`
	EntryTradeDate string  `json:"entry_trade_date"`
	EntryNav       float64 `json:"entry_nav"`
	EvalTradeDate  string  `json:"eval_trade_date"`
	EvalNav        float64 `json:"eval_nav"`
	ReturnPct      float64 `json:"return_pct"`
	// MarketReturnPct is what the broad index did over the same two trading days,
	// and ExcessReturnPct is this settlement minus it. Both absent together when
	// the index series does not reach the window — a missing comparison, not a
	// market that did nothing.
	//
	// Reported beside the return rather than in place of it: a hit rate on its own
	// cannot tell a good call from a good month, and in a rising market every 加仓
	// scores correct, which is the shape that teaches the calibration loop that
	// high confidence keeps working.
	MarketReturnPct *float64 `json:"market_return_pct,omitempty"`
	ExcessReturnPct *float64 `json:"excess_return_pct,omitempty"`
	// Correct is nil when the move was exactly zero — see ScoreRebalanceTarget.
	Correct *bool `json:"correct"`
}

// RebalanceTargetSkip is a target with no outcome, and why. Dropping one
// silently would shrink the denominator without saying so.
type RebalanceTargetSkip struct {
	RunID     string             `json:"run_id"`
	Code      string             `json:"code"`
	Name      string             `json:"name"`
	Direction RebalanceDirection `json:"direction"`
	Kind      RebalanceSkipKind  `json:"kind"`
	Reason    string             `json:"reason"`
}

// RebalanceDirectionBreakdown is the scorecard sliced by what was advised.
type RebalanceDirectionBreakdown struct {
	Direction RebalanceDirection `json:"direction"`
	Label     string             `json:"label"`
	Total     int                `json:"total"`
	Scored    int                `json:"scored"`
	// DecidedCount is Scored minus the exactly-flat ones — the accuracy divisor.
	DecidedCount int      `json:"decided_count"`
	CorrectCount int      `json:"correct_count"`
	AccuracyPct  *float64 `json:"accuracy_pct"`
	AvgReturnPct *float64 `json:"avg_return_pct"`
}

// RebalanceScorecard is "how often is the rebalance advice right", with its
// denominator attached to every figure.
type RebalanceScorecard struct {
	// TargetsTotal is every target looked at, settled or not.
	TargetsTotal int `json:"targets_total"`
	// ScoredCount is how many produced an outcome; CorrectCount+WrongCount is the
	// accuracy divisor, which is smaller whenever something closed exactly flat.
	ScoredCount         int `json:"scored_count"`
	CorrectCount        int `json:"correct_count"`
	WrongCount          int `json:"wrong_count"`
	FlatCount           int `json:"flat_count"`
	NotDirectionalCount int `json:"not_directional_count"`
	PendingCount        int `json:"pending_count"`
	ExcludedCount       int `json:"excluded_count"`

	AccuracyPct  *float64 `json:"accuracy_pct"`
	AvgReturnPct *float64 `json:"avg_return_pct"`

	ConfidenceBuckets []ConfidenceBucket `json:"confidence_buckets"`
	// NoConfidenceCount is settled targets the model never rated. They belong to
	// no bucket, and folding them into 低 would put a sentence in the model's
	// mouth it never said — see RecommendationTarget.Confidence.
	NoConfidenceCount int `json:"no_confidence_count"`

	ByDirection []RebalanceDirectionBreakdown `json:"by_direction"`

	// AvgExcessReturnPct is the average return above the broad index over the same
	// windows, across the settled rows where the comparison could be made. Absent
	// when none of them could — never zero, which would read as "exactly matched
	// the market".
	//
	// It is here because the accuracy above cannot tell a good call from a good
	// month: in a rising market every 加仓 is scored correct, and the calibration
	// loop then reads a bull run as the model's own high-confidence skill.
	AvgExcessReturnPct *float64 `json:"avg_excess_return_pct"`
	// ExcessComparedCount is the denominator for it. The comparison needs an index
	// bar at both ends, so it is not always every settled row.
	ExcessComparedCount int `json:"excess_compared_count"`

	DenominatorNote string   `json:"denominator_note"`
	Caveats         []string `json:"caveats"`
	// ScanTruncated reports that the read hit its row cap, so every count above
	// describes the rows that were read rather than the window that was asked
	// for. See NoteScanCap.
	ScanTruncated bool `json:"scan_truncated"`
	// ScanLimit is that cap, so a reader of the numbers can see the size of the
	// bite rather than only that one was taken.
	ScanLimit int `json:"scan_limit,omitempty"`
}

// SummarizeRebalanceTargets builds the scorecard from settled targets and the
// ones that produced no outcome.
func SummarizeRebalanceTargets(outcomes []RebalanceTargetOutcome, skipped []RebalanceTargetSkip) RebalanceScorecard {
	card := RebalanceScorecard{
		TargetsTotal:      len(outcomes) + len(skipped),
		ConfidenceBuckets: []ConfidenceBucket{},
		ByDirection:       []RebalanceDirectionBreakdown{},
	}
	for _, skip := range skipped {
		switch skip.Kind {
		case RebalanceSkipNotDirectional:
			card.NotDirectionalCount++
		case RebalanceSkipNotDue:
			card.PendingCount++
		default:
			card.ExcludedCount++
		}
	}

	samples := make([]confidenceSample, 0, len(outcomes))
	returns := make([]float64, 0, len(outcomes))
	for _, outcome := range outcomes {
		returns = append(returns, outcome.ReturnPct)
		switch {
		case outcome.Correct == nil:
			card.FlatCount++
		case *outcome.Correct:
			card.CorrectCount++
		default:
			card.WrongCount++
		}
		if outcome.Confidence == nil {
			card.NoConfidenceCount++
			continue
		}
		samples = append(samples, confidenceSample{
			Confidence: *outcome.Confidence, Correct: outcome.Correct, ReturnPct: outcome.ReturnPct,
		})
	}
	card.ScoredCount = len(outcomes)

	card.Caveats = []string{
		"方向准确率只统计加仓/减仓：把仓位维持不变的目标算进来需要先编一个「差不多没动」的阈值，而无论定在哪里，大多数目标都会落在它宽松的那一侧。",
		"区间收益按累计净值计算（含分红再投），窗口是净值序列里的第 N 根 K 线，不是自然日加减。",
		"区间涨跌恰好为零的目标单列，不计入准确率的分子与分母：它既不是判断对了也不是判断错了。",
		"方向取自目标仓位与当时持仓的差，而不是最终发出的买卖单：追高保护、单日调仓上限、可用资金与最小交易额都会改写买卖单，那些是风控是否生效，不是这份建议准不准。",
		"这是「方向对不对」，不是「照着做能赚多少」：它不含实际成交、成本与交易摩擦。",
		"「超额」= 该笔的区间收益 − 同期沪深300 涨跌，用来把大盘的涨跌从判断里分出来。它回答的是「有没有比直接拿着大盘更好」，不是同类基金基准；宽基指数对债基、QDII 这类标的并不合适。另外基金收益按累计净值（含分红再投），沪深300 是价格指数（不含成分股分红），所以超额被系统性高估约每年 2%。取不到指数区间的那几笔不参与这个平均，分母单列。",
	}
	card.DenominatorNote = fmt.Sprintf(
		"准确率分母为 %d 个已分出对错的方向性目标（另有 %d 个恰好持平不计对错；共 %d 个目标，其中 %d 个维持原仓位不计方向，%d 个还不到评估时点，%d 个无法评估）",
		card.CorrectCount+card.WrongCount, card.FlatCount, card.TargetsTotal,
		card.NotDirectionalCount, card.PendingCount, card.ExcludedCount)

	card.ConfidenceBuckets = summarizeConfidenceBucketsFrom(samples)
	card.ByDirection = summarizeByDirection(outcomes, skipped)

	if len(outcomes) == 0 {
		return card
	}
	if decided := card.CorrectCount + card.WrongCount; decided > 0 {
		accuracy := round2(float64(card.CorrectCount) / float64(decided) * 100)
		card.AccuracyPct = &accuracy
	}
	avg := round2(sum(returns) / float64(len(returns)))
	card.AvgReturnPct = &avg
	// Above the market over the same windows, on the rows where the comparison
	// exists. Averaged over its own denominator rather than over every settled
	// row: filling the gaps with zeros would quietly pull the number toward the
	// market's own return.
	excess := make([]float64, 0, len(outcomes))
	for _, outcome := range outcomes {
		if outcome.ExcessReturnPct != nil {
			excess = append(excess, *outcome.ExcessReturnPct)
		}
	}
	card.ExcessComparedCount = len(excess)
	if len(excess) > 0 {
		avgExcess := round2(sum(excess) / float64(len(excess)))
		card.AvgExcessReturnPct = &avgExcess
	}
	return card
}

func summarizeByDirection(outcomes []RebalanceTargetOutcome, skipped []RebalanceTargetSkip) []RebalanceDirectionBreakdown {
	order := []RebalanceDirection{RebalanceDirectionIncrease, RebalanceDirectionDecrease, RebalanceDirectionFlat}
	totals := map[RebalanceDirection]int{}
	for _, outcome := range outcomes {
		totals[outcome.Direction]++
	}
	for _, skip := range skipped {
		totals[skip.Direction]++
	}

	rows := make([]RebalanceDirectionBreakdown, 0, len(order))
	for _, direction := range order {
		if totals[direction] == 0 {
			continue
		}
		row := RebalanceDirectionBreakdown{Direction: direction, Label: direction.Label(), Total: totals[direction]}
		returns := []float64{}
		for _, outcome := range outcomes {
			if outcome.Direction != direction {
				continue
			}
			row.Scored++
			returns = append(returns, outcome.ReturnPct)
			if outcome.Correct == nil {
				continue
			}
			row.DecidedCount++
			if *outcome.Correct {
				row.CorrectCount++
			}
		}
		if row.Scored > 0 {
			if row.DecidedCount > 0 {
				accuracy := round2(float64(row.CorrectCount) / float64(row.DecidedCount) * 100)
				row.AccuracyPct = &accuracy
			}
			avg := round2(sum(returns) / float64(len(returns)))
			row.AvgReturnPct = &avg
		}
		rows = append(rows, row)
	}
	return rows
}
