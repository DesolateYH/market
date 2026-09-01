//go:build live

package marketdata

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

// One-off smoke against the real endpoint, following the convention of the other
// live tests here: go test -tags live -run TestLiveIndexPosition ./internal/infrastructure/marketdata/
//
// It exists because the market-position block in the prompts and the excess
// column on both scorecards are built from this one series, and a change in the
// upstream's shape would leave both silently absent rather than failing.
func TestLiveIndexPosition(t *testing.T) {
	p := NewIndexHistoryProvider(IndexHistoryArgs{Timeout: 20 * time.Second})
	closes, err := p.DailyCloses(context.Background(), domain.DefaultBenchmarkCode, 250)
	if err != nil {
		t.Fatalf("DailyCloses: %v", err)
	}
	pos, ok := domain.BuildIndexPosition(domain.DefaultBenchmarkCode, "沪深300", closes)
	if !ok {
		t.Fatalf("%d 根 bar 不足以给出大盘位置", len(closes))
	}
	t.Logf("as_of=%s close=%.2f window=%d bars", pos.Date, pos.Close, pos.WindowBars)
	t.Logf("近1月=%v 近3月=%v 近1年=%v", deref(pos.Return1M), deref(pos.Return3M), deref(pos.Return1Y))
	t.Logf("距高点=%.2f%% 分位=%.2f%%", pos.DrawdownPct, pos.PercentilePct)

	// The two ends of a real settlement window, read the way the scorecard reads
	// them: by date, not by bar count.
	from := closes[len(closes)-21].Date.Format("2006-01-02")
	to := closes[len(closes)-1].Date.Format("2006-01-02")
	market, ok := domain.IndexReturnBetween(closes, from, to)
	if !ok {
		t.Fatalf("取不到 %s → %s 的区间涨跌", from, to)
	}
	t.Logf("%s → %s 大盘 %+.2f%%", from, to, market)
}

func deref(v *float64) any {
	if v == nil {
		return "未知"
	}
	return *v
}
