package application

import (
	"context"
	"fmt"
	"log"
	"math"
	"sort"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

// PerformanceSnapshotSource yields a portfolio's completed-run holdings over time.
type PerformanceSnapshotSource interface {
	ListCompletedHoldings(ctx context.Context, userID, portfolioID string, sinceUnix int64) ([]repository.HoldingsSnapshot, error)
}

// BenchmarkHistorySource yields the last `bars` daily closes of an index,
// oldest first.
type BenchmarkHistorySource interface {
	DailyCloses(ctx context.Context, symbol string, bars int) ([]domain.IndexClose, error)
}

// DailyValueSource yields a portfolio's once-a-trading-day value points
// (repository.PortfolioSnapshotRepository).
type DailyValueSource interface {
	ListSince(ctx context.Context, userID, portfolioID string, sinceUnix int64) ([]repository.PortfolioSnapshot, error)
}

// Where a series' observations came from.
const (
	// PerfSourceDaily is the once-a-trading-day value snapshot: evenly spaced,
	// present whether or not anyone ran an analysis.
	PerfSourceDaily = "daily"
	// PerfSourceAnalysis is the older source — completed analysis runs — used
	// until a portfolio has two days of snapshots.
	PerfSourceAnalysis = "analysis"
)

type PerformanceService struct {
	src   PerformanceSnapshotSource
	bench BenchmarkHistorySource
	daily DailyValueSource
}

// NewPerformanceService takes a nil bench when index comparison is unavailable.
func NewPerformanceService(src PerformanceSnapshotSource, bench BenchmarkHistorySource) *PerformanceService {
	return &PerformanceService{src: src, bench: bench}
}

// WithDailyValues makes the daily value snapshots the preferred observation
// source, with analysis runs as the fallback for portfolios that do not have two
// days of them yet.
func (s *PerformanceService) WithDailyValues(daily DailyValueSource) *PerformanceService {
	s.daily = daily
	return s
}

// PerfPoint is one point on the performance series.
type PerfPoint struct {
	T                   time.Time `json:"t"`
	Value               float64   `json:"value"`
	CumulativeReturnPct float64   `json:"cumulative_return_pct"`
	DrawdownPct         float64   `json:"drawdown_pct"`
}

// BenchPoint is the index's return at one of the portfolio's observation times.
// ReturnPct is nil when the index history does not reach back that far — a blank
// gap in the chart, not a 0%.
type BenchPoint struct {
	T         time.Time `json:"t"`
	ReturnPct *float64  `json:"return_pct"`
}

// BenchmarkSeries is an index's return over the same window as the portfolio,
// normalized to 0% at the portfolio's first observation so the two curves start
// together.
type BenchmarkSeries struct {
	Code                string       `json:"code"`
	Name                string       `json:"name"`
	Points              []BenchPoint `json:"points"`
	CumulativeReturnPct float64      `json:"cumulative_return_pct"`
	ExcessReturnPct     float64      `json:"excess_return_pct"`
}

// MonthlyReturn is one calendar month's time-weighted return, so a long curve
// can be read as "which months made money" instead of eyeballing a line.
type MonthlyReturn struct {
	// Month is a Shanghai calendar month, "2006-01".
	Month     string  `json:"month"`
	ReturnPct float64 `json:"return_pct"`
}

// Performance is the full series + summary stats.
type Performance struct {
	Points              []PerfPoint     `json:"points"`
	CumulativeReturnPct float64         `json:"cumulative_return_pct"`
	MaxDrawdownPct      float64         `json:"max_drawdown_pct"`
	StartValue          float64         `json:"start_value"`
	EndValue            float64         `json:"end_value"`
	Count               int             `json:"count"`
	MonthlyReturns      []MonthlyReturn `json:"monthly_returns"`
	// Source is which observations the series was built from, so the UI can say
	// whether the curve is daily or only moves when an analysis runs.
	Source string `json:"source"`
	// AnnualizedReturnPct restates the chained return as a yearly rate. "+8%
	// 累计" says nothing until the reader knows over how long, and every other
	// figure on the page is already a rate or a bound.
	//
	// Absent, with AnnualizedReturnNote saying why, over a window shorter than
	// annualizeMinDays: a five-day 2% move annualizes to +330%, which is a number
	// nobody should act on rather than a small one.
	AnnualizedReturnPct  *float64 `json:"annualized_return_pct,omitempty"`
	AnnualizedReturnNote string   `json:"annualized_return_note,omitempty"`
	// AnnualizedVolatilityPct is the sample standard deviation of the per-period
	// returns scaled by sqrt(tradingDaysPerYear). It is what makes the yearly rate
	// comparable: the same return earned smoothly and earned through a 40% swing
	// are different products.
	//
	// Only for PerfSourceDaily, and only past volatilityMinPeriods. Analysis runs
	// happen whenever someone clicks Analyze — twice in an hour, then not for a
	// month — and scaling that spacing by sqrt(252) would invent a number.
	AnnualizedVolatilityPct *float64 `json:"annualized_volatility_pct,omitempty"`
	VolatilityNote          string   `json:"volatility_note,omitempty"`
	// Benchmark is absent when none was asked for, the code is unknown, there is
	// nothing to compare, or the fetch failed — BenchmarkError explains the last.
	Benchmark      *BenchmarkSeries `json:"benchmark,omitempty"`
	BenchmarkError string           `json:"benchmark_error,omitempty"`
	// SuspectSplits are the periods this engine is known to attribute wrongly: a
	// position whose implied share count moved a long way while its value barely
	// moved at all. That is what a share split or consolidation looks like from
	// here, and the engine reads the extra shares as a deposit and the halved price
	// as a loss — a 2:1 split shows as −50%.
	//
	// Reported, not corrected. Telling a split from a genuinely large price move
	// needs corporate-action data this app does not have, and a heuristic that draws
	// that line wrong would silently corrupt real returns. But a −50% that nothing
	// explains is indistinguishable from a real halving, which is the part worth
	// fixing.
	SuspectSplits []SuspectSplit `json:"suspect_splits,omitempty"`
}

// SuspectSplit is one period where the return figure above may be wrong.
type SuspectSplit struct {
	// Date is the observation the jump was seen at, i.e. the later of the pair.
	Date string `json:"date"`
	Code string `json:"code"`
	Name string `json:"name,omitempty"`
	// Ratio is shares after ÷ shares before: 2 for a 2:1 split, 0.1 for a 1:10
	// consolidation.
	Ratio float64 `json:"ratio"`
	// Note is the sentence to show. Built here so every surface says the same
	// thing about the same event.
	Note string `json:"note"`
}

// suspectSplitShareRatio is how far the implied share count has to move before a
// period is flagged.
//
// Implied shares are Amount ÷ price, and the price is an intraday estimate one day
// and a published NAV the next, so the count wobbles by fractions of a percent with
// nobody trading — the same wobble DiffPositions had to grow a relative epsilon
// for. The line sits far above it: a real split is 2:1 or 1:10, never 1.4.
const suspectSplitShareRatio = 1.4

// suspectSplitValueTolerancePct is how flat the position's value has to stay for the
// share move to be unexplained. A split moves no money, so the value only carries
// that day's ordinary return. A top-up moves both together and is not flagged.
const suspectSplitValueTolerancePct = 3.0

// annualizeMinDays is the shortest window worth restating as a yearly rate.
// Below a month the compounding exponent is large enough that a normal week's
// noise dominates the answer.
const annualizeMinDays = 30

// volatilityMinPeriods is how many per-period returns the standard deviation
// needs before it describes the portfolio rather than the sample.
const volatilityMinPeriods = 20

// tradingDaysPerYear is the conventional scaling for daily observations.
const tradingDaysPerYear = 252

func rangeToSince(rng string, now time.Time) int64 {
	switch rng {
	case "7d":
		return now.Add(-7 * 24 * time.Hour).Unix()
	case "30d":
		return now.Add(-30 * 24 * time.Hour).Unix()
	case "90d":
		return now.Add(-90 * 24 * time.Hour).Unix()
	default: // "all" or anything else
		return 0
	}
}

func (s *PerformanceService) Series(ctx context.Context, userID, portfolioID, rng, benchmarkCode string) (Performance, error) {
	perf, err := s.series(ctx, userID, portfolioID, rangeToSince(rng, time.Now()))
	if err != nil {
		return Performance{}, err
	}
	s.attachBenchmark(ctx, &perf, benchmarkCode)
	return perf, nil
}

// series builds the observation series, preferring the daily value snapshots.
// Analysis runs remain the fallback: portfolios predating the daily sweep keep
// the history they already have, and a brand-new portfolio shows a curve on its
// first analysis rather than waiting two days.
func (s *PerformanceService) series(ctx context.Context, userID, portfolioID string, since int64) (Performance, error) {
	if s.daily != nil {
		rows, err := s.daily.ListSince(ctx, userID, portfolioID, since)
		if err != nil {
			// A daily-source failure must not lose the curve entirely.
			log.Printf("performance: daily values for %s: %v", portfolioID, err)
		} else if len(rows) >= 2 {
			snaps := make([]repository.HoldingsSnapshot, 0, len(rows))
			for _, row := range rows {
				snaps = append(snaps, repository.HoldingsSnapshot{StartedAt: row.ObservedAt, Holdings: row.Holdings})
			}
			perf := computePerformance(snaps)
			perf.Source = PerfSourceDaily
			annualize(&perf)
			return perf, nil
		}
	}
	snaps, err := s.src.ListCompletedHoldings(ctx, userID, portfolioID, since)
	if err != nil {
		return Performance{}, err
	}
	perf := computePerformance(snaps)
	perf.Source = PerfSourceAnalysis
	annualize(&perf)
	return perf, nil
}

// annualize fills in the yearly rate and, where the observations support it, the
// volatility. It runs after the source is known because the two figures need
// different things: the rate needs only the endpoints and the span, while the
// volatility needs evenly spaced observations to have a scaling factor at all.
func annualize(perf *Performance) {
	if len(perf.Points) < 2 {
		return
	}
	first := perf.Points[0].T
	last := perf.Points[len(perf.Points)-1].T
	days := last.Sub(first).Hours() / 24
	switch {
	case days < annualizeMinDays:
		perf.AnnualizedReturnNote = fmt.Sprintf("区间只有 %.0f 天，年化会把几天的波动放大成一整年的收益，暂不给出", days)
	default:
		growth := 1 + perf.CumulativeReturnPct/100
		if growth <= 0 {
			// Nothing left to compound from. Prices alone cannot get here, but a
			// NaN on the page is worse than an explained blank.
			perf.AnnualizedReturnNote = "区间内本金已全部亏尽，年化无法计算"
		} else {
			rate := (math.Pow(growth, 365/days) - 1) * 100
			perf.AnnualizedReturnPct = &rate
		}
	}

	if perf.Source != PerfSourceDaily {
		perf.VolatilityNote = "波动率需要间隔一致的观测点；当前曲线来自分析运行，运行时间由人决定，算出来的年化波动没有意义"
		return
	}
	returns := periodReturns(perf.Points)
	if len(returns) < volatilityMinPeriods {
		perf.VolatilityNote = fmt.Sprintf("只有 %d 个观测区间，标准差描述的是样本而不是这个组合，暂不给出", len(returns))
		return
	}
	vol := stdDev(returns) * math.Sqrt(tradingDaysPerYear) * 100
	perf.AnnualizedVolatilityPct = &vol
}

// periodReturns reads the per-period returns back off the chained index, so they
// carry the same contribution handling as the curve itself.
func periodReturns(points []PerfPoint) []float64 {
	out := make([]float64, 0, len(points)-1)
	for i := 1; i < len(points); i++ {
		prev := 1 + points[i-1].CumulativeReturnPct/100
		if prev <= 0 {
			continue
		}
		out = append(out, (1+points[i].CumulativeReturnPct/100)/prev-1)
	}
	return out
}

// stdDev is the sample standard deviation (n−1): these observations are a sample
// of the portfolio's behaviour, not the whole population of it.
func stdDev(values []float64) float64 {
	if len(values) < 2 {
		return 0
	}
	mean := 0.0
	for _, v := range values {
		mean += v
	}
	mean /= float64(len(values))
	sum := 0.0
	for _, v := range values {
		sum += (v - mean) * (v - mean)
	}
	return math.Sqrt(sum / float64(len(values)-1))
}

// maxBenchmarkBars caps how much index history one request may pull.
const maxBenchmarkBars = 1200

// attachBenchmark decorates the series with the index comparison. A benchmark is
// a nice-to-have on top of the portfolio's own numbers, so every failure mode
// degrades to "no comparison" rather than failing the request.
func (s *PerformanceService) attachBenchmark(ctx context.Context, perf *Performance, code string) {
	if s.bench == nil || len(perf.Points) < 2 {
		return
	}
	benchmark, ok := domain.LookupBenchmark(code)
	if !ok {
		return
	}

	first := perf.Points[0].T
	last := perf.Points[len(perf.Points)-1].T
	closes, err := s.bench.DailyCloses(ctx, benchmark.Code, benchmarkBars(first, last))
	if err != nil {
		perf.BenchmarkError = "指数行情获取失败，暂时无法对比"
		return
	}

	aligned, ok := alignBenchmark(perf.Points, closes)
	if !ok || aligned.to <= aligned.from {
		// One covered observation gives 0% on both sides, which reads as "the
		// index went nowhere" rather than "there is nothing to compare yet".
		perf.BenchmarkError = "指数行情没有覆盖该区间，暂时无法对比"
		return
	}
	perf.Benchmark = &BenchmarkSeries{
		Code:                benchmark.Code,
		Name:                benchmark.Name,
		Points:              aligned.points,
		CumulativeReturnPct: aligned.cumulative,
		ExcessReturnPct:     portfolioReturnOver(perf.Points, aligned.from, aligned.to) - aligned.cumulative,
	}
}

// portfolioReturnOver re-bases the portfolio's chained return onto the window the
// index actually covers. Both ends matter: the index history may start after the
// portfolio's first observation, and — every day until the exchange publishes
// today's close — it stops before the last one. Comparing across different
// windows books the difference in windows as out/underperformance.
func portfolioReturnOver(points []PerfPoint, from, to int) float64 {
	end := 1 + points[to].CumulativeReturnPct/100
	if from <= 0 {
		return (end - 1) * 100
	}
	base := 1 + points[from].CumulativeReturnPct/100
	if base <= 0 {
		return (end - 1) * 100
	}
	return (end/base - 1) * 100
}

// benchmarkBars asks for enough daily bars to reach back past the first
// observation. Only ~5 of 7 calendar days are trading days, but asking for one
// bar per calendar day is both simpler and safely generous.
func benchmarkBars(first, last time.Time) int {
	days := int(last.Sub(first).Hours()/24) + 10
	if days < 30 {
		days = 30
	}
	if days > maxBenchmarkBars {
		days = maxBenchmarkBars
	}
	return days
}

// alignedBenchmark is the index read at the portfolio's observation times, plus
// the span of observations it actually covers.
type alignedBenchmark struct {
	points     []BenchPoint
	cumulative float64
	// from/to bracket the observations that have an index close: the history can
	// start after the first observation and, until today's close is published,
	// stops before the last one.
	from, to int
}

// alignBenchmark reads the index at each of the portfolio's observation times,
// taking the last close on or before that moment — an observation on a Sunday
// compares against Friday. The series is normalized to 0% at the first
// observation that has a close. Returns false when no observation has a close to
// stand on.
func alignBenchmark(points []PerfPoint, closes []domain.IndexClose) (alignedBenchmark, bool) {
	sorted := make([]domain.IndexClose, len(closes))
	copy(sorted, closes)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Date.Before(sorted[j].Date) })
	if len(sorted) == 0 {
		return alignedBenchmark{}, false
	}
	newest := sorted[len(sorted)-1].Date

	base, lastLevel := 0.0, 0.0
	out := make([]BenchPoint, 0, len(points))
	result := alignedBenchmark{from: -1, to: -1}
	for i, p := range points {
		level, matched, found := closeAsOf(sorted, p.T)
		if !found || level <= 0 {
			out = append(out, BenchPoint{T: p.T})
			continue
		}
		if base == 0 {
			base, result.from = level, i
		}
		// Coverage ends at the FIRST observation that falls back on the newest
		// close available. A later observation standing on that same close is past
		// where the index has data — typically today, before the exchange
		// publishes its close — and gets a blank rather than a flat segment
		// implying the index did not move. An observation on a non-trading day is
		// a different case: it legitimately carries the previous close forward,
		// and stays on the line.
		if result.to >= 0 {
			out = append(out, BenchPoint{T: p.T})
			continue
		}
		if matched.Equal(newest) {
			result.to = i
		}
		lastLevel = level
		ret := (level/base - 1) * 100
		out = append(out, BenchPoint{T: p.T, ReturnPct: &ret})
	}
	if result.from < 0 {
		return alignedBenchmark{}, false
	}
	if result.to < result.from {
		result.to = len(out) - 1
		for result.to > result.from && out[result.to].ReturnPct == nil {
			result.to--
		}
	}
	result.points = out
	result.cumulative = (lastLevel/base - 1) * 100
	return result, true
}

// closeAsOf finds the last close dated on or before at, and which day it came
// from. Closes are date-only, so an observation any time on day D can use D's
// close.
func closeAsOf(sorted []domain.IndexClose, at time.Time) (level float64, on time.Time, found bool) {
	for _, c := range sorted {
		if c.Date.After(at) {
			break
		}
		level, on, found = c.Close, c.Date, true
	}
	return level, on, found
}

// CurrentDrawdownPct is how far below its peak the portfolio is right now,
// over all completed history. This is what a drawdown alert wants: the max is
// monotonic, so a rule keyed on it fires forever once it has fired once.
func (s *PerformanceService) CurrentDrawdownPct(ctx context.Context, userID, portfolioID string) (float64, error) {
	perf, err := s.series(ctx, userID, portfolioID, 0)
	if err != nil {
		return 0, err
	}
	if len(perf.Points) == 0 {
		return 0, nil
	}
	return perf.Points[len(perf.Points)-1].DrawdownPct, nil
}

// MaxDrawdownPct is the worst drawdown over ALL completed history (reports).
func (s *PerformanceService) MaxDrawdownPct(ctx context.Context, userID, portfolioID string) (float64, error) {
	perf, err := s.series(ctx, userID, portfolioID, 0)
	if err != nil {
		return 0, err
	}
	return perf.MaxDrawdownPct, nil
}

// computePerformance builds the value series and a time-weighted return.
//
// A snapshot's Amount is what the user typed in: the position's market value at
// that moment, copied from their brokerage app. So the amount series already
// contains price moves — and topping a position up looks exactly like it going
// up. Measuring return as value[i]/value[0] therefore books every deposit as a
// gain and every withdrawal as a loss.
//
// Time-weighted return removes that: for each step, the net contribution is
// estimated from the change in implied shares (Amount/price) valued at the
// current price, subtracted from the period's ending value, and the resulting
// period returns are chained. A deposit then moves Value without moving the
// return. Drawdown is measured on the chained return index for the same reason.
//
// When a holding has no usable price its whole amount change is treated as a
// contribution: unattributable movement must not become return.
func computePerformance(snaps []repository.HoldingsSnapshot) Performance {
	if len(snaps) == 0 {
		return Performance{Points: []PerfPoint{}, MonthlyReturns: []MonthlyReturn{}}
	}

	type position struct {
		amount float64
		price  float64
		priced bool
		name   string
	}

	suspects := []SuspectSplit{}
	points := make([]PerfPoint, 0, len(snaps))
	prev := map[string]position{}
	prevValue := 0.0
	index := 1.0     // chained return index, starts at 1
	peakIndex := 1.0 // for drawdown, on the index rather than the value
	maxDD := 0.0

	for i, snap := range snaps {
		value := 0.0
		cashFlow := 0.0
		current := map[string]position{}

		for _, h := range snap.Holdings {
			value += h.Amount
			price, ok := domain.QuotePrice(h.Quote)
			pos := position{amount: h.Amount, price: price, priced: ok && price > 0, name: h.Quote.Name}
			current[h.Code] = pos

			before := prev[h.Code]
			switch {
			case pos.priced && before.priced:
				// Both priced: the share delta is the contribution.
				cashFlow += (pos.amount/pos.price - before.amount/before.price) * pos.price
				if s, found := suspectSplit(snap.StartedAt, h.Code, pos.name,
					before.amount, before.price, pos.amount, pos.price); found {
					suspects = append(suspects, s)
				}
			case pos.priced && before.amount == 0:
				// A position that wasn't there before is entirely a purchase.
				cashFlow += pos.amount
			default:
				// No usable price on one side: cannot attribute the change to a
				// price move, so treat all of it as a contribution.
				cashFlow += pos.amount - before.amount
			}
		}

		// Positions that disappeared were sold at their last known value.
		for code, before := range prev {
			if _, still := current[code]; !still {
				cashFlow -= before.amount
			}
		}

		if i > 0 && prevValue > 0 {
			periodReturn := (value-cashFlow)/prevValue - 1
			index *= 1 + periodReturn
		}

		if index > peakIndex {
			peakIndex = index
		}
		drawdown := 0.0
		if peakIndex > 0 {
			drawdown = (peakIndex - index) / peakIndex * 100
		}
		if drawdown > maxDD {
			maxDD = drawdown
		}

		points = append(points, PerfPoint{
			T:                   snap.StartedAt,
			Value:               value,
			CumulativeReturnPct: (index - 1) * 100,
			DrawdownPct:         drawdown,
		})

		prev = current
		prevValue = value
	}

	start := points[0].Value
	end := points[len(points)-1].Value

	// The headline figure is the chained return, not end/start — those differ by
	// exactly the contributions.
	cumRet := points[len(points)-1].CumulativeReturnPct
	return Performance{
		Points:              points,
		CumulativeReturnPct: cumRet,
		MaxDrawdownPct:      maxDD,
		StartValue:          start,
		EndValue:            end,
		Count:               len(points),
		MonthlyReturns:      monthlyReturns(points),
		SuspectSplits:       suspects,
	}
}

// suspectSplit reports whether one position's move between two observations has the
// shape this engine attributes wrongly: implied shares a long way off, value where
// it was. See SuspectSplit for why this is reported rather than corrected.
func suspectSplit(
	at time.Time, code, name string, beforeAmount, beforePrice, afterAmount, afterPrice float64,
) (SuspectSplit, bool) {
	if beforeAmount <= 0 || afterAmount <= 0 || beforePrice <= 0 || afterPrice <= 0 {
		return SuspectSplit{}, false
	}
	sharesBefore, sharesAfter := beforeAmount/beforePrice, afterAmount/afterPrice
	ratio := sharesAfter / sharesBefore
	if ratio < suspectSplitShareRatio && ratio > 1/suspectSplitShareRatio {
		return SuspectSplit{}, false
	}
	// Measured against the larger side, so a position that shrank is judged on the
	// same footing as one that grew.
	larger := math.Max(beforeAmount, afterAmount)
	if math.Abs(afterAmount-beforeAmount)/larger*100 > suspectSplitValueTolerancePct {
		// The money moved too, so this is a purchase or a sale — the attribution is
		// right and there is nothing to warn about.
		return SuspectSplit{}, false
	}

	label := code
	if name != "" {
		label = name + "（" + code + "）"
	}
	what := "份额拆分"
	if ratio < 1 {
		what = "份额折算/合并"
	}
	return SuspectSplit{
		Date:  at.In(marketLocation()).Format("2006-01-02"),
		Code:  code,
		Name:  name,
		Ratio: math.Round(ratio*1000) / 1000,
		Note: fmt.Sprintf(
			"%s 这天 %s 的份额变成了原来的 %.3g 倍，而金额几乎没动——这是%s的样子。"+
				"本引擎会把多出来的份额当成加仓、把变化的价格当成收益，所以这段区间的收益率很可能是错的。",
			at.In(marketLocation()).Format("2006-01-02"), label, ratio, what),
	}, true
}

// monthlyReturns splits the chained return index by Shanghai calendar month. Each
// month's figure is the index at its last observation over the index at the
// previous month's last observation, so a month with no observations does not
// reset the baseline — the next month measures across the gap. Because it reads
// the chained index, contributions and withdrawals stay out of it.
func monthlyReturns(points []PerfPoint) []MonthlyReturn {
	out := make([]MonthlyReturn, 0, 12)
	if len(points) == 0 {
		return out
	}
	loc := marketLocation()
	base := 1.0    // index at the previous month's last observation
	current := 1.0 // index at the latest observation seen
	month := ""
	for _, p := range points {
		key := p.T.In(loc).Format("2006-01")
		index := 1 + p.CumulativeReturnPct/100
		if key != month {
			if month != "" {
				base = current
			}
			out = append(out, MonthlyReturn{Month: key})
			month = key
		}
		current = index
		if base > 0 {
			out[len(out)-1].ReturnPct = (index/base - 1) * 100
		}
	}
	return out
}
