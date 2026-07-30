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
		// Amount is the position's market value, so it moves with the price
		// (one share throughout). +10%, then -10%: -1% cumulative.
		snap(1000, "AAPL", 100, 100),
		snap(2000, "AAPL", 110, 110),
		snap(3000, "AAPL", 99, 99),
	}}
	svc := NewPerformanceService(src, nil)

	perf, err := svc.Series(context.Background(), testUserID, "p1", "all", "")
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
	svc := NewPerformanceService(&fakePerfSource{}, nil)
	perf, err := svc.Series(context.Background(), testUserID, "p1", "all", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(perf.Points) != 0 || perf.CumulativeReturnPct != 0 || perf.MaxDrawdownPct != 0 {
		t.Fatalf("expected zero performance for empty history, got %+v", perf)
	}
}

func TestPerformance_MultiHoldingWeighted(t *testing.T) {
	// One AAPL share at 100 and three MSFT shares at 100 → value 400. AAPL goes
	// to 120 (+20%), MSFT flat → value 420, i.e. +5% on the book.
	src := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		{StartedAt: time.Unix(1000, 0).UTC(), Holdings: []domain.AnalyzedHolding{
			{Code: "AAPL", Amount: 100, Quote: domain.AssetQuote{Code: "AAPL", Price: 100}},
			{Code: "MSFT", Amount: 300, Quote: domain.AssetQuote{Code: "MSFT", Price: 100}},
		}},
		{StartedAt: time.Unix(2000, 0).UTC(), Holdings: []domain.AnalyzedHolding{
			{Code: "AAPL", Amount: 120, Quote: domain.AssetQuote{Code: "AAPL", Price: 120}},
			{Code: "MSFT", Amount: 300, Quote: domain.AssetQuote{Code: "MSFT", Price: 100}},
		}},
	}}
	svc := NewPerformanceService(src, nil)
	perf, _ := svc.Series(context.Background(), testUserID, "p1", "all", "")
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
	svc := NewPerformanceService(src, nil)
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
	perf, err := NewPerformanceService(src, nil).Series(context.Background(), testUserID, "p1", "all", "")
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

// The snapshot's Amount is what the user typed in — the position's market value
// at that moment, copied from their brokerage app. So the amount series already
// contains price moves, and topping a position up looks exactly like it going
// up. Two consequences of the old model (value += Amount × price/firstPrice):
// the price move got counted twice, and a deposit read as a gain.
//
// Time-weighted return is the standard answer: each period's return is measured
// after removing that period's net contribution, so a deposit moves the value
// without moving the return.
func TestPerformanceIgnoresContributions(t *testing.T) {
	// Price flat at 10 throughout; the user doubles the position.
	snaps := []repository.HoldingsSnapshot{
		snapshotAt(1, holdingAt("110011", 10000, 10)),
		snapshotAt(2, holdingAt("110011", 20000, 10)),
	}

	perf := computePerformance(snaps)

	if len(perf.Points) != 2 {
		t.Fatalf("points = %d", len(perf.Points))
	}
	// The book is worth 20000 now — that part is real.
	if perf.EndValue != 20000 {
		t.Fatalf("end value = %v, want 20000 (the money is there)", perf.EndValue)
	}
	// But nothing was earned.
	if perf.CumulativeReturnPct < -0.001 || perf.CumulativeReturnPct > 0.001 {
		t.Fatalf("cumulative return = %v%%, want ~0 — doubling a position is not a 100%% gain",
			perf.CumulativeReturnPct)
	}
	if perf.MaxDrawdownPct > 0.001 {
		t.Fatalf("max drawdown = %v%%, want 0", perf.MaxDrawdownPct)
	}
}

func TestPerformanceIgnoresWithdrawals(t *testing.T) {
	// Price flat; the user sells half. That is not a 50% loss.
	snaps := []repository.HoldingsSnapshot{
		snapshotAt(1, holdingAt("110011", 10000, 10)),
		snapshotAt(2, holdingAt("110011", 5000, 10)),
	}

	perf := computePerformance(snaps)

	if perf.CumulativeReturnPct < -0.001 || perf.CumulativeReturnPct > 0.001 {
		t.Fatalf("cumulative return = %v%%, want ~0", perf.CumulativeReturnPct)
	}
	if perf.MaxDrawdownPct > 0.001 {
		t.Fatalf("max drawdown = %v%%, want 0 — selling is not a drawdown", perf.MaxDrawdownPct)
	}
}

func TestPerformanceStillReportsARealPriceMove(t *testing.T) {
	// Same shares (1000), price 10 → 11: a genuine +10%.
	snaps := []repository.HoldingsSnapshot{
		snapshotAt(1, holdingAt("110011", 10000, 10)),
		snapshotAt(2, holdingAt("110011", 11000, 11)),
	}

	perf := computePerformance(snaps)

	if perf.CumulativeReturnPct < 9.99 || perf.CumulativeReturnPct > 10.01 {
		t.Fatalf("cumulative return = %v%%, want ~10", perf.CumulativeReturnPct)
	}
}

func TestPerformanceSeparatesAContributionFromAGainInOneStep(t *testing.T) {
	// Price 10 → 11 (+10%) AND the user adds 10000 at the new price.
	// Value: 1000 shares → 11000, plus 10000 bought = 21000.
	snaps := []repository.HoldingsSnapshot{
		snapshotAt(1, holdingAt("110011", 10000, 10)),
		snapshotAt(2, holdingAt("110011", 21000, 11)),
	}

	perf := computePerformance(snaps)

	if perf.CumulativeReturnPct < 9.99 || perf.CumulativeReturnPct > 10.01 {
		t.Fatalf("cumulative return = %v%%, want ~10 (the deposit is not return)",
			perf.CumulativeReturnPct)
	}
	if perf.EndValue != 21000 {
		t.Fatalf("end value = %v, want 21000", perf.EndValue)
	}
}

func TestPerformanceTreatsAnUnpricedChangeAsAContribution(t *testing.T) {
	// No quote at all: the amount change cannot be attributed to a price move,
	// so it must not be booked as return.
	snaps := []repository.HoldingsSnapshot{
		{StartedAt: time.Unix(1, 0), Holdings: []domain.AnalyzedHolding{{Code: "X", Amount: 10000}}},
		{StartedAt: time.Unix(2, 0), Holdings: []domain.AnalyzedHolding{{Code: "X", Amount: 15000}}},
	}

	perf := computePerformance(snaps)

	if perf.CumulativeReturnPct < -0.001 || perf.CumulativeReturnPct > 0.001 {
		t.Fatalf("cumulative return = %v%%, want ~0 for an unpriced change", perf.CumulativeReturnPct)
	}
}

func snapshotAt(unix int64, holdings ...domain.AnalyzedHolding) repository.HoldingsSnapshot {
	return repository.HoldingsSnapshot{StartedAt: time.Unix(unix, 0), Holdings: holdings}
}

func holdingAt(code string, amount, price float64) domain.AnalyzedHolding {
	return domain.AnalyzedHolding{Code: code, Amount: amount, Quote: domain.AssetQuote{Code: code, Price: price}}
}

// A drawdown alert has to ask "how far below the peak am I now", not "what is
// the worst it has ever been". The latter never decreases, so a rule that fires
// once keeps firing every cooldown for the rest of the portfolio's life — even
// after a new high — and an lt-direction rule can never fire again.
func TestCurrentDrawdownRecoversWhileTheMaxDoesNot(t *testing.T) {
	src := &fakePerfSource{snaps: []repository.HoldingsSnapshot{
		snap(1000, "AAPL", 100, 100), // start
		snap(2000, "AAPL", 80, 80),   // -20%: drawdown 20%
		snap(3000, "AAPL", 120, 120), // new high: drawdown back to 0
	}}
	svc := NewPerformanceService(src, nil)
	ctx := context.Background()

	worst, err := svc.MaxDrawdownPct(ctx, testUserID, "p1")
	if err != nil {
		t.Fatalf("MaxDrawdownPct: %v", err)
	}
	if worst < 19.99 || worst > 20.01 {
		t.Fatalf("max drawdown = %v, want ~20 (that did happen)", worst)
	}

	now, err := svc.CurrentDrawdownPct(ctx, testUserID, "p1")
	if err != nil {
		t.Fatalf("CurrentDrawdownPct: %v", err)
	}
	if now > 0.01 {
		t.Fatalf("current drawdown = %v, want ~0 at a new high", now)
	}
}

func TestCurrentDrawdownIsZeroWithoutHistory(t *testing.T) {
	svc := NewPerformanceService(&fakePerfSource{}, nil)
	got, err := svc.CurrentDrawdownPct(context.Background(), testUserID, "p1")
	if err != nil {
		t.Fatalf("CurrentDrawdownPct: %v", err)
	}
	if got != 0 {
		t.Fatalf("got %v, want 0", got)
	}
}
