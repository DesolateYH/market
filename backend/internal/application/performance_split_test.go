package application

import (
	"strings"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

// KNOWN LIMITATION, pinned deliberately.
//
// The return engine attributes a change in implied shares (Amount/price) to a
// contribution and a change in price to return. A share split moves the price
// without any money moving: shares double, price halves, the position's value is
// unchanged. The engine sees the extra shares as a deposit and reports the
// halved price as a loss.
//
// Fixing it properly needs corporate-action data the app does not have. A
// heuristic ("shares jumped but the amount did not, so assume a split") would
// have to draw a threshold between a split and a genuinely large price move, and
// getting that line wrong silently corrupts real returns. So this test documents
// the behaviour rather than asserting a guess, and the README lists it.
func TestPerformanceMisreadsAShareSplitAsALoss(t *testing.T) {
	// 100 shares at 100 becomes 200 shares at 50: same 10,000 of value.
	snaps := []repository.HoldingsSnapshot{
		{StartedAt: day(2026, 3, 2), Holdings: []domain.AnalyzedHolding{
			{Code: "A", Amount: 10000, Quote: domain.AssetQuote{Code: "A", Price: 100}}}},
		{StartedAt: day(2026, 3, 3), Holdings: []domain.AnalyzedHolding{
			{Code: "A", Amount: 10000, Quote: domain.AssetQuote{Code: "A", Price: 50}}}},
	}
	perf := computePerformance(snaps)

	if !approxEq(perf.CumulativeReturnPct, -50) {
		t.Fatalf("documented behaviour changed: return = %v, was -50. If a split is now "+
			"handled, update this test and the README's known-limitations note.", perf.CumulativeReturnPct)
	}
	// The value series itself is still correct — only the attribution is wrong.
	if perf.StartValue != 10000 || perf.EndValue != 10000 {
		t.Fatalf("the value series should be flat: %v -> %v", perf.StartValue, perf.EndValue)
	}
}

// The safe neighbouring case: when a price cannot be resolved at all, the whole
// amount change is treated as unattributable rather than as return. This is what
// keeps an ordinary quote outage from inventing a gain or a loss.
func TestPerformanceTreatsAMissingPriceAsUnattributable(t *testing.T) {
	snaps := []repository.HoldingsSnapshot{
		{StartedAt: day(2026, 3, 2), Holdings: []domain.AnalyzedHolding{
			{Code: "A", Amount: 10000, Quote: domain.AssetQuote{Code: "A", Price: 100}}}},
		// Same value, no quote this time.
		{StartedAt: day(2026, 3, 3), Holdings: []domain.AnalyzedHolding{
			{Code: "A", Amount: 10000}}},
		{StartedAt: day(2026, 3, 4), Holdings: []domain.AnalyzedHolding{
			{Code: "A", Amount: 10000, Quote: domain.AssetQuote{Code: "A", Price: 100}}}},
	}
	perf := computePerformance(snaps)
	if !approxEq(perf.CumulativeReturnPct, 0) {
		t.Fatalf("a quote outage invented a %v%% return", perf.CumulativeReturnPct)
	}
}

// 不改算法，但那一天要说出来。README 记着这条局限，页面上却什么都没有——一个
// −50% 和一次真的腰斩长得一模一样。
func TestPerformanceFlagsTheDayThatLooksLikeASplit(t *testing.T) {
	snaps := []repository.HoldingsSnapshot{
		{StartedAt: day(2026, 3, 2), Holdings: []domain.AnalyzedHolding{
			{Code: "A", Amount: 10000, Quote: domain.AssetQuote{Code: "A", Name: "某基金", Price: 100}}}},
		{StartedAt: day(2026, 3, 3), Holdings: []domain.AnalyzedHolding{
			{Code: "A", Amount: 10000, Quote: domain.AssetQuote{Code: "A", Name: "某基金", Price: 50}}}},
	}
	perf := computePerformance(snaps)

	if len(perf.SuspectSplits) != 1 {
		t.Fatalf("suspect splits = %+v, want the 3-03 period flagged", perf.SuspectSplits)
	}
	got := perf.SuspectSplits[0]
	if got.Code != "A" || got.Date != "2026-03-03" {
		t.Fatalf("suspect = %+v", got)
	}
	if got.Ratio < 1.99 || got.Ratio > 2.01 {
		t.Fatalf("ratio = %v, want about 2", got.Ratio)
	}
	// 说法要指出这个数可能是错的，而不是只报一个比例。
	if !strings.Contains(got.Note, "拆分") || !strings.Contains(got.Note, "某基金") {
		t.Fatalf("note = %q", got.Note)
	}
	// 计算本身不动——这条局限仍然由上面那个测试钉着。
	if !approxEq(perf.CumulativeReturnPct, -50) {
		t.Fatalf("the computation must not change: %v", perf.CumulativeReturnPct)
	}
}

// 份额翻倍而金额也翻倍，那就是加仓，不是拆分。把它标出来会让每一次正常买入都挂个警告。
func TestPerformanceDoesNotFlagAnOrdinaryTopUp(t *testing.T) {
	snaps := []repository.HoldingsSnapshot{
		{StartedAt: day(2026, 3, 2), Holdings: []domain.AnalyzedHolding{
			{Code: "A", Amount: 10000, Quote: domain.AssetQuote{Code: "A", Price: 100}}}},
		{StartedAt: day(2026, 3, 3), Holdings: []domain.AnalyzedHolding{
			{Code: "A", Amount: 20000, Quote: domain.AssetQuote{Code: "A", Price: 100}}}},
	}
	if got := computePerformance(snaps).SuspectSplits; len(got) != 0 {
		t.Fatalf("suspect splits = %+v, want none for a top-up", got)
	}
}

// 真的腰斩：价格砍半而份额没动。份额没变就没有归因错误，标出来只会制造噪音。
func TestPerformanceDoesNotFlagARealCrash(t *testing.T) {
	snaps := []repository.HoldingsSnapshot{
		{StartedAt: day(2026, 3, 2), Holdings: []domain.AnalyzedHolding{
			{Code: "A", Amount: 10000, Quote: domain.AssetQuote{Code: "A", Price: 100}}}},
		{StartedAt: day(2026, 3, 3), Holdings: []domain.AnalyzedHolding{
			{Code: "A", Amount: 5000, Quote: domain.AssetQuote{Code: "A", Price: 50}}}},
	}
	if got := computePerformance(snaps).SuspectSplits; len(got) != 0 {
		t.Fatalf("suspect splits = %+v, want none for a genuine drop", got)
	}
}

// 份额几个千分点的抖动是「今天用盘中估值、明天用公布净值」造成的，不是拆分。
// 阈值必须远在这个抖动之上，否则每天都会亮一个警告。
func TestPerformanceDoesNotFlagImpliedShareWobble(t *testing.T) {
	snaps := []repository.HoldingsSnapshot{
		{StartedAt: day(2026, 3, 2), Holdings: []domain.AnalyzedHolding{
			{Code: "A", Amount: 10000, Quote: domain.AssetQuote{Code: "A", Price: 1.0000}}}},
		{StartedAt: day(2026, 3, 3), Holdings: []domain.AnalyzedHolding{
			{Code: "A", Amount: 10000, Quote: domain.AssetQuote{Code: "A", Price: 0.9970}}}},
	}
	if got := computePerformance(snaps).SuspectSplits; len(got) != 0 {
		t.Fatalf("suspect splits = %+v, want none for share wobble", got)
	}
}

// 份额折算（1:10 反向）方向相反，错得一样——同样要标。
func TestPerformanceFlagsAReverseSplitToo(t *testing.T) {
	snaps := []repository.HoldingsSnapshot{
		{StartedAt: day(2026, 3, 2), Holdings: []domain.AnalyzedHolding{
			{Code: "A", Amount: 10000, Quote: domain.AssetQuote{Code: "A", Price: 1}}}},
		{StartedAt: day(2026, 3, 3), Holdings: []domain.AnalyzedHolding{
			{Code: "A", Amount: 10000, Quote: domain.AssetQuote{Code: "A", Price: 10}}}},
	}
	got := computePerformance(snaps).SuspectSplits
	if len(got) != 1 || got[0].Ratio > 0.11 {
		t.Fatalf("suspect splits = %+v, want the consolidation flagged", got)
	}
}
