package domain

import (
	"encoding/json"
	"errors"
	"math"
	"testing"
)

// A holding amount only has to be finite to be accepted, so 1e308 got through.
// Two of those sum to +Inf, and +Inf cannot be encoded as JSON: the aggregate
// endpoints answered 200 with an empty body — the portfolio list and the
// dashboard broke for the whole account, silently, until the row was removed.
func TestNormalizeHoldingRejectsAnAmountTooLargeToSum(t *testing.T) {
	for _, amount := range []float64{1e308, 1e30, MaxMoneyAmount + 1} {
		_, err := NormalizeHolding(Holding{Code: "AAPL", Amount: amount})
		if err == nil {
			t.Fatalf("amount %v was accepted", amount)
		}
		if !errors.Is(err, ErrInvalidHolding) {
			t.Fatalf("amount %v: error should wrap ErrInvalidHolding: %v", amount, err)
		}
	}
}

func TestNormalizeHoldingAcceptsRealisticAmounts(t *testing.T) {
	for _, amount := range []float64{0.01, 1000, 1e9, MaxMoneyAmount} {
		if _, err := NormalizeHolding(Holding{Code: "AAPL", Amount: amount}); err != nil {
			t.Fatalf("amount %v was refused: %v", amount, err)
		}
	}
}

func TestNormalizeHoldingBoundsTheCostAndGainFields(t *testing.T) {
	for name, holding := range map[string]Holding{
		"cost":           {Code: "AAPL", Amount: 100, CostAmount: 1e308},
		"holding gain":   {Code: "AAPL", Amount: 100, HoldingGain: 1e308},
		"yesterday gain": {Code: "AAPL", Amount: 100, YesterdayGain: -1e308},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := NormalizeHolding(holding); err == nil {
				t.Fatal("an unsummable value was accepted")
			}
		})
	}
}

// The cap has to leave room for a large book to be summed without overflowing,
// which is the whole point of having one.
func TestMaxMoneyAmountLeavesHeadroomForAggregation(t *testing.T) {
	const manyPositions = 100_000
	total := MaxMoneyAmount * manyPositions
	if math.IsInf(total, 0) {
		t.Fatalf("%v positions at the cap overflow to Inf", manyPositions)
	}
	if _, err := json.Marshal(total); err != nil {
		t.Fatalf("the summed total cannot be encoded: %v", err)
	}
}

func TestPortfolioCashIsBoundedToo(t *testing.T) {
	if err := ValidateCashAmount(1e308); err == nil {
		t.Fatal("an unsummable cash amount was accepted")
	}
	if err := ValidateCashAmount(math.NaN()); err == nil {
		t.Fatal("NaN cash was accepted")
	}
	if err := ValidateCashAmount(-1); err == nil {
		t.Fatal("negative cash was accepted")
	}
	if err := ValidateCashAmount(1000); err != nil {
		t.Fatalf("a realistic cash amount was refused: %v", err)
	}
}
