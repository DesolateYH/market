package marketdata

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

// pingzhongdataWithBars builds a minimal pingzhongdata body carrying n daily
// bars in both series EastMoney publishes: Data_netWorthTrend (单位净值) and
// Data_ACWorthTrend (累计净值). n is deliberately allowed to exceed
// netValueTrendWindow so a test can tell "the whole history" apart from "the
// 30-point prompt window".
func pingzhongdataWithBars(n int) string {
	const dayMS = int64(24 * 60 * 60 * 1000)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, chinaTZ).UnixMilli()
	unit := make([]string, 0, n)
	acc := make([]string, 0, n)
	for i := 0; i < n; i++ {
		x := base + int64(i)*dayMS
		unit = append(unit, fmt.Sprintf(`{"x":%d,"y":%.4f,"equityReturn":0,"unitMoney":""}`, x, 1+float64(i)/100))
		acc = append(acc, fmt.Sprintf(`[%d,%.4f]`, x, 2+float64(i)/100))
	}
	return `var fS_name = "测试基金";var fS_code = "161725";` +
		"var Data_netWorthTrend = [" + strings.Join(unit, ",") + "];" +
		"var Data_ACWorthTrend = [" + strings.Join(acc, ",") + "];"
}

func TestParseFundNavHistoryKeepsTheWholeSeries(t *testing.T) {
	series := parseFundNavHistory(pingzhongdataWithBars(45))

	// A backtest over a 30-trading-day horizon needs more than 30 bars: the
	// prompt window's truncation is exactly what made this unusable.
	if len(series) != 45 {
		t.Fatalf("series len = %d, want 45 (the whole published history)", len(series))
	}
	if series[0].Date != "2026-01-01" || series[0].NetValue != 2.0 {
		t.Errorf("first bar = %+v, want 2026-01-01 @ 2.0", series[0])
	}
	last := series[len(series)-1]
	if last.Date != "2026-02-14" || last.NetValue != 2.44 {
		t.Errorf("last bar = %+v, want 2026-02-14 @ 2.44", last)
	}
	for i := 1; i < len(series); i++ {
		if series[i-1].Date >= series[i].Date {
			t.Fatalf("series not oldest-first at %d: %q then %q", i, series[i-1].Date, series[i].Date)
		}
	}
}

// The cumulative series is the only defensible basis for a realized return:
// 单位净值 falls by the distribution on a dividend date, which would be read as
// a loss the holder never took. Falling back to it silently would change what
// the reported number means without saying so, so its absence is an error.
func TestParseFundNavHistoryRefusesToFallBackToUnitNetValue(t *testing.T) {
	body := `var fS_name = "测试基金";var Data_netWorthTrend = [{"x":1767196800000,"y":1.0},{"x":1767283200000,"y":1.1}];`

	if got := parseFundNavHistory(body); len(got) != 0 {
		t.Fatalf("expected no series without Data_ACWorthTrend, got %+v", got)
	}
}

// The 30-point prompt window feeds domain.DrawdownFromRecentHigh and the AI
// prompt. Reading the full history must not widen it: a longer curve in the
// prompt changes what "近 30 个交易日高点" means in every position note.
func TestFundNavHistoryLeavesThePromptWindowAtThirtyPoints(t *testing.T) {
	profile := parseFundDetail(pingzhongdataWithBars(45)).Profile
	if profile == nil {
		t.Fatal("expected a profile")
	}
	if len(profile.NetValueTrend) != netValueTrendWindow {
		t.Fatalf("prompt window len = %d, want %d", len(profile.NetValueTrend), netValueTrendWindow)
	}
	// Still the newest 30, still 单位净值 (1.x), not the cumulative series (2.x).
	last := profile.NetValueTrend[len(profile.NetValueTrend)-1]
	if last.Date != "2026-02-14" || last.NetValue != 1.44 {
		t.Fatalf("prompt window last point = %+v, want 2026-02-14 @ 1.44", last)
	}
	if profile.NetValueTrend[0].Date != "2026-01-16" {
		t.Fatalf("prompt window first point = %+v, want it to start at 2026-01-16", profile.NetValueTrend[0])
	}
}

func TestFundNavHistoryFetchesAndParsesTheUpstreamFeed(t *testing.T) {
	var gotPath string
	p := stubProvider(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(pingzhongdataWithBars(40)))
	})

	series, err := p.FundNavHistory(context.Background(), "161725")
	if err != nil {
		t.Fatalf("FundNavHistory: %v", err)
	}
	if !strings.Contains(gotPath, "161725") {
		t.Errorf("code missing from the request path: %s", gotPath)
	}
	if len(series) != 40 {
		t.Fatalf("series len = %d, want 40", len(series))
	}
}

func TestFundNavHistoryReportsAFundWithNoPublishedCurve(t *testing.T) {
	p := stubProvider(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`var fS_name = "货币基金";`))
	})

	if _, err := p.FundNavHistory(context.Background(), "000198"); err == nil {
		t.Fatal("expected an error for a fund with no cumulative net-value curve")
	}
}

func TestFundNavHistoryRejectsACodeThatIsNotAFund(t *testing.T) {
	p := NewProvider(ProviderArgs{})

	for _, code := range []string{"", "  ", "AAPL", "12345"} {
		if _, err := p.FundNavHistory(context.Background(), code); err == nil {
			t.Errorf("%q: expected an error, got nil", code)
		}
	}
}

// Sanity-pin the shape the parser expects, so a fixture drifting from the real
// feed (verified live: Data_ACWorthTrend is [[epochMillis, nav], ...]) is loud.
func TestParseFundNavHistorySkipsUnusableBars(t *testing.T) {
	body := `var Data_ACWorthTrend = [[1767196800000,1.0],[1767283200000,0],[1767369600000,-1],[1767456000000,1.25]];`

	series := parseFundNavHistory(body)
	if len(series) != 2 {
		t.Fatalf("series = %+v, want the two positive bars only", series)
	}
	if series[1].NetValue != 1.25 {
		t.Fatalf("last bar = %+v, want 1.25", series[1])
	}
	var _ []domain.FundNetValuePoint = series
}
