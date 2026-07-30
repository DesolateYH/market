package application

import (
	"errors"
	"math"
	"testing"

	"market-backend/internal/domain"
)

func sellAction(code string, amount float64) domain.RecommendationAction {
	return domain.RecommendationAction{Type: domain.RecommendationActionSell, Code: code, Amount: amount, Executable: true}
}

func buyAction(code string, amount float64) domain.RecommendationAction {
	return domain.RecommendationAction{Type: domain.RecommendationActionBuy, Code: code, Amount: amount, Executable: true}
}

// A swap of the whole position into another code is exactly fundable: the sell
// puts the money in, the buy takes the same money out. It must not be rejected
// because rounding the running cash to whole cents shaved a fraction off it.
func TestApplyActionsFundsAnExactSwapDespiteSubCentAmounts(t *testing.T) {
	for _, amount := range []float64{33.333, 1000.005, 0.001, 7.777, 123.456} {
		portfolio := domain.Portfolio{
			CashAmount: 0,
			Holdings:   []domain.Holding{{Code: "A", Amount: amount}},
		}
		got, err := applyRecommendationActions(portfolio, []domain.RecommendationAction{
			sellAction("A", amount),
			buyAction("B", amount),
		})
		if err != nil {
			t.Fatalf("amount %v: a self-funded swap was refused: %v", amount, err)
		}
		if errors.Is(err, ErrRecommendationConflict) {
			t.Fatalf("amount %v: reported as a conflict", amount)
		}
		// The money ends up in B, and the cash it passed through nets to zero.
		if math.Abs(got.CashAmount) > 0.01 {
			t.Fatalf("amount %v: cash left over = %v", amount, got.CashAmount)
		}
		var inB float64
		for _, h := range got.Holdings {
			if h.Code == "B" {
				inB = h.Amount
			}
			if h.Code == "A" {
				t.Fatalf("amount %v: A should be fully sold, still holds %v", amount, h.Amount)
			}
		}
		if math.Abs(inB-amount) > 0.01 {
			t.Fatalf("amount %v: B holds %v", amount, inB)
		}
	}
}

// Many small sells funding one big buy is the rebalance shape, and the place a
// per-step rounding error compounds.
func TestApplyActionsDoesNotAccumulateRoundingAcrossManySteps(t *testing.T) {
	holdings := make([]domain.Holding, 0, 20)
	actions := make([]domain.RecommendationAction, 0, 21)
	total := 0.0
	for i := 0; i < 20; i++ {
		code := string(rune('A' + i))
		amount := 11.111
		holdings = append(holdings, domain.Holding{Code: code, Amount: amount})
		actions = append(actions, sellAction(code, amount))
		total += amount
	}
	actions = append(actions, buyAction("Z", total))

	got, err := applyRecommendationActions(domain.Portfolio{Holdings: holdings}, actions)
	if err != nil {
		t.Fatalf("20 sells funding one buy were refused: %v", err)
	}
	if len(got.Holdings) != 1 || got.Holdings[0].Code != "Z" {
		t.Fatalf("expected only Z, got %+v", got.Holdings)
	}
	if math.Abs(got.Holdings[0].Amount-total) > 0.01 {
		t.Fatalf("Z holds %v, want ~%v", got.Holdings[0].Amount, total)
	}
}

// The guard still has to work: a buy with no money behind it is a real conflict.
func TestApplyActionsStillRejectsAnUnfundedBuy(t *testing.T) {
	_, err := applyRecommendationActions(
		domain.Portfolio{CashAmount: 100, Holdings: []domain.Holding{{Code: "A", Amount: 50}}},
		[]domain.RecommendationAction{buyAction("B", 500)},
	)
	if !errors.Is(err, ErrRecommendationConflict) {
		t.Fatalf("expected a conflict for an unfunded buy, got %v", err)
	}
}

func TestApplyActionsStillRejectsOverselling(t *testing.T) {
	_, err := applyRecommendationActions(
		domain.Portfolio{Holdings: []domain.Holding{{Code: "A", Amount: 50}}},
		[]domain.RecommendationAction{sellAction("A", 500)},
	)
	if !errors.Is(err, ErrRecommendationConflict) {
		t.Fatalf("expected a conflict for overselling, got %v", err)
	}
}

// Amounts that reach the portfolio must still be whole cents: they are money.
func TestApplyActionsRoundsTheStoredAmounts(t *testing.T) {
	got, err := applyRecommendationActions(
		domain.Portfolio{CashAmount: 100, Holdings: []domain.Holding{{Code: "A", Amount: 10.006}}},
		[]domain.RecommendationAction{buyAction("A", 0.004)},
	)
	if err != nil {
		t.Fatalf("applyRecommendationActions: %v", err)
	}
	for _, h := range got.Holdings {
		if h.Amount != domainAmountRound(h.Amount) {
			t.Fatalf("holding %s amount %v is not a whole cent", h.Code, h.Amount)
		}
	}
	if got.CashAmount != domainAmountRound(got.CashAmount) {
		t.Fatalf("cash %v is not a whole cent", got.CashAmount)
	}
}
