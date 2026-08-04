package domain

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"time"
)

var (
	// ErrInvalidBacktest is a caller mistake (a nonsense horizon), not a data gap.
	ErrInvalidBacktest = errors.New("回测参数无效")
	// ErrBacktestNotDue means the pick has not aged the full horizon yet. This is
	// the expected state for a fresh recommendation, not a failure.
	ErrBacktestNotDue = errors.New("还不到评估时点")
	// ErrBacktestNoEntryBar means the entry day falls outside the published net
	// value series, so there is no bar to start counting from.
	ErrBacktestNoEntryBar = errors.New("净值序列中找不到入场交易日")
)

// BacktestSkipKind is why a pick produced no outcome. It is machine-readable
// because "will be answerable later" and "never will be" must not be shown as
// one number: the first shrinks on its own, the second needs a fix.
type BacktestSkipKind string

const (
	// BacktestSkipNotDue — 还不到评估时点. Becomes an outcome with time.
	BacktestSkipNotDue BacktestSkipKind = "not_due"
	// BacktestSkipNoEntryNav — the pick predates entry-price capture, or its net
	// value could not be read that day. Permanently unevaluable.
	BacktestSkipNoEntryNav BacktestSkipKind = "no_entry_nav"
	// BacktestSkipNavUnavailable — the fund's net value history could not be
	// fetched or parsed this time.
	BacktestSkipNavUnavailable BacktestSkipKind = "nav_unavailable"
)

// RecommendationOutcome is one pick's realized return over a fixed horizon.
//
// Both net values come from the same series, so ReturnPct is reproducible from
// the row itself. That is deliberate: mixing a stored entry price with a
// refetched series would break the moment the fund splits its units and the
// upstream restates its history — the stored snapshot would not be restated with
// it, and the difference would be reported as a gain nobody made.
type RecommendationOutcome struct {
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	HorizonDays    int       `json:"horizon_days"`
	EntryTradeDate string    `json:"entry_trade_date"`
	EntryNav       float64   `json:"entry_nav"`
	EvalTradeDate  string    `json:"eval_trade_date"`
	EvalNav        float64   `json:"eval_nav"`
	ReturnPct      float64   `json:"return_pct"`
	ComputedAt     time.Time `json:"computed_at"`
}

// RecommendationSkip is a pick with no outcome, and why not. A pick silently
// missing from the list would quietly shrink the denominator.
type RecommendationSkip struct {
	Code   string           `json:"code"`
	Name   string           `json:"name"`
	Kind   BacktestSkipKind `json:"kind"`
	Reason string           `json:"reason"`
}

// RecommendationBacktestSummary is the aggregate, with its denominator attached.
//
// Every ratio is a pointer so that "nothing has been evaluated yet" cannot be
// rendered as 0% — a 0% average return is a claim about performance, and an
// empty sample has not made one.
type RecommendationBacktestSummary struct {
	HorizonDays int `json:"horizon_days"`
	// PicksTotal is 推荐总数; EvaluatedCount is 已到评估时点的只数. They are
	// separate fields because every other number here is over the second one.
	PicksTotal      int      `json:"picks_total"`
	EvaluatedCount  int      `json:"evaluated_count"`
	PendingCount    int      `json:"pending_count"`
	ExcludedCount   int      `json:"excluded_count"`
	AvgReturnPct    *float64 `json:"avg_return_pct"`
	MedianReturnPct *float64 `json:"median_return_pct"`
	RisingCount     int      `json:"rising_count"`
	// RisingRatePct is 上涨比例, NOT a 胜率 — see SummarizeBacktest.
	RisingRatePct   *float64 `json:"rising_rate_pct"`
	DenominatorNote string   `json:"denominator_note"`
	MetricNote      string   `json:"metric_note"`
}

// EvalBarAfter locates the entry bar and the bar horizonBars trading bars after
// it, in an actual net value series.
//
// "N trading days later" is the Nth bar after the entry bar, never entry date +
// N days. There is no trading calendar in this app and inventing one would be
// worse than not having one: a naive +30 days lands on whatever the market did
// around a holiday, and around Chinese New Year that is off by a week.
//
// The entry bar is the first bar dated on or after entryDate — for a weekday net
// value that is the day itself, and for a pick recorded when the fund had not
// published yet it is the first day the money could actually have gone in.
//
// Returns ErrBacktestNotDue when the series does not reach the horizon yet. The
// caller must NOT substitute the last available bar: a pick three days old would
// then report its three-day move as a thirty-day result.
func EvalBarAfter(series []FundNetValuePoint, entryDate string, horizonBars int) (entry, eval FundNetValuePoint, err error) {
	if horizonBars <= 0 {
		return entry, eval, fmt.Errorf("%w：评估周期需为正的交易日数", ErrInvalidBacktest)
	}
	if entryDate == "" {
		return entry, eval, ErrBacktestNoEntryBar
	}
	// Sort a copy: the caller's slice may be shared (the net value cache hands out
	// copies for exactly this reason, and reordering it would be invisible here).
	sorted := make([]FundNetValuePoint, len(series))
	copy(sorted, series)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Date < sorted[j].Date })

	entryIdx := -1
	for i, p := range sorted {
		// Dates are zero-padded "2006-01-02", so string order is chronological.
		if p.Date >= entryDate {
			entryIdx = i
			break
		}
	}
	if entryIdx < 0 {
		return entry, eval, ErrBacktestNoEntryBar
	}
	evalIdx := entryIdx + horizonBars
	if evalIdx >= len(sorted) {
		return entry, eval, ErrBacktestNotDue
	}
	return sorted[entryIdx], sorted[evalIdx], nil
}

// ReturnPctBetween is the realized return in percent, rounded to 2 decimals.
// ok=false when either end is not a usable price: a 0 or negative net value is
// missing data, and dividing by it manufactures a return out of nothing.
func ReturnPctBetween(entryNav, evalNav float64) (float64, bool) {
	if entryNav <= 0 || evalNav <= 0 || math.IsInf(entryNav, 0) || math.IsInf(evalNav, 0) {
		return 0, false
	}
	return round2((evalNav/entryNav - 1) * 100), true
}

// SummarizeBacktest aggregates the outcomes, always over a stated denominator.
//
// On the metric: RisingRatePct is 上涨比例 — the share of picks that were up at
// the evaluation point — and it is deliberately NOT called 胜率. A 胜率 means
// "beat something", and this app has no defensible baseline to beat a fund
// against: there is no category index for a 主题基金 plumbed in, and the median
// of the same run's picks is not a baseline but a quantity derived from the
// picks themselves (half of them beat it by construction, so a "hit rate"
// against it would say nothing about the recommendation and everything about
// arithmetic). Reporting the raw return honestly beats reporting a prettier
// number that means nothing.
func SummarizeBacktest(horizonDays, picksTotal int, outcomes []RecommendationOutcome, skipped []RecommendationSkip) RecommendationBacktestSummary {
	s := RecommendationBacktestSummary{
		HorizonDays:    horizonDays,
		PicksTotal:     picksTotal,
		EvaluatedCount: len(outcomes),
	}
	for _, skip := range skipped {
		if skip.Kind == BacktestSkipNotDue {
			s.PendingCount++
			continue
		}
		s.ExcludedCount++
	}
	s.MetricNote = "上涨比例 = 已到评估时点的推荐中收益为正的占比。本回测没有可比的市场基准（同一轮推荐的中位数是这些推荐自身的派生量，不构成基准），因此只报上涨比例，不称胜率。收益按累计净值计算（含分红再投）。"
	s.DenominatorNote = fmt.Sprintf("%d 只已到评估时点（共 %d 只推荐；%d 只还不到评估时点，%d 只无法评估）",
		s.EvaluatedCount, s.PicksTotal, s.PendingCount, s.ExcludedCount)
	if len(outcomes) == 0 {
		return s
	}

	returns := make([]float64, 0, len(outcomes))
	total := 0.0
	for _, o := range outcomes {
		returns = append(returns, o.ReturnPct)
		total += o.ReturnPct
		if o.ReturnPct > 0 {
			s.RisingCount++
		}
	}
	avg := round2(total / float64(len(returns)))
	median := medianOf(returns)
	rising := round2(float64(s.RisingCount) / float64(len(returns)) * 100)
	s.AvgReturnPct = &avg
	s.MedianReturnPct = &median
	s.RisingRatePct = &rising
	return s
}

func medianOf(values []float64) float64 {
	sorted := make([]float64, len(values))
	copy(sorted, values)
	sort.Float64s(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return round2(sorted[mid])
	}
	return round2((sorted[mid-1] + sorted[mid]) / 2)
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
