package domain

import "math"

// DrawdownFromRecentHigh reports how far the newest net value sits below the
// window's highest value, in percent (0 means at the high, -10 means 10% below
// it). ok=false when the trend is too short or has no positive values — a
// missing curve must read as "unknown", not "at the high", or every fund whose
// profile failed to load would look like it never pulled back.
func DrawdownFromRecentHigh(trend []FundNetValuePoint) (float64, bool) {
	if len(trend) < 2 {
		return 0, false
	}
	high := 0.0
	for _, point := range trend {
		if point.NetValue > high {
			high = point.NetValue
		}
	}
	last := trend[len(trend)-1].NetValue
	if high <= 0 || last <= 0 {
		return 0, false
	}
	return math.Round((last/high-1)*100*100) / 100, true
}
