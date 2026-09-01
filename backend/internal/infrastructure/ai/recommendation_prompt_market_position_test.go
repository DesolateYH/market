package ai

import (
	"strings"
	"testing"

	"market-backend/internal/domain"
)

func marketPositionInput() domain.RecommendationInput {
	r1m, r3m, r1y := -3.4, 8.1, 21.7
	return domain.RecommendationInput{MarketContext: &domain.MarketContext{
		AsOf: "2026-08-31",
		Index: &domain.IndexPosition{
			Symbol: "sh000300", Name: "沪深300", Date: "2026-08-31", Close: 4218.55,
			Return1M: &r1m, Return3M: &r3m, Return1Y: &r1y,
			DrawdownPct: -4.2, PercentilePct: 92.5, WindowBars: 250,
		},
	}}
}

/*
The market's own position reaches the prompt.

The rebalance has always demanded a position judgement per fund while being told
to read the market off market_context, which held nothing but the day's sector
flows. Those say where money went today; they cannot say whether it went there at
a one-year high or deep into a drawdown, and the same fund-level evidence calls
for different weights in those two rooms.
*/
func TestRecommendationTargetsPromptCarriesTheMarketPosition(t *testing.T) {
	prompt := buildRecommendationTargetsPrompt(marketPositionInput())

	if !strings.Contains(prompt, `"index"`) {
		t.Fatalf("大盘位置没有进入输入载荷:\n%s", prompt)
	}
	for _, want := range []string{"4218.55", "92.5", "-4.2", "250"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("载荷缺少 %q（收盘/分位/回撤/窗口都要在）:\n%s", want, prompt)
		}
	}
	// The window travels with the drawdown: 距高点 -4.2% is meaningless without
	// knowing which high it is measured from.
	if !strings.Contains(prompt, "window_bars") {
		t.Fatalf("回撤与分位的分母没有一起送:\n%s", prompt)
	}
}

// What the block may and may not do is fenced off in the same terms as the track
// record: it scales the weight the evidence earns, it is not a forecast of the
// index and not a reason to go to cash.
func TestRecommendationTargetsPromptFencesOffWhatTheMarketPositionMayDo(t *testing.T) {
	prompt := buildRecommendationTargetsPrompt(marketPositionInput())

	for _, want := range []string{
		"不得据此预测指数点位",
		"不得因为大盘位置高就整体清仓",
		"market_context.index 缺失",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("提示词缺少约束 %q:\n%s", want, prompt)
		}
	}
}

// Absent stays absent. A missing block must not be described as a flat market —
// the prompt has to say the signal was not obtained.
func TestRecommendationTargetsPromptOmitsTheIndexWhenThereIsNone(t *testing.T) {
	prompt := buildRecommendationTargetsPrompt(domain.RecommendationInput{
		MarketContext: &domain.MarketContext{AsOf: "2026-08-31"},
	})
	if strings.Contains(prompt, `"index"`) {
		t.Fatalf("没有大盘数据时不该出现 index 字段:\n%s", prompt)
	}
}

/*
The excess reaches the prompt with what it is for.

Accuracy on its own cannot tell a good call from a good quarter — in a rising
market every 加仓 settles correct — so a record calibrated on the hit rate alone
teaches the model confidence the market earned. The excess is the correction, and
it has to arrive fenced the same way the rest of the record is: it scales
confidence, it is not a reason to add or to go to cash.
*/
func TestRecommendationTargetsPromptExplainsTheExcessReturn(t *testing.T) {
	accuracy, excess := 62.5, -3.1
	prompt := buildRecommendationTargetsPrompt(domain.RecommendationInput{
		TrackRecord: &domain.RebalanceTrackRecord{
			WindowDays: 180, HorizonDays: 20, ScoredCount: 17, CorrectCount: 11, WrongCount: 6,
			AccuracyPct: &accuracy, AvgExcessReturnPct: &excess,
			Note: "准确率分母为 17 个已分出对错的方向性目标",
		},
	})
	if !strings.Contains(prompt, `"avg_excess_return_pct"`) {
		t.Fatalf("超额没有进入输入载荷:\n%s", prompt)
	}
	if !strings.Contains(prompt, "-3.1") {
		t.Fatalf("超额数值没有进入载荷:\n%s", prompt)
	}
	for _, want := range []string{
		"分不清「判断好」和「行情好」",
		"它为正也不构成整体加仓的理由",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("提示词缺少约束 %q", want)
		}
	}
}
