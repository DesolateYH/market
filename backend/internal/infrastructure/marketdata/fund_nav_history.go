package marketdata

import (
	"context"
	"encoding/json"
	"fmt"

	"market-backend/internal/domain"
)

// fundCodeLength is the length of a CN 场外基金 code; the pingzhongdata feed
// exists for those only.
const fundCodeLength = 6

// FundNavHistory returns a fund's ENTIRE published daily net-value series,
// oldest first.
//
// The points carry 累计净值 (cumulative net value, Data_ACWorthTrend), not the
// 单位净值 that Profile.NetValueTrend holds. That is the whole point of a
// separate method: 单位净值 drops by the distribution on a dividend date, so a
// return computed across one reports a loss the holder never took. The two
// series share their timestamps bar for bar, so a date read off a quote still
// locates the right bar here.
//
// Profile.NetValueTrend stays truncated to netValueTrendWindow points: it feeds
// the AI prompt and domain.DrawdownFromRecentHigh, where widening the window
// would silently change what "近 30 个交易日高点" means.
func (p Provider) FundNavHistory(ctx context.Context, code string) ([]domain.FundNetValuePoint, error) {
	normalized := domain.NormalizeCode(code)
	if len(normalized) != fundCodeLength || !isAllDigits(normalized) {
		return nil, fmt.Errorf("%w: %q 不是场外基金代码（应为 6 位数字）", domain.ErrUnrecognizedCode, code)
	}
	body, err := p.fetchPingzhongdata(ctx, normalized)
	if err != nil {
		return nil, err
	}
	series := parseFundNavHistory(body)
	if len(series) == 0 {
		return nil, fmt.Errorf("基金 %s 没有可用的累计净值历史", normalized)
	}
	return series, nil
}

// parseFundNavHistory reads Data_ACWorthTrend, whose bars are positional pairs
// [epochMillis, nav] rather than the objects Data_netWorthTrend uses (verified
// against the live feed; TestLiveFundNavHistory re-checks it).
//
// Returns nothing when the cumulative series is absent — a money-market fund has
// no meaningful net value at all. Falling back to 单位净值 would keep answering
// while quietly changing what the number means, which is worse than no answer.
func parseFundNavHistory(body string) []domain.FundNetValuePoint {
	raw, ok := extractJSONValue(body, "Data_ACWorthTrend")
	if !ok {
		return nil
	}
	var bars [][]json.Number
	if err := json.Unmarshal([]byte(raw), &bars); err != nil {
		return nil
	}
	out := make([]domain.FundNetValuePoint, 0, len(bars))
	for _, bar := range bars {
		if len(bar) < 2 {
			continue
		}
		millis, err := bar[0].Int64()
		if err != nil {
			continue
		}
		nav, err := bar[1].Float64()
		// A 0 or negative net value is missing data, not a fund worth nothing:
		// dividing by it would fabricate a return.
		if err != nil || nav <= 0 {
			continue
		}
		out = append(out, domain.FundNetValuePoint{Date: formatEpochMillis(millis), NetValue: nav})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
