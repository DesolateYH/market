package application

import (
	"context"
	"math"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

func approxEq(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

type fakePerfSource struct {
	snaps []repository.HoldingsSnapshot
}

func (f *fakePerfSource) ListCompletedHoldings(_ context.Context, _ string, _ string, _ int64) ([]repository.HoldingsSnapshot, error) {
	return f.snaps, nil
}

func snap(tsec int64, code string, amount, price float64) repository.HoldingsSnapshot {
	return repository.HoldingsSnapshot{
		StartedAt: time.Unix(tsec, 0).UTC(),
		Holdings:  []domain.AnalyzedHolding{{Code: code, Amount: amount, Quote: domain.AssetQuote{Code: code, Price: price}}},
	}
}

func TestPerformance_Series(t *testing.T) {
	src := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		snap(1000, "AAPL", 100, 100), // base: value 100
		snap(2000, "AAPL", 100, 110), // +10% -> value 110
		snap(3000, "AAPL", 100, 99),  // -1% from base -> value 99
	}}
	svc := NewPerformanceService(src)

	perf, err := svc.Series(context.Background(), testUserID, "p1", "all")
	if err != nil {
		t.Fatalf("Series: %v", err)
	}
	if len(perf.Points) != 3 {
		t.Fatalf("expected 3 points, got %d", len(perf.Points))
	}
	if !approxEq(perf.Points[0].Value, 100) || !approxEq(perf.Points[1].Value, 110) || !approxEq(perf.Points[2].Value, 99) {
		t.Fatalf("unexpected values: %+v", perf.Points)
	}
	// cumulative return at end = 99/100 - 1 = -1%
	if !approxEq(perf.CumulativeReturnPct, -1.0) {
		t.Fatalf("expected cumret -1%%, got %v", perf.CumulativeReturnPct)
	}
	// peak 110, trough 99 -> drawdown (110-99)/110 = 10%
	if !approxEq(perf.MaxDrawdownPct, (110.0-99.0)/110.0*100) {
		t.Fatalf("expected max drawdown ~10%%, got %v", perf.MaxDrawdownPct)
	}
	if !approxEq(perf.StartValue, 100) || !approxEq(perf.EndValue, 99) {
		t.Fatalf("start/end wrong: %+v", perf)
	}
	// point cumulative return + drawdown populated
	if !approxEq(perf.Points[1].CumulativeReturnPct, 10) {
		t.Fatalf("point1 cumret expected 10%%, got %v", perf.Points[1].CumulativeReturnPct)
	}
}

func TestPerformance_EmptyHistory(t *testing.T) {
	svc := NewPerformanceService(&fakePerfSource{})
	perf, err := svc.Series(context.Background(), testUserID, "p1", "all")
	if err != nil {
		t.Fatal(err)
	}
	if len(perf.Points) != 0 || perf.CumulativeReturnPct != 0 || perf.MaxDrawdownPct != 0 {
		t.Fatalf("expected zero performance for empty history, got %+v", perf)
	}
}

func TestPerformance_MultiHoldingWeighted(t *testing.T) {
	// AAPL 100@100 base, MSFT 300@100 base. Next: AAPL 120(+20%), MSFT 100(flat).
	// value(base)=400; value(t1)= 100*1.2 + 300*1.0 = 120+300 = 420 -> +5%
	src := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		{StartedAt: time.Unix(1000, 0).UTC(), Holdings: []domain.AnalyzedHolding{
			{Code: "AAPL", Amount: 100, Quote: domain.AssetQuote{Code: "AAPL", Price: 100}},
			{Code: "MSFT", Amount: 300, Quote: domain.AssetQuote{Code: "MSFT", Price: 100}},
		}},
		{StartedAt: time.Unix(2000, 0).UTC(), Holdings: []domain.AnalyzedHolding{
			{Code: "AAPL", Amount: 100, Quote: domain.AssetQuote{Code: "AAPL", Price: 120}},
			{Code: "MSFT", Amount: 300, Quote: domain.AssetQuote{Code: "MSFT", Price: 100}},
		}},
	}}
	svc := NewPerformanceService(src)
	perf, _ := svc.Series(context.Background(), testUserID, "p1", "all")
	if !approxEq(perf.Points[0].Value, 400) || !approxEq(perf.Points[1].Value, 420) {
		t.Fatalf("weighted values wrong: %+v", perf.Points)
	}
	if !approxEq(perf.CumulativeReturnPct, 5.0) {
		t.Fatalf("expected +5%%, got %v", perf.CumulativeReturnPct)
	}
}

func TestPerformance_MaxDrawdownPct(t *testing.T) {
	src := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		snap(1000, "AAPL", 100, 100),
		snap(2000, "AAPL", 100, 120), // peak value 120
		snap(3000, "AAPL", 100, 90),  // trough 90 -> dd (120-90)/120 = 25%
	}}
	svc := NewPerformanceService(src)
	dd, err := svc.MaxDrawdownPct(context.Background(), testUserID, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if !approxEq(dd, 25.0) {
		t.Fatalf("expected 25%% drawdown, got %v", dd)
	}
}

func TestRangeToSince(t *testing.T) {
	now := time.Unix(1_000_000, 0).UTC()
	cases := []struct {
		rng  string
		want int64
	}{
		{"7d", now.Add(-7 * 24 * time.Hour).Unix()},
		{"30d", now.Add(-30 * 24 * time.Hour).Unix()},
		{"90d", now.Add(-90 * 24 * time.Hour).Unix()},
		{"all", 0},
		{"", 0},
		{"bogus", 0},
	}
	for _, c := range cases {
		if got := rangeToSince(c.rng, now); got != c.want {
			t.Errorf("rangeToSince(%q) = %d, want %d", c.rng, got, c.want)
		}
	}
}

func TestPerformance_PerPointDrawdown(t *testing.T) {
	src := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		snap(1000, "AAPL", 100, 100), // value 100, running peak 100, dd 0
		snap(2000, "AAPL", 100, 110), // value 110, running peak 110, dd 0
		snap(3000, "AAPL", 100, 99),  // value 99, running peak 110
	}}
	perf, err := NewPerformanceService(src).Series(context.Background(), testUserID, "p1", "all")
	if err != nil {
		t.Fatal(err)
	}
	want := []float64{0, 0, (110.0 - 99.0) / 110.0 * 100}
	for i, w := range want {
		if !approxEq(perf.Points[i].DrawdownPct, w) {
			t.Fatalf("point %d drawdown = %v, want %v", i, perf.Points[i].DrawdownPct, w)
		}
	}
}
