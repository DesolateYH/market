package domain

import "testing"

func costedHolding(code string, amount, cost float64) Holding {
	return Holding{Code: code, Amount: amount, CostAmount: cost, HoldingGain: round2(amount - cost)}
}

// "How much have I made on this book" was the one question the app could not
// answer. 已实现盈亏 was on the card, 持有收益 was a column in a table, and nothing
// put them together.
func TestBookPnLAddsWhatIsBankedToWhatIsStillOnTheTable(t *testing.T) {
	pnl := BuildBookPnL(
		[]Holding{costedHolding("110022", 12000, 10000), costedHolding("005827", 8000, 9000)},
		LedgerBasis{RealizedPnL: 1500},
	)

	if pnl.Unrealized == nil || *pnl.Unrealized != 1000 {
		t.Fatalf("unrealized = %v, want 1000", pnl.Unrealized)
	}
	if pnl.Total == nil || *pnl.Total != 2500 {
		t.Fatalf("total = %v, want 2500", pnl.Total)
	}
	if pnl.CostedAmount != 20000 {
		t.Fatalf("costed amount = %.2f, want 20000", pnl.CostedAmount)
	}
}

// A book where nobody recorded a cost has an unknown unrealized P&L, not a zero
// one. Zero would claim the book is exactly break-even on everything it holds,
// which is the same lie a 0 cost basis tells about the return rate.
func TestBookPnLRefusesToCallAnUnrecordedCostBreakEven(t *testing.T) {
	pnl := BuildBookPnL(
		[]Holding{{Code: "110022", Amount: 12000}, {Code: "005827", Amount: 8000}},
		LedgerBasis{RealizedPnL: 1500},
	)

	if pnl.Unrealized != nil {
		t.Fatalf("unrealized = %v, want unknown", *pnl.Unrealized)
	}
	if pnl.Total != nil {
		t.Fatalf("total = %v; the sum of a number and an unknown is not a number", *pnl.Total)
	}
	if len(pnl.UncostedCodes) != 2 || pnl.UncostedAmount != 20000 {
		t.Fatalf("未记成本的持仓未列出: %+v", pnl)
	}
}

// A book that sold everything has nothing on the table, so 0 is the true answer
// rather than an unknown one — and the total is then just what was banked.
func TestBookPnLTreatsAFullyClosedBookAsZeroUnrealized(t *testing.T) {
	pnl := BuildBookPnL(nil, LedgerBasis{RealizedPnL: 1500})

	if pnl.Unrealized == nil || *pnl.Unrealized != 0 {
		t.Fatalf("unrealized = %v, want 0 for a book holding nothing", pnl.Unrealized)
	}
	if pnl.Total == nil || *pnl.Total != 1500 {
		t.Fatalf("total = %v, want 1500", pnl.Total)
	}
}

// Partial coverage is the common case: some positions came from a ledger, some
// were typed in. The figure covers what it can and names what it left out, with
// the money it left out — a percentage of an unstated denominator is unreadable.
func TestBookPnLNamesTheHoldingsItsUnrealizedFigureLeavesOut(t *testing.T) {
	pnl := BuildBookPnL(
		[]Holding{costedHolding("110022", 12000, 10000), {Code: "159915", Amount: 30000}},
		LedgerBasis{RealizedPnL: 0, SkippedCodes: []string{"519674"}},
	)

	if pnl.Unrealized == nil || *pnl.Unrealized != 2000 {
		t.Fatalf("unrealized = %v, want 2000", pnl.Unrealized)
	}
	if len(pnl.UncostedCodes) != 1 || pnl.UncostedCodes[0] != "159915" {
		t.Fatalf("uncosted = %+v", pnl.UncostedCodes)
	}
	if pnl.UncostedAmount != 30000 {
		t.Fatalf("uncosted amount = %.2f, want 30000", pnl.UncostedAmount)
	}
	// The realized half carries its own caveat through, so one block can state
	// both gaps instead of the reader hunting for the other.
	if len(pnl.RealizedSkippedCodes) != 1 || pnl.RealizedSkippedCodes[0] != "519674" {
		t.Fatalf("realized skipped = %+v", pnl.RealizedSkippedCodes)
	}
}

// A cost of 0 is what an unfilled form field leaves behind, so it has to mean
// "not recorded" rather than "acquired for free" — the latter turns the whole
// position into profit.
func TestBookPnLTreatsAZeroCostAsUnrecorded(t *testing.T) {
	pnl := BuildBookPnL([]Holding{{Code: "110022", Amount: 12000, CostAmount: 0}}, LedgerBasis{})

	if pnl.Unrealized != nil {
		t.Fatalf("unrealized = %v; a 0 cost is an empty field, not a free position", *pnl.Unrealized)
	}
	if len(pnl.UncostedCodes) != 1 {
		t.Fatalf("uncosted = %+v", pnl.UncostedCodes)
	}
}

func TestBookPnLRoundsToCents(t *testing.T) {
	pnl := BuildBookPnL(
		[]Holding{costedHolding("110022", 1000.005, 333.333), costedHolding("005827", 500.001, 166.666)},
		LedgerBasis{RealizedPnL: 0.014},
	)

	if pnl.Unrealized == nil || *pnl.Unrealized != 1000.01 {
		t.Fatalf("unrealized = %v, want 1000.01", pnl.Unrealized)
	}
	if pnl.Total == nil || *pnl.Total != 1000.02 {
		t.Fatalf("total = %v, want 1000.02", pnl.Total)
	}
}

// 持有收益 is the number every table and card renders. A hand-edited row can have
// a cost that no longer matches it, and re-deriving 金额 − 成本 here would put two
// figures for the same position on the same screen.
func TestBookPnLUsesTheStoredHoldingGainRatherThanRederivingIt(t *testing.T) {
	pnl := BuildBookPnL(
		[]Holding{{Code: "110022", Amount: 12000, CostAmount: 10000, HoldingGain: 1800}},
		LedgerBasis{},
	)

	if pnl.Unrealized == nil || *pnl.Unrealized != 1800 {
		t.Fatalf("unrealized = %v, want the stored 1800", pnl.Unrealized)
	}
}
