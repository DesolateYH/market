package domain

import (
	"math"
	"testing"
	"time"
)

func TestAssetQuoteTodayChangePct(t *testing.T) {
	now := time.Date(2026, 7, 28, 15, 0, 0, 0, time.Local)

	for _, tc := range []struct {
		name  string
		quote AssetQuote
		want  float64
		ok    bool
	}{
		{"fund intraday estimate wins", AssetQuote{EstimateGrowth: "-3.42", PctChg: 9, Date: "2026-07-28"}, -3.42, true},
		{"estimate with a percent sign", AssetQuote{EstimateGrowth: "1.5%"}, 1.5, true},
		{"live price against the previous close", AssetQuote{Price: 110, Close: 100}, 10, true},
		{"published pct_chg dated today", AssetQuote{PctChg: -4.1, TradeDate: "20260728"}, -4.1, true},
		{"published pct_chg from another day is not today's move", AssetQuote{PctChg: -4.1, TradeDate: "20260724"}, 0, false},
		{"no usable field", AssetQuote{}, 0, false},
		{"unparseable estimate falls through", AssetQuote{EstimateGrowth: "--"}, 0, false},
		{"non-finite price is ignored", AssetQuote{Price: math.Inf(1), Close: 100}, 0, false},
		{"zero previous close is ignored", AssetQuote{Price: 110, Close: 0}, 0, false},
	} {
		got, ok := tc.quote.TodayChangePct(now)
		if ok != tc.ok || (ok && math.Abs(got-tc.want) > 1e-9) {
			t.Errorf("%s: got (%v, %v), want (%v, %v)", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}
