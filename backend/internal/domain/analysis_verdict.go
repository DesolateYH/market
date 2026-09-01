package domain

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ErrInvalidVerdict marks a verdict the caller (or the model) got wrong.
var ErrInvalidVerdict = errors.New("结构化判断无效")

// VerdictAction is the direction of one judgement.
type VerdictAction string

const (
	VerdictActionAdd   VerdictAction = "add"   // 加仓
	VerdictActionTrim  VerdictAction = "trim"  // 减仓
	VerdictActionHold  VerdictAction = "hold"  // 维持
	VerdictActionWatch VerdictAction = "watch" // 观察
	VerdictActionExit  VerdictAction = "exit"  // 清仓
)

func (a VerdictAction) Valid() bool {
	switch a {
	case VerdictActionAdd, VerdictActionTrim, VerdictActionHold, VerdictActionWatch, VerdictActionExit:
		return true
	}
	return false
}

// Directional reports whether this action makes a claim a future price can
// settle.
//
// hold and watch do not. Scoring them requires inventing a threshold for "stayed
// flat enough", and whatever number is picked, most of the judgements land on
// the generous side of it — the accuracy figure then mostly measures how often
// the model declined to commit. They are counted and displayed, never scored.
func (a VerdictAction) Directional() bool {
	return a == VerdictActionAdd || a == VerdictActionTrim || a == VerdictActionExit
}

// ExpectsRise reports which way a directional action is betting.
func (a VerdictAction) ExpectsRise() bool { return a == VerdictActionAdd }

var verdictActionLabels = map[VerdictAction]string{
	VerdictActionAdd:   "加仓",
	VerdictActionTrim:  "减仓",
	VerdictActionHold:  "维持",
	VerdictActionWatch: "观察",
	VerdictActionExit:  "清仓",
}

func (a VerdictAction) Label() string {
	if label, ok := verdictActionLabels[a]; ok {
		return label
	}
	return string(a)
}

// DefaultVerdictHorizonDays is the evaluation window in trading bars when the
// model does not name one.
const DefaultVerdictHorizonDays = 20

// MaxVerdictHorizonDays bounds what a verdict may ask for. A year-long horizon
// on a report that is regenerated weekly would never settle.
const MaxVerdictHorizonDays = 250

// Verdict is one machine-readable judgement about one holding.
//
// It exists so that a report can be scored. Prose cannot be: "关注其估值压力"
// is not a claim a future price either confirms or refutes.
type Verdict struct {
	ID          string        `json:"id"`
	RunID       string        `json:"run_id"`
	Code        string        `json:"code"`
	Name        string        `json:"name"`
	Action      VerdictAction `json:"action"`
	Confidence  int           `json:"confidence"`   // 0-100
	HorizonDays int           `json:"horizon_days"` // 交易日
	// KeyAssumption is what would have to be true for this to hold. It is worth
	// more than the confidence number when reviewing a wrong call: a percentage
	// says how sure the model was, this says what it was sure about.
	KeyAssumption string `json:"key_assumption"`
	Rationale     string `json:"rationale"`
	// NavAtVerdict is the cumulative net value when the judgement was made.
	//
	// Recorded at write time on purpose. The recommendation backtest learned this
	// the hard way: picks made before entry-price capture existed can never be
	// evaluated, and there is no way to recover the number afterwards.
	NavAtVerdict float64   `json:"nav_at_verdict"`
	VerdictDate  string    `json:"verdict_date"` // 交易日 YYYY-MM-DD
	CreatedAt    time.Time `json:"created_at"`
}

// VerdictDraft is what the model returns, before the server stamps it.
type VerdictDraft struct {
	Code          string        `json:"code"`
	Name          string        `json:"name"`
	Action        VerdictAction `json:"action"`
	Confidence    int           `json:"confidence"`
	HorizonDays   int           `json:"horizon_days"`
	KeyAssumption string        `json:"key_assumption"`
	Rationale     string        `json:"rationale"`
}

// VerdictDraftSet is the whole structured half of one analysis.
type VerdictDraftSet struct {
	Verdicts []VerdictDraft `json:"verdicts"`
}

// NormalizeVerdictDraft validates and fills a draft.
//
// A draft that is merely odd (no horizon, a confidence over 100) is repaired;
// one that is unusable (no code, an action outside the vocabulary) is rejected,
// because a verdict with no direction cannot be scored and a verdict with no
// code cannot be matched to a price.
func NormalizeVerdictDraft(draft VerdictDraft) (VerdictDraft, error) {
	draft.Code = NormalizeCode(draft.Code)
	if draft.Code == "" {
		return VerdictDraft{}, fmt.Errorf("%w：缺少代码", ErrInvalidVerdict)
	}
	if !draft.Action.Valid() {
		return VerdictDraft{}, fmt.Errorf("%w：%s 的判断动作 %q 不在 add/trim/hold/watch/exit 之内",
			ErrInvalidVerdict, draft.Code, draft.Action)
	}
	if draft.Confidence < 0 {
		draft.Confidence = 0
	}
	if draft.Confidence > 100 {
		draft.Confidence = 100
	}
	if draft.HorizonDays <= 0 {
		draft.HorizonDays = DefaultVerdictHorizonDays
	}
	if draft.HorizonDays > MaxVerdictHorizonDays {
		draft.HorizonDays = MaxVerdictHorizonDays
	}
	draft.Name = strings.TrimSpace(draft.Name)
	draft.KeyAssumption = strings.TrimSpace(draft.KeyAssumption)
	draft.Rationale = strings.TrimSpace(draft.Rationale)
	return draft, nil
}

// VerdictSkipKind is why a verdict produced no outcome.
type VerdictSkipKind string

const (
	// VerdictSkipNotDirectional — hold/watch. Never scored, by design.
	VerdictSkipNotDirectional VerdictSkipKind = "not_directional"
	// VerdictSkipNotDue — the horizon has not elapsed yet. Answerable later.
	VerdictSkipNotDue VerdictSkipKind = "not_due"
	// VerdictSkipNoEntryNav — no net value was captured when the judgement was
	// made. Permanently unevaluable.
	VerdictSkipNoEntryNav VerdictSkipKind = "no_entry_nav"
	// VerdictSkipNavUnavailable — the net value history could not be read.
	VerdictSkipNavUnavailable VerdictSkipKind = "nav_unavailable"
)

// VerdictOutcome is one directional verdict settled against a later price.
type VerdictOutcome struct {
	VerdictID      string        `json:"verdict_id"`
	RunID          string        `json:"run_id"`
	Code           string        `json:"code"`
	Name           string        `json:"name"`
	Action         VerdictAction `json:"action"`
	Confidence     int           `json:"confidence"`
	HorizonDays    int           `json:"horizon_days"`
	EntryTradeDate string        `json:"entry_trade_date"`
	EntryNav       float64       `json:"entry_nav"`
	EvalTradeDate  string        `json:"eval_trade_date"`
	EvalNav        float64       `json:"eval_nav"`
	ReturnPct      float64       `json:"return_pct"`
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
	// Correct is nil when the move was exactly zero — see ScoreVerdict.
	Correct *bool `json:"correct"`
}

// VerdictSkip is a verdict with no outcome, and why.
type VerdictSkip struct {
	VerdictID string          `json:"verdict_id"`
	Code      string          `json:"code"`
	Name      string          `json:"name"`
	Action    VerdictAction   `json:"action"`
	Kind      VerdictSkipKind `json:"kind"`
	Reason    string          `json:"reason"`
}

// ScoreVerdict settles a directional verdict against the realized move.
//
// Exactly zero is neither right nor wrong, so it is counted on its own and kept
// out of both halves of the accuracy ratio. Putting it in the denominator was
// the first attempt and it has a degenerate case: a sample that happens to be
// all-flat then reports 0% accuracy, which reads as "wrong every time" about
// judgements that were never settled. FlatCount is displayed next to the ratio
// so the denominator cannot shrink unnoticed.
func ScoreVerdict(action VerdictAction, returnPct float64) *bool {
	if !action.Directional() || returnPct == 0 {
		return nil
	}
	correct := (returnPct > 0) == action.ExpectsRise()
	return &correct
}

// MinConfidenceBucketSample is the fewest verdicts a confidence bucket needs
// before its accuracy is shown as a percentage.
//
// Below it the bucket still reports its count. Two-of-three reads as 67% and
// invites exactly the conclusion the sample cannot support.
const MinConfidenceBucketSample = 5

// ConfidenceBucket is one slice of the scorecard by how sure the model was.
type ConfidenceBucket struct {
	Label string `json:"label"`
	Min   int    `json:"min"`
	Max   int    `json:"max"`
	// Scored is how many directional verdicts landed in this bucket.
	Scored       int `json:"scored"`
	CorrectCount int `json:"correct_count"`
	WrongCount   int `json:"wrong_count"`
	FlatCount    int `json:"flat_count"`
	// AccuracyPct is nil below MinConfidenceBucketSample.
	AccuracyPct  *float64 `json:"accuracy_pct"`
	AvgReturnPct *float64 `json:"avg_return_pct"`
}

// confidenceBuckets are the three bands the scorecard splits on.
var confidenceBuckets = []struct {
	label    string
	min, max int
}{
	{"低（0-59）", 0, 59},
	{"中（60-79）", 60, 79},
	{"高（80-100）", 80, 100},
}

// ActionBreakdown is the scorecard sliced by what was advised.
type ActionBreakdown struct {
	Action VerdictAction `json:"action"`
	Label  string        `json:"label"`
	Total  int           `json:"total"`
	Scored int           `json:"scored"`
	// DecidedCount is Scored minus the exactly-flat ones — the accuracy divisor.
	DecidedCount int      `json:"decided_count"`
	CorrectCount int      `json:"correct_count"`
	AccuracyPct  *float64 `json:"accuracy_pct"`
	AvgReturnPct *float64 `json:"avg_return_pct"`
}

// VerdictScorecard is "how often is this thing right", with its denominator
// attached to every figure.
type VerdictScorecard struct {
	// VerdictsTotal is every verdict in the window, directional or not.
	VerdictsTotal int `json:"verdicts_total"`
	// ScoredCount is the denominator for AccuracyPct.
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
	ByAction          []ActionBreakdown  `json:"by_action"`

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

// SummarizeVerdicts builds the scorecard from settled outcomes and the verdicts
// that produced none.
func SummarizeVerdicts(outcomes []VerdictOutcome, skipped []VerdictSkip) VerdictScorecard {
	card := VerdictScorecard{
		VerdictsTotal:     len(outcomes) + len(skipped),
		ConfidenceBuckets: []ConfidenceBucket{},
		ByAction:          []ActionBreakdown{},
	}
	for _, skip := range skipped {
		switch skip.Kind {
		case VerdictSkipNotDirectional:
			card.NotDirectionalCount++
		case VerdictSkipNotDue:
			card.PendingCount++
		default:
			card.ExcludedCount++
		}
	}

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
	}
	card.ScoredCount = len(outcomes)

	card.Caveats = []string{
		"方向准确率只统计加仓/减仓/清仓：维持与观察没有方向，把它们算进来会稀释出一个更好看的数字。",
		"区间收益按累计净值计算（含分红再投），窗口是净值序列里的第 N 根 K 线，不是自然日加减。",
		"区间涨跌恰好为零的判断单列，不计入准确率的分子与分母：它既不是判断对了也不是判断错了。",
		"这是「判断方向对不对」，不是「照着做能赚多少」：它不含仓位、成本与交易摩擦。",
		"「超额」= 该笔的区间收益 − 同期沪深300 涨跌，用来把大盘的涨跌从判断里分出来。它回答的是「有没有比直接拿着大盘更好」，不是同类基金基准；宽基指数对债基、QDII 这类标的并不合适。另外基金收益按累计净值（含分红再投），沪深300 是价格指数（不含成分股分红），所以超额被系统性高估约每年 2%。取不到指数区间的那几笔不参与这个平均，分母单列。",
	}
	card.DenominatorNote = fmt.Sprintf(
		"准确率分母为 %d 条已分出对错的方向性判断（另有 %d 条恰好持平不计对错；共 %d 条判断，其中 %d 条为维持/观察不计方向，%d 条还不到评估时点，%d 条无法评估）",
		card.CorrectCount+card.WrongCount, card.FlatCount, card.VerdictsTotal,
		card.NotDirectionalCount, card.PendingCount, card.ExcludedCount)

	card.ConfidenceBuckets = summarizeConfidenceBuckets(outcomes)
	card.ByAction = summarizeByAction(outcomes, skipped)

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

// confidenceSample is the least a settled call has to expose to be bucketed.
//
// The buckets, the sample floor and the withheld-ratio rule are shared with the
// rebalance scorecard through this type on purpose: two scorecards that split on
// confidence differently would eventually disagree about what 高置信度 means,
// and the whole point of the split is comparing one against the other.
type confidenceSample struct {
	Confidence int
	Correct    *bool
	ReturnPct  float64
}

func summarizeConfidenceBuckets(outcomes []VerdictOutcome) []ConfidenceBucket {
	samples := make([]confidenceSample, 0, len(outcomes))
	for _, outcome := range outcomes {
		samples = append(samples, confidenceSample{
			Confidence: outcome.Confidence, Correct: outcome.Correct, ReturnPct: outcome.ReturnPct,
		})
	}
	return summarizeConfidenceBucketsFrom(samples)
}

func summarizeConfidenceBucketsFrom(samples []confidenceSample) []ConfidenceBucket {
	buckets := make([]ConfidenceBucket, 0, len(confidenceBuckets))
	for _, def := range confidenceBuckets {
		bucket := ConfidenceBucket{Label: def.label, Min: def.min, Max: def.max}
		returns := []float64{}
		for _, sample := range samples {
			if sample.Confidence < def.min || sample.Confidence > def.max {
				continue
			}
			bucket.Scored++
			returns = append(returns, sample.ReturnPct)
			switch {
			case sample.Correct == nil:
				bucket.FlatCount++
			case *sample.Correct:
				bucket.CorrectCount++
			default:
				bucket.WrongCount++
			}
		}
		// Below the floor the count still shows; the percentage does not. Two of
		// three reads as 67% and invites a conclusion three samples cannot carry.
		decided := bucket.CorrectCount + bucket.WrongCount
		if bucket.Scored >= MinConfidenceBucketSample && decided > 0 {
			accuracy := round2(float64(bucket.CorrectCount) / float64(decided) * 100)
			bucket.AccuracyPct = &accuracy
			avg := round2(sum(returns) / float64(len(returns)))
			bucket.AvgReturnPct = &avg
		}
		buckets = append(buckets, bucket)
	}
	return buckets
}

func summarizeByAction(outcomes []VerdictOutcome, skipped []VerdictSkip) []ActionBreakdown {
	order := []VerdictAction{VerdictActionAdd, VerdictActionTrim, VerdictActionExit, VerdictActionHold, VerdictActionWatch}
	totals := map[VerdictAction]int{}
	for _, outcome := range outcomes {
		totals[outcome.Action]++
	}
	for _, skip := range skipped {
		totals[skip.Action]++
	}

	rows := make([]ActionBreakdown, 0, len(order))
	for _, action := range order {
		if totals[action] == 0 {
			continue
		}
		row := ActionBreakdown{Action: action, Label: action.Label(), Total: totals[action]}
		returns := []float64{}
		for _, outcome := range outcomes {
			if outcome.Action != action {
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

func sum(values []float64) float64 {
	total := 0.0
	for _, value := range values {
		total += value
	}
	return total
}

// SortVerdicts orders a run's verdicts for display: the actions that ask for a
// trade first, then by how sure the model was.
func SortVerdicts(verdicts []Verdict) {
	rank := map[VerdictAction]int{
		VerdictActionExit: 0, VerdictActionTrim: 1, VerdictActionAdd: 2,
		VerdictActionWatch: 3, VerdictActionHold: 4,
	}
	sort.SliceStable(verdicts, func(i, j int) bool {
		if rank[verdicts[i].Action] != rank[verdicts[j].Action] {
			return rank[verdicts[i].Action] < rank[verdicts[j].Action]
		}
		return verdicts[i].Confidence > verdicts[j].Confidence
	})
}
