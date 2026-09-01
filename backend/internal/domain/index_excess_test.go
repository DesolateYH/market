package domain

import (
	"testing"
	"time"
)

// closesOn builds daily closes for the given dates, so the lookup is being tested
// against real calendar strings rather than an offset from an index.
func closesOn(pairs ...any) []IndexClose {
	out := make([]IndexClose, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		day, err := time.Parse("2006-01-02", pairs[i].(string))
		if err != nil {
			panic(err)
		}
		out = append(out, IndexClose{Date: day, Close: pairs[i+1].(float64)})
	}
	return out
}

func TestIndexReturnBetweenMeasuresTheSameTwoDays(t *testing.T) {
	closes := closesOn(
		"2026-07-01", 100.0,
		"2026-07-02", 110.0,
		"2026-07-03", 121.0,
	)
	got, ok := IndexReturnBetween(closes, "2026-07-01", "2026-07-03")
	if !ok || got != 21 {
		t.Fatalf("大盘区间涨跌 = %v (ok=%v), want 21", got, ok)
	}
}

// The fund's bars are the two days in question, and the index may have traded on
// a day the fund did not publish — so each end is the first close on or after the
// day asked for, the same rule EvalBarAfter uses.
func TestIndexReturnBetweenTakesTheFirstCloseOnOrAfterEachEnd(t *testing.T) {
	closes := closesOn(
		"2026-07-01", 100.0,
		"2026-07-06", 110.0,
	)
	got, ok := IndexReturnBetween(closes, "2026-07-01", "2026-07-04")
	if !ok || got != 10 {
		t.Fatalf("区间应落在 07-06 那根 bar 上，得到 %v (ok=%v)", got, ok)
	}
}

/*
A comparison that cannot be made is absent, never zero.

Zero would say the market did nothing over those days, which is a claim — and a
scorecard that filled its gaps with it would drag the average excess toward the
market's own return exactly where the data is thinnest.
*/
func TestIndexReturnBetweenWithholdsWhatItCannotReach(t *testing.T) {
	closes := closesOn("2026-07-01", 100.0, "2026-07-02", 110.0)
	for _, window := range [][2]string{
		{"2026-07-01", "2026-08-01"}, // past the end of the series
		{"2025-01-01", ""},           // no end at all
		{"", "2026-07-02"},           // no start
	} {
		if _, ok := IndexReturnBetween(closes, window[0], window[1]); ok {
			t.Fatalf("%v 不该给出区间涨跌", window)
		}
	}
	if _, ok := IndexReturnBetween(nil, "2026-07-01", "2026-07-02"); ok {
		t.Fatal("没有指数序列时不该给出区间涨跌")
	}
}

/*
The excess reports both halves, not just the difference.

A +2% call in a +6% month and a +2% call in a −6% month have the same return and
nothing else in common. The excess alone hides which one it was; the market
return beside it is what says whether a good number came from a good call or a
good year.
*/
func TestExcessOverReportsTheMarketBesideTheDifference(t *testing.T) {
	closes := closesOn("2026-07-01", 100.0, "2026-07-31", 106.0)
	market, excess, ok := ExcessOver(2, closes, "2026-07-01", "2026-07-31")
	if !ok {
		t.Fatal("ExcessOver: not ok")
	}
	if market != 6 {
		t.Fatalf("大盘 = %v, want 6", market)
	}
	if excess != -4 {
		t.Fatalf("超额 = %v, want -4 — 涨了 2%% 而大盘涨了 6%%，这不是一次好判断", excess)
	}
}

func TestExcessOverIsAbsentWithoutAComparison(t *testing.T) {
	if _, _, ok := ExcessOver(2, nil, "2026-07-01", "2026-07-31"); ok {
		t.Fatal("没有指数序列时不该给出超额")
	}
}
