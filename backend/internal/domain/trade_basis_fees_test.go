package domain

import "testing"

func feeTrade(code string, side TradeSide, date string, amount, fee float64, shares *float64) Trade {
	return Trade{Code: code, Side: side, TradeDate: date, Amount: amount, Fee: fee, Shares: shares}
}

// Fees are recorded per trade and shown per row, and nothing anywhere added them up.
// For a fund investor the total is the answer to "am I trading too much" — subscription
// and redemption fees are real money and easy to lose track of one row at a time.
func TestLedgerBasisTotalsTheFees(t *testing.T) {
	shares := func(v float64) *float64 { return &v }
	basis := BuildLedgerBasis([]Trade{
		feeTrade("110022", TradeSideBuy, "2026-01-05", 10000, 15, shares(5000)),
		feeTrade("110022", TradeSideSell, "2026-06-05", 6000, 8.5, shares(2500)),
		feeTrade("005827", TradeSideBuy, "2026-02-05", 4000, 6, shares(2000)),
		// A dividend can carry a fee too, and it is still money paid.
		feeTrade("005827", TradeSideDividend, "2026-07-05", 200, 0.5, nil),
	})

	if basis.FeeTotal != 30 {
		t.Fatalf("fee total = %.2f, want 15 + 8.5 + 6 + 0.5", basis.FeeTotal)
	}
}

// The per-code figure already existed; the total must agree with it rather than being
// a second count of the same thing.
func TestLedgerBasisFeeTotalMatchesThePerCodeFees(t *testing.T) {
	shares := func(v float64) *float64 { return &v }
	basis := BuildLedgerBasis([]Trade{
		feeTrade("110022", TradeSideBuy, "2026-01-05", 10000, 15, shares(5000)),
		feeTrade("005827", TradeSideBuy, "2026-02-05", 4000, 6, shares(2000)),
	})

	sum := 0.0
	for _, code := range basis.ByCode {
		sum += code.FeeAmount
	}
	if sum != basis.FeeTotal {
		t.Fatalf("per-code %.2f vs total %.2f", sum, basis.FeeTotal)
	}
}

// A code whose cost could not be amortized still paid its fees, and dropping them
// would understate the total for the one book most likely to need looking at.
func TestLedgerBasisCountsFeesForUnamortizableCodes(t *testing.T) {
	basis := BuildLedgerBasis([]Trade{
		// A sale with no share count: the cost basis is unknown, the fee is not.
		feeTrade("110022", TradeSideBuy, "2026-01-05", 10000, 15, nil),
		feeTrade("110022", TradeSideSell, "2026-06-05", 6000, 8.5, nil),
	})

	if basis.FeeTotal != 23.5 {
		t.Fatalf("fee total = %.2f, want 23.5 even though the basis is unknown", basis.FeeTotal)
	}
}

func TestLedgerBasisFeeTotalIsZeroWithoutFees(t *testing.T) {
	shares := 5000.0
	basis := BuildLedgerBasis([]Trade{
		feeTrade("110022", TradeSideBuy, "2026-01-05", 10000, 0, &shares),
	})
	if basis.FeeTotal != 0 {
		t.Fatalf("fee total = %.2f", basis.FeeTotal)
	}
}
