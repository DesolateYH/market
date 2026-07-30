package application

import (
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
