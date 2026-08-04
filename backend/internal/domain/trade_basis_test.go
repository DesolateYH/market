package domain

import "testing"

func sharesOf(v float64) *float64 { return &v }

func buy(date string, amount float64, shares *float64) Trade {
	return Trade{Code: "005827", Side: TradeSideBuy, TradeDate: date, Amount: amount, Shares: shares}
}

func sell(date string, amount float64, shares *float64) Trade {
	return Trade{Code: "005827", Side: TradeSideSell, TradeDate: date, Amount: amount, Shares: shares}
}

func onlyCode(t *testing.T, basis LedgerBasis) CodeBasis {
	t.Helper()
	if len(basis.ByCode) != 1 {
		t.Fatalf("expected exactly one code, got %d", len(basis.ByCode))
	}
	return basis.ByCode[0]
}

// The headline case: someone who only ever bought gets an exact cost basis from
// amounts alone. This is what replaces the hand-typed 成本 field, and it must not
// require the shares nobody remembers.
func TestBuildLedgerBasisBuyOnlyNeedsNoShares(t *testing.T) {
	basis := BuildLedgerBasis([]Trade{
		{Code: "005827", Side: TradeSideBuy, TradeDate: "2026-01-05", Amount: 1000, Fee: 1.5},
		{Code: "005827", Side: TradeSideBuy, TradeDate: "2026-03-05", Amount: 2000, Fee: 3},
	})
	code := onlyCode(t, basis)
	if code.RemainingCost == nil {
		t.Fatalf("expected a cost basis, got unknown: %s", code.Unknown)
	}
	// Fees are part of what the position cost you; leaving them out understates
	// cost and so overstates every gain derived from it.
	if *code.RemainingCost != 3004.5 {
		t.Fatalf("expected 3004.5, got %v", *code.RemainingCost)
	}
	if code.RemainingShares != nil {
		t.Fatalf("expected unknown shares, got %v", *code.RemainingShares)
	}
	if code.RealizedPnL == nil || *code.RealizedPnL != 0 {
		t.Fatalf("expected zero realized P&L, got %v", code.RealizedPnL)
	}
	if code.Unknown != "" {
		t.Fatalf("expected no unknown reason, got %q", code.Unknown)
	}
}

func TestBuildLedgerBasisSumsSharesWhenEveryBuyHasThem(t *testing.T) {
	basis := BuildLedgerBasis([]Trade{
		buy("2026-01-05", 1000, sharesOf(500)),
		buy("2026-03-05", 2000, sharesOf(800)),
	})
	code := onlyCode(t, basis)
	if code.RemainingShares == nil || *code.RemainingShares != 1300 {
		t.Fatalf("expected 1300 shares, got %v", code.RemainingShares)
	}
}

// Moving weighted average, and the reason the choice matters: with FIFO the same
// ledger would report a different realized number, so the method is pinned here
// rather than left to whoever reads the code next.
func TestBuildLedgerBasisPartialSellAmortizesAtWeightedAverage(t *testing.T) {
	basis := BuildLedgerBasis([]Trade{
		buy("2026-01-05", 1000, sharesOf(1000)),  // 1.00 per share
		buy("2026-03-05", 2000, sharesOf(1000)),  // 2.00 per share -> avg 1.50
		sell("2026-05-06", 1800, sharesOf(1000)), // 1.80 per share, cost 1500
	})
	code := onlyCode(t, basis)
	if code.RemainingCost == nil || *code.RemainingCost != 1500 {
		t.Fatalf("expected 1500 remaining cost, got %v", code.RemainingCost)
	}
	if code.RemainingShares == nil || *code.RemainingShares != 1000 {
		t.Fatalf("expected 1000 remaining shares, got %v", code.RemainingShares)
	}
	if code.RealizedPnL == nil || *code.RealizedPnL != 300 {
		t.Fatalf("expected 300 realized, got %v", code.RealizedPnL)
	}
}

// Order of arrival must not change the answer: a weighted average applied to a
// shuffled ledger silently amortizes a sale against buys that had not happened.
func TestBuildLedgerBasisIsIndependentOfInputOrder(t *testing.T) {
	sorted := []Trade{
		buy("2026-01-05", 1000, sharesOf(1000)),
		buy("2026-03-05", 2000, sharesOf(1000)),
		sell("2026-05-06", 1800, sharesOf(1000)),
	}
	shuffled := []Trade{sorted[2], sorted[0], sorted[1]}
	want := onlyCode(t, BuildLedgerBasis(sorted))
	got := onlyCode(t, BuildLedgerBasis(shuffled))
	if *want.RemainingCost != *got.RemainingCost || *want.RealizedPnL != *got.RealizedPnL {
		t.Fatalf("order changed the result: %+v vs %+v", want, got)
	}
}

// Two trades on the same day: the recorded order (CreatedAt) decides, because a
// buy-then-sell and a sell-then-buy on one day amortize differently.
func TestBuildLedgerBasisBreaksSameDayTiesByRecordedOrder(t *testing.T) {
	first := buy("2026-01-05", 1000, sharesOf(1000))
	first.CreatedAt = fixedToday()
	second := sell("2026-01-05", 1200, sharesOf(500))
	second.CreatedAt = fixedToday().Add(1)
	code := onlyCode(t, BuildLedgerBasis([]Trade{second, first}))
	if code.RemainingCost == nil || *code.RemainingCost != 500 {
		t.Fatalf("expected 500 remaining cost, got %v (%s)", code.RemainingCost, code.Unknown)
	}
	if code.RealizedPnL == nil || *code.RealizedPnL != 700 {
		t.Fatalf("expected 700 realized, got %v", code.RealizedPnL)
	}
}

// Rows recorded in the same millisecond (a bulk import) have no timestamp to
// order them by, so the caller's order has to survive the sort. Deciding it by id
// instead would let a uuid pick which of a same-day buy and sell came first.
func TestBuildLedgerBasisKeepsCallerOrderForSameInstantRows(t *testing.T) {
	sellFirst := sell("2026-01-05", 1200, sharesOf(500))
	buyFirst := buy("2026-01-05", 1000, sharesOf(1000))
	// Same zero CreatedAt on both: only the slice order distinguishes them.
	code := onlyCode(t, BuildLedgerBasis([]Trade{buyFirst, sellFirst}))
	if code.Unknown != "" {
		t.Fatalf("buy-then-sell should be amortizable, got %q", code.Unknown)
	}
	reversed := onlyCode(t, BuildLedgerBasis([]Trade{sellFirst, buyFirst}))
	if reversed.Unknown == "" {
		t.Fatal("sell-then-buy sells shares nobody held yet and must be reported")
	}
}

// The one case shares are actually required. Reporting a number here would mean
// guessing how much cost a partial sale carried away, and the guess lands in the
// user's 成本 field where it is indistinguishable from a real figure.
func TestBuildLedgerBasisRefusesToAmortizeASellWithoutShares(t *testing.T) {
	basis := BuildLedgerBasis([]Trade{
		buy("2026-01-05", 1000, sharesOf(1000)),
		sell("2026-05-06", 600, nil),
	})
	code := onlyCode(t, basis)
	if code.RemainingCost != nil {
		t.Fatalf("expected unknown cost, got %v", *code.RemainingCost)
	}
	if code.RealizedPnL != nil {
		t.Fatalf("expected unknown realized P&L, got %v", *code.RealizedPnL)
	}
	if code.Unknown == "" {
		t.Fatal("expected a reason explaining what is missing")
	}
}

// A buy without shares poisons the average just as badly as a sell without them,
// but only once something is sold — the buy-only case above must stay computable.
func TestBuildLedgerBasisRefusesWhenAnEarlierBuyLacksShares(t *testing.T) {
	basis := BuildLedgerBasis([]Trade{
		buy("2026-01-05", 1000, nil),
		buy("2026-02-05", 1000, sharesOf(500)),
		sell("2026-05-06", 600, sharesOf(200)),
	})
	code := onlyCode(t, basis)
	if code.RemainingCost != nil || code.Unknown == "" {
		t.Fatalf("expected unknown, got cost=%v reason=%q", code.RemainingCost, code.Unknown)
	}
}

func TestBuildLedgerBasisFlagsSellingMoreThanHeld(t *testing.T) {
	basis := BuildLedgerBasis([]Trade{
		buy("2026-01-05", 1000, sharesOf(500)),
		sell("2026-05-06", 1200, sharesOf(600)),
	})
	code := onlyCode(t, basis)
	if code.Unknown == "" {
		t.Fatal("expected the impossible sale to be reported rather than producing a negative cost")
	}
	if code.RemainingCost != nil {
		t.Fatalf("expected no cost figure, got %v", *code.RemainingCost)
	}
}

// A cash dividend is income, not a rebate on what you paid. Netting it against
// cost would quietly shrink the denominator of every 收益率 downstream.
func TestBuildLedgerBasisTreatsDividendAsRealizedNotACostRebate(t *testing.T) {
	basis := BuildLedgerBasis([]Trade{
		{Code: "005827", Side: TradeSideBuy, TradeDate: "2026-01-05", Amount: 1000},
		{Code: "005827", Side: TradeSideDividend, TradeDate: "2026-06-05", Amount: 30},
	})
	code := onlyCode(t, basis)
	if code.RemainingCost == nil || *code.RemainingCost != 1000 {
		t.Fatalf("expected cost untouched at 1000, got %v", code.RemainingCost)
	}
	if code.RealizedPnL == nil || *code.RealizedPnL != 30 {
		t.Fatalf("expected 30 realized, got %v", code.RealizedPnL)
	}
	if code.DividendAmount != 30 {
		t.Fatalf("expected the dividend to be reported separately, got %v", code.DividendAmount)
	}
}

func TestBuildLedgerBasisSellingEverythingLeavesNothing(t *testing.T) {
	basis := BuildLedgerBasis([]Trade{
		buy("2026-01-05", 1000, sharesOf(1000)),
		sell("2026-05-06", 1100, sharesOf(1000)),
	})
	code := onlyCode(t, basis)
	if code.RemainingCost == nil || *code.RemainingCost != 0 {
		t.Fatalf("expected 0 remaining cost, got %v", code.RemainingCost)
	}
	if code.RemainingShares == nil || *code.RemainingShares != 0 {
		t.Fatalf("expected 0 remaining shares, got %v", code.RemainingShares)
	}
	if !code.Closed {
		t.Fatal("expected the position to be marked closed")
	}
}

func TestBuildLedgerBasisGroupsByCodeAndSortsThem(t *testing.T) {
	basis := BuildLedgerBasis([]Trade{
		{Code: "600519.SH", Name: "贵州茅台", Side: TradeSideBuy, TradeDate: "2026-01-05", Amount: 1000},
		{Code: "005827", Name: "易方达蓝筹", Side: TradeSideBuy, TradeDate: "2026-01-05", Amount: 2000},
	})
	if len(basis.ByCode) != 2 {
		t.Fatalf("expected 2 codes, got %d", len(basis.ByCode))
	}
	if basis.ByCode[0].Code != "005827" || basis.ByCode[1].Code != "600519.SH" {
		t.Fatalf("expected codes sorted, got %s then %s", basis.ByCode[0].Code, basis.ByCode[1].Code)
	}
	if basis.ByCode[0].Name != "易方达蓝筹" {
		t.Fatalf("expected the name carried through, got %q", basis.ByCode[0].Name)
	}
}

// The portfolio-level figure has to say what it left out. A total that silently
// drops the codes it could not amortize reads as complete, and the user has no
// way to tell that half their sales are missing from it.
func TestBuildLedgerBasisTotalsNameWhatTheySkipped(t *testing.T) {
	basis := BuildLedgerBasis([]Trade{
		{Code: "005827", Side: TradeSideBuy, TradeDate: "2026-01-05", Amount: 1000},
		{Code: "005827", Side: TradeSideDividend, TradeDate: "2026-02-05", Amount: 10},
		{Code: "110022", Side: TradeSideBuy, TradeDate: "2026-01-05", Amount: 500, Shares: sharesOf(500)},
		{Code: "110022", Side: TradeSideSell, TradeDate: "2026-02-05", Amount: 300, Shares: nil},
	})
	if basis.RealizedPnL != 10 {
		t.Fatalf("expected the computable 10 to be totalled, got %v", basis.RealizedPnL)
	}
	if len(basis.SkippedCodes) != 1 || basis.SkippedCodes[0] != "110022" {
		t.Fatalf("expected 110022 named as skipped, got %v", basis.SkippedCodes)
	}
	// 净投入 is cash-only, so it stays honest even for the skipped code.
	if basis.NetInvested != 1190 {
		t.Fatalf("expected 1000+500-300-10 = 1190 net invested, got %v", basis.NetInvested)
	}
}

func TestBuildLedgerBasisEmptyLedgerIsEmptyNotZeroed(t *testing.T) {
	basis := BuildLedgerBasis(nil)
	if len(basis.ByCode) != 0 || basis.NetInvested != 0 || len(basis.SkippedCodes) != 0 {
		t.Fatalf("expected an empty basis, got %+v", basis)
	}
}

// Repeated fractional NAVs are the norm for funds (1000/3 shares at 1.23456),
// and money fields land in a UI that shows two decimals. Without a rounding step
// the cost basis arrives as 3004.4999999999995 and looks like a bug.
func TestBuildLedgerBasisRoundsMoneyToCents(t *testing.T) {
	basis := BuildLedgerBasis([]Trade{
		buy("2026-01-05", 1000.005, sharesOf(3)),
		buy("2026-02-05", 2000.005, sharesOf(3)),
		sell("2026-03-05", 1000, sharesOf(1)),
	})
	code := onlyCode(t, basis)
	if code.RemainingCost == nil {
		t.Fatalf("expected a cost, got %s", code.Unknown)
	}
	if got := *code.RemainingCost; got != round2(got) {
		t.Fatalf("expected cost rounded to cents, got %v", got)
	}
	if got := *code.RealizedPnL; got != round2(got) {
		t.Fatalf("expected realized rounded to cents, got %v", got)
	}
}

func TestBuildLedgerBasisReportsTheDateRangeAndCount(t *testing.T) {
	basis := BuildLedgerBasis([]Trade{
		buy("2026-03-05", 1000, nil),
		buy("2026-01-05", 1000, nil),
	})
	code := onlyCode(t, basis)
	if code.TradeCount != 2 {
		t.Fatalf("expected 2 trades, got %d", code.TradeCount)
	}
	if code.FirstDate != "2026-01-05" || code.LastDate != "2026-03-05" {
		t.Fatalf("expected 2026-01-05..2026-03-05, got %s..%s", code.FirstDate, code.LastDate)
	}
}
