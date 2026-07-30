package application

import (
	"context"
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

type PerformanceService struct {
	src   PerformanceSnapshotSource
	bench BenchmarkHistorySource
}

// NewPerformanceService takes a nil bench when index comparison is unavailable.
func NewPerformanceService(src PerformanceSnapshotSource, bench BenchmarkHistorySource) *PerformanceService {
	return &PerformanceService{src: src, bench: bench}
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

// Performance is the full series + summary stats.
type Performance struct {
	Points              []PerfPoint `json:"points"`
	CumulativeReturnPct float64     `json:"cumulative_return_pct"`
	MaxDrawdownPct      float64     `json:"max_drawdown_pct"`
	StartValue          float64     `json:"start_value"`
	EndValue            float64     `json:"end_value"`
	Count               int         `json:"count"`
	// Benchmark is absent when none was asked for, the code is unknown, there is
	// nothing to compare, or the fetch failed — BenchmarkError explains the last.
	Benchmark      *BenchmarkSeries `json:"benchmark,omitempty"`
	BenchmarkError string           `json:"benchmark_error,omitempty"`
}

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
	since := rangeToSince(rng, time.Now())
	snaps, err := s.src.ListCompletedHoldings(ctx, userID, portfolioID, since)
	if err != nil {
		return Performance{}, err
	}
	perf := computePerformance(snaps)
	s.attachBenchmark(ctx, &perf, benchmarkCode)
	return perf, nil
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

	points, cumulative, from, ok := alignBenchmark(perf.Points, closes)
	if !ok {
		perf.BenchmarkError = "指数行情没有覆盖该区间，暂时无法对比"
		return
	}
	perf.Benchmark = &BenchmarkSeries{
		Code:                benchmark.Code,
		Name:                benchmark.Name,
		Points:              points,
		CumulativeReturnPct: cumulative,
		ExcessReturnPct:     portfolioReturnSince(perf.Points, from) - cumulative,
	}
}

// portfolioReturnSince re-bases the portfolio's chained return on point `from`,
// so it covers the same window as a benchmark whose history starts late.
// Comparing a portfolio's full-history return against a shorter index window
// would credit the difference in windows as outperformance.
func portfolioReturnSince(points []PerfPoint, from int) float64 {
	last := points[len(points)-1].CumulativeReturnPct
	if from <= 0 {
		return last
	}
	base := 1 + points[from].CumulativeReturnPct/100
	if base <= 0 {
		return last
	}
	return ((1+last/100)/base - 1) * 100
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

// alignBenchmark reads the index at each of the portfolio's observation times,
// taking the last close on or before that moment — an observation on a Sunday
// compares against Friday. The series is normalized to 0% at the first
// observation that has a close, whose position is returned as `from` so the
// portfolio can be re-based on the same point. Returns false when no observation
// has a close to stand on.
func alignBenchmark(points []PerfPoint, closes []domain.IndexClose) (series []BenchPoint, cumulative float64, from int, ok bool) {
	sorted := make([]domain.IndexClose, len(closes))
	copy(sorted, closes)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Date.Before(sorted[j].Date) })

	base := 0.0
	from = -1
	out := make([]BenchPoint, 0, len(points))
	last := 0.0
	for i, p := range points {
		level, found := closeAsOf(sorted, p.T)
		if !found || level <= 0 {
			out = append(out, BenchPoint{T: p.T})
			continue
		}
		if base == 0 {
			base, from = level, i
		}
		ret := (level/base - 1) * 100
		last = ret
		out = append(out, BenchPoint{T: p.T, ReturnPct: &ret})
	}
	if from < 0 {
		return nil, 0, 0, false
	}
	return out, last, from, true
}

// closeAsOf finds the last close dated on or before at. Closes are date-only, so
// an observation any time on day D can use D's close.
func closeAsOf(sorted []domain.IndexClose, at time.Time) (float64, bool) {
	level, found := 0.0, false
	for _, c := range sorted {
		if c.Date.After(at) {
			break
		}
		level, found = c.Close, true
	}
	return level, found
}

// CurrentDrawdownPct is how far below its peak the portfolio is right now,
// over all completed history. This is what a drawdown alert wants: the max is
// monotonic, so a rule keyed on it fires forever once it has fired once.
func (s *PerformanceService) CurrentDrawdownPct(ctx context.Context, userID, portfolioID string) (float64, error) {
	snaps, err := s.src.ListCompletedHoldings(ctx, userID, portfolioID, 0)
	if err != nil {
		return 0, err
	}
	points := computePerformance(snaps).Points
	if len(points) == 0 {
		return 0, nil
	}
	return points[len(points)-1].DrawdownPct, nil
}

// MaxDrawdownPct is the worst drawdown over ALL completed history (reports).
func (s *PerformanceService) MaxDrawdownPct(ctx context.Context, userID, portfolioID string) (float64, error) {
	snaps, err := s.src.ListCompletedHoldings(ctx, userID, portfolioID, 0)
	if err != nil {
		return 0, err
	}
	return computePerformance(snaps).MaxDrawdownPct, nil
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
		return Performance{Points: []PerfPoint{}}
	}

	type position struct {
		amount float64
		price  float64
		priced bool
	}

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
			pos := position{amount: h.Amount, price: price, priced: ok && price > 0}
			current[h.Code] = pos

			before := prev[h.Code]
			switch {
			case pos.priced && before.priced:
				// Both priced: the share delta is the contribution.
				cashFlow += (pos.amount/pos.price - before.amount/before.price) * pos.price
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
	}
}
