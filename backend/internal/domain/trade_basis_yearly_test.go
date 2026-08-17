package domain

import (
	"math"
	"testing"
	"time"
)

func yearlyTrade(id, code, side, date string, amount float64, shares *float64, seq int) Trade {
	return Trade{
		ID:        id,
		Code:      code,
		Side:      TradeSide(side),
		TradeDate: date,
		Amount:    amount,
		Shares:    shares,
		CreatedAt: time.Unix(1700000000, 0).Add(time.Duration(seq) * time.Second).UTC(),
	}
}

// A year's banked P&L cannot be computed by slicing the ledger into years and
// running the amortization on each: cost carried into 2026 was paid in 2025, and
// a 2026-only walk has no cost basis to amortize against. Attribution has to
// happen inside the single walk, at the moment of each sale.
func TestLedgerBasisAttributesRealizedToTheYearOfTheSale(t *testing.T) {
	shares100 := 100.0
	shares50 := 50.0
	basis := BuildLedgerBasis([]Trade{
		yearlyTrade("t1", "005827", "buy", "2025-03-01", 1000, &shares100, 1),
		yearlyTrade("t2", "005827", "sell", "2026-02-01", 800, &shares50, 2),
		yearlyTrade("t3", "005827", "sell", "2026-09-01", 700, &shares50, 3),
	})

	byYear := map[string]YearlyRealized{}
	for _, year := range basis.ByYear {
		byYear[year.Year] = year
	}
	// Nothing was sold in 2025, so 2025 is absent rather than present at zero —
	// "2025 已实现 0.00" reads as a flat year rather than an inactive one.
	if _, present := byYear["2025"]; present {
		t.Fatalf("2025 had no realizing event: %+v", basis.ByYear)
	}
	// Cost 10/share throughout: (800−500) + (700−500) = 500, all of it in 2026.
	if math.Abs(byYear["2026"].RealizedPnL-500) > 0.01 {
		t.Fatalf("2026 realized = %v, want 500", byYear["2026"].RealizedPnL)
	}
	if byYear["2026"].RealizingCount != 2 {
		t.Fatalf("2026 counted %d realizing events, want 2", byYear["2026"].RealizingCount)
	}
}

// The per-year figures are a decomposition of the total, not a second opinion on
// it. If they do not add up, one of the two is wrong and the screen shows both.
func TestYearlyRealizedAddsUpToTheLedgerTotal(t *testing.T) {
	shares := 100.0
	half := 50.0
	basis := BuildLedgerBasis([]Trade{
		yearlyTrade("t1", "005827", "buy", "2024-01-05", 1000, &shares, 1),
		yearlyTrade("t2", "005827", "sell", "2025-06-01", 700, &half, 2),
		yearlyTrade("t3", "110022", "buy", "2025-02-01", 2000, &shares, 3),
		yearlyTrade("t4", "110022", "dividend", "2026-04-01", 60, nil, 4),
		yearlyTrade("t5", "005827", "sell", "2026-08-01", 400, &half, 5),
	})

	sum := 0.0
	for _, year := range basis.ByYear {
		sum += year.RealizedPnL
	}
	if math.Abs(sum-basis.RealizedPnL) > 0.01 {
		t.Fatalf("years sum to %v, ledger total is %v", sum, basis.RealizedPnL)
	}
}

// A cash dividend is banked money with no cost to amortize, so it belongs to the
// year it was paid — the same year rule as a sale.
func TestYearlyRealizedCountsDividendsInTheYearTheyWerePaid(t *testing.T) {
	basis := BuildLedgerBasis([]Trade{
		yearlyTrade("t1", "110022", "buy", "2025-01-05", 1000, nil, 1),
		yearlyTrade("t2", "110022", "dividend", "2026-05-05", 30, nil, 2),
	})

	if len(basis.ByYear) != 1 || basis.ByYear[0].Year != "2026" {
		t.Fatalf("years = %+v", basis.ByYear)
	}
	if math.Abs(basis.ByYear[0].RealizedPnL-30) > 0.01 {
		t.Fatalf("2026 realized = %v, want 30", basis.ByYear[0].RealizedPnL)
	}
}

// A code that cannot be amortized is left out of the yearly figures, exactly as
// it is left out of the total — but the year it traded in has to name it, or the
// year reads as complete while missing a sale.
func TestYearlyRealizedNamesTheCodesItCouldNotAmortize(t *testing.T) {
	shares := 100.0
	basis := BuildLedgerBasis([]Trade{
		yearlyTrade("t1", "005827", "buy", "2025-01-05", 1000, &shares, 1),
		yearlyTrade("t2", "005827", "sell", "2026-03-05", 800, nil, 2),
		yearlyTrade("t3", "110022", "buy", "2025-01-05", 1000, &shares, 3),
		yearlyTrade("t4", "110022", "sell", "2026-04-05", 900, &shares, 4),
	})

	if len(basis.ByYear) != 1 || basis.ByYear[0].Year != "2026" {
		t.Fatalf("years = %+v", basis.ByYear)
	}
	year := basis.ByYear[0]
	if len(year.SkippedCodes) != 1 || year.SkippedCodes[0] != "005827" {
		t.Fatalf("2026 should name 005827 as unamortizable, got %+v", year)
	}
	// 110022 is computable: 900 − 1000 = −100.
	if math.Abs(year.RealizedPnL+100) > 0.01 {
		t.Fatalf("2026 realized = %v, want -100", year.RealizedPnL)
	}
}

// Newest first: "what did I bank this year" is the question, and the current
// year is the answer to it.
func TestYearlyRealizedIsOrderedNewestFirst(t *testing.T) {
	half := 50.0
	shares := 100.0
	basis := BuildLedgerBasis([]Trade{
		yearlyTrade("t1", "005827", "buy", "2024-01-05", 1000, &shares, 1),
		yearlyTrade("t2", "005827", "sell", "2025-06-01", 600, &half, 2),
		yearlyTrade("t3", "005827", "sell", "2026-06-01", 600, &half, 3),
	})

	if len(basis.ByYear) != 2 {
		t.Fatalf("years = %+v", basis.ByYear)
	}
	if basis.ByYear[0].Year != "2026" || basis.ByYear[1].Year != "2025" {
		t.Fatalf("expected newest first, got %+v", basis.ByYear)
	}
}
