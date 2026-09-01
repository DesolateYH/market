package domain

import (
	"encoding/json"
	"testing"
	"time"
)

// indexSeries builds `n` daily closes ending today, each `factor` times the one
// before, so an expected trailing return is arithmetic rather than a magic
// number.
func indexSeries(n int, start, factor float64) []IndexClose {
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	out := make([]IndexClose, 0, n)
	value := start
	for i := 0; i < n; i++ {
		out = append(out, IndexClose{Date: day.AddDate(0, 0, i), Close: value})
		value *= factor
	}
	return out
}

func TestBuildIndexPositionReportsTheLatestCloseAndItsWindow(t *testing.T) {
	pos, ok := BuildIndexPosition("sh000300", "沪深300", indexSeries(300, 3000, 1.001))
	if !ok {
		t.Fatal("300 bars should be enough to say something")
	}
	if pos.Symbol != "sh000300" || pos.Name != "沪深300" {
		t.Fatalf("index = %+v", pos)
	}
	if pos.WindowBars != 300 {
		t.Fatalf("window = %d bars, want 300 — 距高点 means nothing without it", pos.WindowBars)
	}
	if pos.Return1M == nil || pos.Return3M == nil || pos.Return1Y == nil {
		t.Fatalf("all three trailing returns should be computable over 300 bars: %+v", pos)
	}
	// 1.001^20 - 1 ≈ 2.02%.
	if *pos.Return1M < 2.0 || *pos.Return1M > 2.05 {
		t.Fatalf("近一月 = %v%%, want ≈2.02", *pos.Return1M)
	}
}

// A steadily rising series is at its own high: no drawdown, top percentile. This
// is the state in which "近期涨得好" is least sufficient as a reason to add.
func TestBuildIndexPositionPlacesARisingMarketAtItsHigh(t *testing.T) {
	pos, _ := BuildIndexPosition("sh000300", "沪深300", indexSeries(300, 3000, 1.001))
	if pos.DrawdownPct != 0 {
		t.Fatalf("距高点 = %v%%, want 0 at a new high", pos.DrawdownPct)
	}
	if pos.PercentilePct != 100 {
		t.Fatalf("分位 = %v%%, want 100 at a new high", pos.PercentilePct)
	}
}

/*
Drawdown and percentile disagree in the informative case, so both are reported.

A market that climbed for most of the year and then fell away from the top is
deep in drawdown while still standing above most of the year's closes. Reporting
only the drawdown would read as "cheap"; reporting only the percentile would read
as "extended". Both together is the actual room.
*/
func TestBuildIndexPositionSeparatesDrawdownFromPercentile(t *testing.T) {
	closes := indexSeries(200, 3000, 1.004) // ends near 6600, the window high
	// Then a sharp fall that still leaves it above the early part of the year.
	last := closes[len(closes)-1]
	for i := 1; i <= 20; i++ {
		last = IndexClose{Date: last.Date.AddDate(0, 0, 1), Close: last.Close * 0.99}
		closes = append(closes, last)
	}
	pos, ok := BuildIndexPosition("sh000300", "沪深300", closes)
	if !ok {
		t.Fatal("BuildIndexPosition: not ok")
	}
	// 0.99^20 - 1 ≈ -18.2%.
	if pos.DrawdownPct > -17 || pos.DrawdownPct < -19 {
		t.Fatalf("距高点 = %v%%, want ≈-18", pos.DrawdownPct)
	}
	if pos.PercentilePct < 50 {
		t.Fatalf("分位 = %v%%: an 18%% fall off a year-long climb is still above most of the year", pos.PercentilePct)
	}
}

// Not enough history is not a flat market. A short series has to withhold the
// return rather than compute one over whatever it happens to have.
func TestBuildIndexPositionWithholdsReturnsItCannotReach(t *testing.T) {
	pos, ok := BuildIndexPosition("sh000300", "沪深300", indexSeries(40, 3000, 1.001))
	if !ok {
		t.Fatal("40 bars is enough for a month")
	}
	if pos.Return1M == nil {
		t.Fatal("近一月 should be computable over 40 bars")
	}
	if pos.Return3M != nil || pos.Return1Y != nil {
		t.Fatalf("近三月/近一年 should be absent over 40 bars, got %v / %v", pos.Return3M, pos.Return1Y)
	}
}

// One bar has no return, no drawdown and no percentile. Zeros for all three
// would read as a market that has not moved in a year.
func TestBuildIndexPositionRefusesASeriesTooShortToSayAnything(t *testing.T) {
	for _, closes := range [][]IndexClose{nil, indexSeries(1, 3000, 1.0)} {
		if _, ok := BuildIndexPosition("sh000300", "沪深300", closes); ok {
			t.Fatalf("%d bars should not produce a position", len(closes))
		}
	}
}

// A zero or negative close is missing data, not a crash to nothing. It is
// dropped, and the window it would have joined says so through WindowBars.
func TestBuildIndexPositionDropsUnusableCloses(t *testing.T) {
	closes := indexSeries(60, 3000, 1.001)
	closes[10].Close = 0
	closes[11].Close = -1
	pos, ok := BuildIndexPosition("sh000300", "沪深300", closes)
	if !ok {
		t.Fatal("BuildIndexPosition: not ok")
	}
	if pos.WindowBars != 58 {
		t.Fatalf("window = %d, want 58 — two unusable bars must leave the denominator", pos.WindowBars)
	}
	if pos.Close <= 0 {
		t.Fatalf("close = %v", pos.Close)
	}
}

// The series arrives oldest-first from the provider, but the latest close is the
// whole point of this and must not depend on that holding.
func TestBuildIndexPositionSortsBeforeReadingTheLatest(t *testing.T) {
	closes := indexSeries(60, 3000, 1.001)
	reversed := make([]IndexClose, 0, len(closes))
	for i := len(closes) - 1; i >= 0; i-- {
		reversed = append(reversed, closes[i])
	}
	pos, _ := BuildIndexPosition("sh000300", "沪深300", reversed)
	forward, _ := BuildIndexPosition("sh000300", "沪深300", closes)
	// Compared as JSON because the trailing returns are pointers, and comparing
	// the structs would compare addresses.
	got, _ := json.Marshal(pos)
	want, _ := json.Marshal(forward)
	if string(got) != string(want) {
		t.Fatalf("order changed the answer:\n%s\n%s", got, want)
	}
}
