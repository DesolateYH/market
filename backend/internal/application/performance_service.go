package application

import (
	"context"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

// PerformanceSnapshotSource yields a portfolio's completed-run holdings over time.
type PerformanceSnapshotSource interface {
	ListCompletedHoldings(ctx context.Context, userID, portfolioID string, sinceUnix int64) ([]repository.HoldingsSnapshot, error)
}

type PerformanceService struct {
	src PerformanceSnapshotSource
}

func NewPerformanceService(src PerformanceSnapshotSource) *PerformanceService {
	return &PerformanceService{src: src}
}

// PerfPoint is one point on the performance series.
type PerfPoint struct {
	T                   time.Time `json:"t"`
	Value               float64   `json:"value"`
	CumulativeReturnPct float64   `json:"cumulative_return_pct"`
	DrawdownPct         float64   `json:"drawdown_pct"`
}

// Performance is the full series + summary stats.
type Performance struct {
	Points              []PerfPoint `json:"points"`
	CumulativeReturnPct float64     `json:"cumulative_return_pct"`
	MaxDrawdownPct      float64     `json:"max_drawdown_pct"`
	StartValue          float64     `json:"start_value"`
	EndValue            float64     `json:"end_value"`
	Count               int         `json:"count"`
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

func (s *PerformanceService) Series(ctx context.Context, userID, portfolioID, rng string) (Performance, error) {
	since := rangeToSince(rng, time.Now())
	snaps, err := s.src.ListCompletedHoldings(ctx, userID, portfolioID, since)
	if err != nil {
		return Performance{}, err
	}
	return computePerformance(snaps), nil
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
