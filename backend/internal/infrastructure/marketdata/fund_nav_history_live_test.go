//go:build live

package marketdata

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// One-off smoke against the real endpoint, so the parse can be re-validated
// without running in CI:
//
//	go test -tags live -run TestLiveFundNavHistory ./internal/infrastructure/marketdata/
//
// What it pins is the upstream contract the backtest rests on: Data_ACWorthTrend
// exists, carries the fund's WHOLE history (not a recent window), is
// oldest-first, and labels its bars with the same calendar days the quote's
// PDATE uses.
func TestLiveFundNavHistory(t *testing.T) {
	p := NewProvider(ProviderArgs{Timeout: 20 * time.Second})
	const code = "161725" // 招商中证白酒指数(LOF)A — long-lived, distributes dividends

	series, err := p.FundNavHistory(context.Background(), code)
	if err != nil {
		t.Fatalf("FundNavHistory: %v", err)
	}
	t.Logf("bars=%d first=%s@%.4f last=%s@%.4f", len(series),
		series[0].Date, series[0].NetValue,
		series[len(series)-1].Date, series[len(series)-1].NetValue)

	// A 30-trading-day horizon needs far more than the 30-point prompt window.
	if len(series) < 500 {
		t.Fatalf("only %d bars — the feed no longer carries the full history", len(series))
	}
	for i := 1; i < len(series); i++ {
		if series[i-1].Date >= series[i].Date {
			t.Fatalf("not oldest-first at %d: %q then %q", i, series[i-1].Date, series[i].Date)
		}
	}

	// The entry bar is located by the date the quote reported, so the two feeds
	// must agree on the newest published day.
	quote, err := p.Quote(context.Background(), code, "")
	if err != nil {
		t.Fatalf("Quote: %v", err)
	}
	if last := series[len(series)-1]; last.Date != quote.Date {
		t.Errorf("newest bar %q != quote date %q — entry bars would be located one day off", last.Date, quote.Date)
	}
	// The quote's ACCNAV is what gets stored as a pick's entry net value, and it
	// has to be the same basis as this series or the two are not divisible.
	if quote.AccumulatedNetValue == "" {
		t.Error("quote carries no ACCNAV — every pick's entry net value would persist as NULL")
	}
	if last := series[len(series)-1]; fmt.Sprintf("%.4f", last.NetValue) != quote.AccumulatedNetValue {
		t.Errorf("newest bar %.4f != quote ACCNAV %s — the two feeds no longer agree on 累计净值",
			last.NetValue, quote.AccumulatedNetValue)
	}
	t.Logf("quote date=%s nav=%s accnav=%s", quote.Date, quote.NetValue, quote.AccumulatedNetValue)
}
