package application

import (
	"context"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

// Same defect class as the mark-to-market one, in the older feature: RemainingCost is
// the position's cost, so writing it to every row carrying that code doubles the
// book's cost basis — and 持有收益 with it.
func TestApplyCostBasisRefusesADuplicatedCode(t *testing.T) {
	books := &fakeTradePortfolios{owned: map[string]domain.Portfolio{
		"p1": {ID: "p1", Name: "主组合", Holdings: []domain.Holding{
			{Code: "110022", Amount: 6000},
			{Code: "110022", Amount: 4000},
		}},
	}}
	store := newFakeTradeStore()
	shares := 5000.0
	if _, err := store.Create(context.Background(), "u1", domain.Trade{
		PortfolioID: "p1", Code: "110022", Side: domain.TradeSideBuy,
		TradeDate: "2026-01-05", Amount: 9000, Shares: &shares,
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	svc := NewTradeService(store, books)

	result, err := svc.ApplyCostBasis(context.Background(), "u1", "p1")
	if err != nil {
		t.Fatalf("ApplyCostBasis: %v", err)
	}
	if result.Applied != 0 {
		t.Fatalf("applied = %d; writing the position's cost to both rows doubles it", result.Applied)
	}
	if len(result.Skipped) != 2 {
		t.Fatalf("both rows have to be accounted for: %+v", result.Skipped)
	}
	if !strings.Contains(result.Skipped[0].Reason, "多行") {
		t.Fatalf("reason = %q", result.Skipped[0].Reason)
	}
	// And nothing was written.
	if len(books.updated) != 0 {
		t.Fatalf("wrote %d times", len(books.updated))
	}
}

// The ordinary one-row-per-code case must be untouched by the guard.
func TestApplyCostBasisStillFillsDistinctCodes(t *testing.T) {
	books := &fakeTradePortfolios{owned: map[string]domain.Portfolio{
		"p1": {ID: "p1", Name: "主组合", Holdings: []domain.Holding{{Code: "110022", Amount: 11000}}},
	}}
	store := newFakeTradeStore()
	shares := 5000.0
	_, _ = store.Create(context.Background(), "u1", domain.Trade{
		PortfolioID: "p1", Code: "110022", Side: domain.TradeSideBuy,
		TradeDate: "2026-01-05", Amount: 9000, Shares: &shares,
	})
	svc := NewTradeService(store, books)

	result, err := svc.ApplyCostBasis(context.Background(), "u1", "p1")
	if err != nil {
		t.Fatalf("ApplyCostBasis: %v", err)
	}
	if result.Applied != 1 {
		t.Fatalf("applied = %d, want 1 (%+v)", result.Applied, result.Skipped)
	}
	if got := books.owned["p1"].Holdings[0].CostAmount; got != 9000 {
		t.Fatalf("cost = %.2f, want 9000", got)
	}
}
