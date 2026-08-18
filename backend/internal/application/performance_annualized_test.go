package application

import (
	"context"
	"math"
	"testing"
	"time"

	"market-backend/internal/infrastructure/repository"
)

// dailySeries builds one snapshot per calendar day from a list of values, so a
// test can state a whole window of history in one line.
func dailySeries(start time.Time, values ...float64) []repository.PortfolioSnapshot {
	rows := make([]repository.PortfolioSnapshot, 0, len(values))
	for i, value := range values {
		rows = append(rows, dailyRow(start.AddDate(0, 0, i), value, value))
	}
	return rows
}

func perfOfDaily(t *testing.T, rows []repository.PortfolioSnapshot) Performance {
	t.Helper()
	svc := NewPerformanceService(&fakePerfSource{}, nil).WithDailyValues(&fakeDailyValues{rows: rows})
	perf, err := svc.Series(context.Background(), testUserID, "p1", "all", "")
	if err != nil {
		t.Fatalf("Series: %v", err)
	}
	return perf
}

// "+8% 累计" says nothing until the reader knows over how long. Every other
// figure on the page was a rate or a bound; the headline was not.
func TestPerformanceStatesTheReturnAsAYearlyRate(t *testing.T) {
	// 100 → 110 over 365 days is exactly +10% a year.
	values := make([]float64, 366)
	for i := range values {
		values[i] = 100 + 10*float64(i)/365
	}
	perf := perfOfDaily(t, dailySeries(day(2025, 1, 1), values...))

	if perf.AnnualizedReturnPct == nil {
		t.Fatalf("annualized return missing; note=%q", perf.AnnualizedReturnNote)
	}
	if math.Abs(*perf.AnnualizedReturnPct-10) > 0.5 {
		t.Fatalf("annualized = %.2f%%, want about 10%%", *perf.AnnualizedReturnPct)
	}
}

// Annualizing a five-day 2% move gives +330%. The figure is withheld with a
// reason rather than published as a number nobody should act on.
func TestPerformanceWithholdsTheYearlyRateOverAShortWindow(t *testing.T) {
	perf := perfOfDaily(t, dailySeries(day(2026, 3, 2), 100, 101, 102))

	if perf.AnnualizedReturnPct != nil {
		t.Fatalf("annualized = %.2f%% over three days", *perf.AnnualizedReturnPct)
	}
	if perf.AnnualizedReturnNote == "" {
		t.Fatal("a withheld figure has to say why")
	}
}

// A portfolio that lost more than everything would annualize to a complex
// number. It cannot happen from prices alone, but the guard is cheaper than the
// NaN it prevents from reaching the page.
func TestPerformanceWithholdsTheYearlyRateWhenEverythingWasLost(t *testing.T) {
	values := make([]float64, 200)
	for i := range values {
		values[i] = 100 - 100*float64(i)/199
	}
	perf := perfOfDaily(t, dailySeries(day(2025, 1, 1), values...))

	if perf.AnnualizedReturnPct != nil && math.IsNaN(*perf.AnnualizedReturnPct) {
		t.Fatalf("annualized = NaN reached the payload")
	}
}

// Volatility is what turns "+10% a year" into something comparable: the same
// return earned smoothly and earned through a 40% swing are different products.
func TestPerformanceGivesTheAnnualizedVolatility(t *testing.T) {
	// Alternating ±1% daily. Sample stddev of the period returns times sqrt(252)
	// lands near 16%.
	values := make([]float64, 60)
	values[0] = 100
	for i := 1; i < len(values); i++ {
		if i%2 == 1 {
			values[i] = values[i-1] * 1.01
		} else {
			values[i] = values[i-1] * 0.99
		}
	}
	perf := perfOfDaily(t, dailySeries(day(2026, 1, 1), values...))

	if perf.AnnualizedVolatilityPct == nil {
		t.Fatalf("volatility missing; note=%q", perf.VolatilityNote)
	}
	if *perf.AnnualizedVolatilityPct < 10 || *perf.AnnualizedVolatilityPct > 25 {
		t.Fatalf("volatility = %.2f%%, want roughly 16%%", *perf.AnnualizedVolatilityPct)
	}
}

// Analysis runs happen whenever someone clicks Analyze — twice in an hour, then
// not for a month. Scaling that spacing by sqrt(252) would invent a number.
func TestPerformanceWithholdsVolatilityForTheAnalysisRunSeries(t *testing.T) {
	snaps := make([]repository.HoldingsSnapshot, 0, 40)
	for i := 0; i < 40; i++ {
		snaps = append(snaps, daySnap(day(2026, 1, 1).AddDate(0, 0, i*3), 100+float64(i), 100+float64(i)))
	}
	svc := NewPerformanceService(&fakePerfSource{snaps: snaps}, nil)
	perf, err := svc.Series(context.Background(), testUserID, "p1", "all", "")
	if err != nil {
		t.Fatalf("Series: %v", err)
	}

	if perf.Source != PerfSourceAnalysis {
		t.Fatalf("source = %q, want the analysis-run series", perf.Source)
	}
	if perf.AnnualizedVolatilityPct != nil {
		t.Fatalf("volatility = %.2f%% off irregularly spaced observations", *perf.AnnualizedVolatilityPct)
	}
	if perf.VolatilityNote == "" {
		t.Fatal("a withheld figure has to say why")
	}
	// The yearly rate needs only the two endpoints and the span, so it survives.
	if perf.AnnualizedReturnPct == nil {
		t.Fatalf("annualized return should still be available: %q", perf.AnnualizedReturnNote)
	}
}

// Under a month of daily observations, the standard deviation is noise.
func TestPerformanceWithholdsVolatilityWithTooFewObservations(t *testing.T) {
	perf := perfOfDaily(t, dailySeries(day(2026, 1, 1), 100, 101, 99, 102, 100))

	if perf.AnnualizedVolatilityPct != nil {
		t.Fatalf("volatility = %.2f%% off five observations", *perf.AnnualizedVolatilityPct)
	}
}
