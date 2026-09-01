package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

// marketCloses builds a daily close series over the same days the fund fixtures
// use, so the excess is arithmetic rather than a magic number.
func marketCloses(start string, values ...float64) []domain.IndexClose {
	day, _ := time.Parse("2006-01-02", start)
	out := make([]domain.IndexClose, 0, len(values))
	for i, v := range values {
		out = append(out, domain.IndexClose{Date: day.AddDate(0, 0, i), Close: v})
	}
	return out
}

/*
A hit rate that cannot see the market reads a bull run as skill.

Every 加仓 in a rising month is scored correct, and the calibration loop then
tells the model its high-confidence adds keep working. The excess is what
separates the call from the month: it is reported beside the return rather than
in place of it, because the return alone is what the reader actually earned.
*/
func TestRebalanceScorecardMeasuresTheCallAgainstTheMarket(t *testing.T) {
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		// +2% over the two bars the settlement uses.
		"110011": verdictNavSeries("2026-07-02", 1.00, 1.01, 1.02),
	}}
	row := rebalanceRow("110011", 0, 0.20, nil)
	row.RunAt = time.Date(2026, 7, 2, 1, 0, 0, 0, time.UTC)
	service := NewRebalanceScoreService(RebalanceScoreServiceArgs{
		Targets: &stubRebalanceTargets{rows: []repository.RebalanceTargetRow{row}},
		Nav:     nav,
		// +6% over the same two days.
		Index: &fakeIndexCloses{closes: marketCloses("2026-07-02", 100, 103, 106)},
		Now:   fixedNow,
	})

	result, err := service.Scorecard(context.Background(), "u1", RebalanceScorecardArgs{HorizonDays: 2})
	if err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if len(result.Outcomes) != 1 {
		t.Fatalf("应结算出一条：%+v", result.Skipped)
	}
	outcome := result.Outcomes[0]
	if outcome.MarketReturnPct == nil || *outcome.MarketReturnPct != 6 {
		t.Fatalf("同期大盘 = %v, want 6", outcome.MarketReturnPct)
	}
	if outcome.ExcessReturnPct == nil || *outcome.ExcessReturnPct != -4 {
		t.Fatalf("超额 = %v, want -4", outcome.ExcessReturnPct)
	}
	// Still scored correct — the direction was right. That is exactly why the
	// excess has to sit next to it.
	if outcome.Correct == nil || !*outcome.Correct {
		t.Fatalf("方向仍然判对，得到 %v", outcome.Correct)
	}
	if result.Scorecard.AvgExcessReturnPct == nil || *result.Scorecard.AvgExcessReturnPct != -4 {
		t.Fatalf("平均超额 = %v, want -4", result.Scorecard.AvgExcessReturnPct)
	}
	if result.Scorecard.ExcessComparedCount != 1 {
		t.Fatalf("超额分母 = %d, want 1", result.Scorecard.ExcessComparedCount)
	}
}

/*
Without an index the column is absent, and the average has no denominator.

Zero would say every call exactly matched the market. Averaging over the settled
rows instead of over the compared ones would do the same thing more quietly, by
pulling the number toward the market wherever the comparison is missing.
*/
func TestRebalanceScorecardLeavesTheExcessAbsentWithoutAnIndex(t *testing.T) {
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110011": verdictNavSeries("2026-07-02", 1.00, 1.01, 1.02),
	}}
	row := rebalanceRow("110011", 0, 0.20, nil)
	row.RunAt = time.Date(2026, 7, 2, 1, 0, 0, 0, time.UTC)

	for _, index := range []IndexCloseSource{nil, &fakeIndexCloses{err: errors.New("upstream down")}} {
		service := NewRebalanceScoreService(RebalanceScoreServiceArgs{
			Targets: &stubRebalanceTargets{rows: []repository.RebalanceTargetRow{row}},
			Nav:     nav, Index: index, Now: fixedNow,
		})
		result, err := service.Scorecard(context.Background(), "u1", RebalanceScorecardArgs{HorizonDays: 2})
		if err != nil {
			t.Fatalf("Scorecard: %v", err)
		}
		if len(result.Outcomes) != 1 {
			t.Fatalf("没有指数不该妨碍结算：%+v", result.Skipped)
		}
		if result.Outcomes[0].ExcessReturnPct != nil {
			t.Fatalf("取不到指数时超额应缺失，得到 %v", *result.Outcomes[0].ExcessReturnPct)
		}
		if result.Scorecard.AvgExcessReturnPct != nil {
			t.Fatalf("平均超额应缺失，得到 %v", *result.Scorecard.AvgExcessReturnPct)
		}
		if result.Scorecard.ExcessComparedCount != 0 {
			t.Fatalf("超额分母 = %d, want 0", result.Scorecard.ExcessComparedCount)
		}
	}
}

// The judgement scorecard answers the same question and gets the same column.
// The two are read side by side, and only one of them knowing about the market
// would make them look like they disagreed.
func TestVerdictScorecardMeasuresTheCallAgainstTheMarket(t *testing.T) {
	nav := &stubVerdictNav{series: map[string][]domain.FundNetValuePoint{
		"110011": verdictNavSeries("2026-07-02", 1.00, 1.01, 1.02),
	}}
	store := &stubVerdictStore{since: []domain.Verdict{{
		ID: "v1", RunID: "r1", Code: "110011", Name: "Fund", Action: domain.VerdictActionAdd,
		Confidence: 80, HorizonDays: 2, VerdictDate: "2026-07-02",
		CreatedAt: time.Date(2026, 7, 2, 1, 0, 0, 0, time.UTC),
	}}}
	service := NewVerdictService(VerdictServiceArgs{
		Store: store, Nav: nav,
		Index: &fakeIndexCloses{closes: marketCloses("2026-07-02", 100, 103, 106)},
		Now:   fixedNow,
	})

	result, err := service.Scorecard(context.Background(), "u1", 180)
	if err != nil {
		t.Fatalf("Scorecard: %v", err)
	}
	if len(result.Outcomes) != 1 {
		t.Fatalf("应结算出一条：%+v", result.Skipped)
	}
	if got := result.Outcomes[0].ExcessReturnPct; got == nil || *got != -4 {
		t.Fatalf("超额 = %v, want -4", got)
	}
	if result.Scorecard.AvgExcessReturnPct == nil || *result.Scorecard.AvgExcessReturnPct != -4 {
		t.Fatalf("平均超额 = %v, want -4", result.Scorecard.AvgExcessReturnPct)
	}
}

/*
The market-position block keeps its own window whoever warmed the cache.

The scorecard asks the same cache for three years of closes, and the cache hands
back everything it holds once it reaches far enough. Without a trim, 距高点 and
分位 would be measured over three years or one depending on which caller ran
first — a number that changes meaning with the order of unrelated requests.
*/
func TestLoadMarketContextTrimsTheIndexToItsOwnWindow(t *testing.T) {
	index := &fakeIndexCloses{closes: risingIndexCloses(marketPositionBars * 3)}
	mc, _ := loadMarketContext(context.Background(), nil, index)
	if mc == nil || mc.Index == nil {
		t.Fatalf("大盘位置没有产出: %+v", mc)
	}
	if mc.Index.WindowBars != marketPositionBars {
		t.Fatalf("窗口 = %d 根 bar，缓存给多少就用多少了；应裁到 %d", mc.Index.WindowBars, marketPositionBars)
	}
}
