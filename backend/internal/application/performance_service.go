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

// MaxDrawdownPct computes drawdown over ALL completed history (used by alerts).
func (s *PerformanceService) MaxDrawdownPct(ctx context.Context, userID, portfolioID string) (float64, error) {
	snaps, err := s.src.ListCompletedHoldings(ctx, userID, portfolioID, 0)
	if err != nil {
		return 0, err
	}
	return computePerformance(snaps).MaxDrawdownPct, nil
}

// computePerformance applies the notional-shares-at-first-observed-price model.
func computePerformance(snaps []repository.HoldingsSnapshot) Performance {
	if len(snaps) == 0 {
		return Performance{Points: []PerfPoint{}}
	}
	base := map[string]float64{} // code -> first observed price
	points := make([]PerfPoint, 0, len(snaps))
	var peak float64
	var maxDD float64

	for _, snap := range snaps {
		var value float64
		for _, h := range snap.Holdings {
			price, ok := domain.QuotePrice(h.Quote)
			if !ok {
				value += h.Amount // no price -> contribute cost basis (ratio 1)
				continue
			}
			if _, seen := base[h.Code]; !seen {
				base[h.Code] = price
			}
			b := base[h.Code]
			if b == 0 {
				value += h.Amount
				continue
			}
			value += h.Amount * (price / b)
		}
		points = append(points, PerfPoint{T: snap.StartedAt, Value: value})
		if value > peak {
			peak = value
		}
		if peak > 0 {
			dd := (peak - value) / peak * 100
			if dd > maxDD {
				maxDD = dd
			}
		}
	}

	start := points[0].Value
	end := points[len(points)-1].Value
	var runningPeak float64
	for i := range points {
		if start != 0 {
			points[i].CumulativeReturnPct = (points[i].Value/start - 1) * 100
		}
		// per-point drawdown vs the running peak up to that point (single pass)
		if points[i].Value > runningPeak {
			runningPeak = points[i].Value
		}
		if runningPeak > 0 {
			points[i].DrawdownPct = (runningPeak - points[i].Value) / runningPeak * 100
		}
	}

	cumRet := 0.0
	if start != 0 {
		cumRet = (end/start - 1) * 100
	}
	return Performance{
		Points:              points,
		CumulativeReturnPct: cumRet,
		MaxDrawdownPct:      maxDD,
		StartValue:          start,
		EndValue:            end,
		Count:               len(points),
	}
}
