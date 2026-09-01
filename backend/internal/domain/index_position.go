package domain

import "sort"

/*
IndexPosition is where the broad market is standing right now.

The rebalance prompt has always demanded a position judgement per fund — "近期已
大涨且无持续上行依据的标的不得加仓" — while telling the model to read the market off
market_context, which held nothing but the day's sector money flows. Flows say
where money went today. They cannot say whether the index is at a one-year high
or eighteen percent into a drawdown, and those two rooms call for opposite
answers to the same fund-level evidence.

Everything here comes out of one daily close series, which the benchmark curve on
the performance page already fetches and caches, so the signal costs no new
upstream endpoint.
*/
type IndexPosition struct {
	Symbol string `json:"symbol"`
	Name   string `json:"name"`
	// Date of the latest close, YYYY-MM-DD in the exchange's calendar.
	Date  string  `json:"date"`
	Close float64 `json:"close"`
	// Return1M / Return3M / Return1Y are trailing returns in percent, counted in
	// trading bars rather than calendar dates so a holiday cannot shorten one.
	// Absent when the series is too short — a nil is "not enough history", which
	// is a different statement from a flat market.
	Return1M *float64 `json:"return_1m,omitempty"`
	Return3M *float64 `json:"return_3m,omitempty"`
	Return1Y *float64 `json:"return_1y,omitempty"`
	// DrawdownPct is how far under the window's highest close the latest one sits,
	// as a non-positive percent. 0 means the market is at a window high.
	DrawdownPct float64 `json:"drawdown_pct"`
	// PercentilePct is the share of the window's closes at or below the latest
	// one: 100 at a window high, 0 at a window low. Reported next to the drawdown
	// because the two disagree in the informative case — a market that fell hard
	// and has spent months at the bottom is deep in drawdown and low in
	// percentile, while one that just dipped from a long climb is barely in
	// drawdown and still high in percentile.
	PercentilePct float64 `json:"percentile_pct"`
	// WindowBars is the denominator for the two figures above. Printed because
	// "距高点 -12%" means nothing without knowing which high.
	WindowBars int `json:"window_bars"`
}

// Trailing windows in trading bars: roughly a month, a quarter and a year on the
// Shanghai calendar.
const (
	indexBars1M = 20
	indexBars3M = 60
	indexBars1Y = 240
)

// BuildIndexPosition summarises a daily close series, oldest first. ok is false
// when there is not enough of it to say anything — one bar has no return, no
// drawdown and no percentile, and reporting zeros for all three would read as a
// market that has not moved in a year.
func BuildIndexPosition(symbol, name string, closes []IndexClose) (IndexPosition, bool) {
	usable := make([]IndexClose, 0, len(closes))
	for _, c := range closes {
		if c.Close > 0 {
			usable = append(usable, c)
		}
	}
	if len(usable) < 2 {
		return IndexPosition{}, false
	}
	sort.SliceStable(usable, func(i, j int) bool { return usable[i].Date.Before(usable[j].Date) })

	latest := usable[len(usable)-1]
	pos := IndexPosition{
		Symbol: symbol, Name: name,
		Date: latest.Date.Format("2006-01-02"), Close: round2(latest.Close),
		WindowBars: len(usable),
	}
	pos.Return1M = trailingReturnPct(usable, indexBars1M)
	pos.Return3M = trailingReturnPct(usable, indexBars3M)
	pos.Return1Y = trailingReturnPct(usable, indexBars1Y)

	high := usable[0].Close
	atOrBelow := 0
	for _, c := range usable {
		if c.Close > high {
			high = c.Close
		}
		if c.Close <= latest.Close {
			atOrBelow++
		}
	}
	pos.DrawdownPct = round2((latest.Close/high - 1) * 100)
	pos.PercentilePct = round2(float64(atOrBelow) / float64(len(usable)) * 100)
	return pos, true
}

// trailingReturnPct is the return over the last `bars` bars, or nil when the
// series does not reach that far back. Extrapolating a shorter window would
// answer a question nobody asked with a number that looks like the one they did.
func trailingReturnPct(closes []IndexClose, bars int) *float64 {
	if len(closes) <= bars {
		return nil
	}
	from := closes[len(closes)-1-bars].Close
	to := closes[len(closes)-1].Close
	pct, ok := ReturnPctBetween(from, to)
	if !ok {
		return nil
	}
	return &pct
}

/*
IndexReturnBetween is what the broad market did over the same two trading days a
settlement measured a fund across.

It exists so a hit rate can be read against something. A 加仓 call that returned
+2% in a month the market rose 6% is scored correct today, and so is every other
add in that month — a bull run reads as skill, and the calibration loop then
tells the model its high-confidence adds keep working.

Located by date rather than by bar count, because the fund's own entry and
evaluation bars are the two days in question and the index may have traded on a
day the fund did not publish. ok is false when either end falls outside the
series, which is a missing comparison rather than a zero one — reported as absent
so it can never be read as "the market did nothing".
*/
func IndexReturnBetween(closes []IndexClose, fromDate, toDate string) (float64, bool) {
	if fromDate == "" || toDate == "" {
		return 0, false
	}
	sorted := make([]IndexClose, 0, len(closes))
	for _, c := range closes {
		if c.Close > 0 {
			sorted = append(sorted, c)
		}
	}
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Date.Before(sorted[j].Date) })

	from, ok := closeOnOrAfter(sorted, fromDate)
	if !ok {
		return 0, false
	}
	to, ok := closeOnOrAfter(sorted, toDate)
	if !ok {
		return 0, false
	}
	return ReturnPctBetween(from, to)
}

// closeOnOrAfter is the first close on or after a day, the same rule EvalBarAfter
// uses to locate an entry bar — so the two ends of the comparison are found the
// same way the two ends of the fund's own window were.
func closeOnOrAfter(sorted []IndexClose, day string) (float64, bool) {
	for _, c := range sorted {
		if c.Date.Format("2006-01-02") >= day {
			return c.Close, true
		}
	}
	return 0, false
}

// ExcessOver is the return a settlement earned above the market over the same
// days. Both halves are reported: the excess alone hides whether a good number
// came from a good call or a good year.
func ExcessOver(returnPct float64, closes []IndexClose, fromDate, toDate string) (market, excess float64, ok bool) {
	market, ok = IndexReturnBetween(closes, fromDate, toDate)
	if !ok {
		return 0, 0, false
	}
	return market, round2(returnPct - market), true
}
