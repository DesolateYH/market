package application

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
)

func TestAddHoldingAppendsWithoutTouchingTheRest(t *testing.T) {
	repo := &fakePortfolioRepo{store: map[string]domain.Portfolio{
		"p1": {
			ID: "p1", Name: "核心", Description: "说明", CashAmount: 500, RiskProfile: domain.RiskProfileBalanced,
			Holdings: []domain.Holding{{Code: "600519", Name: "贵州茅台", Amount: 1000, CostAmount: 900, HoldingGain: 100}},
		},
	}}
	svc := NewPortfolioManagementService(repo, nil)

	if err := svc.AddHolding(context.Background(), testUserID, "p1", domain.Holding{Code: "000001", Amount: 300}); err != nil {
		t.Fatalf("AddHolding: %v", err)
	}
	got := repo.store["p1"]
	if len(got.Holdings) != 2 {
		t.Fatalf("expected 2 holdings, got %+v", got.Holdings)
	}
	if got.Holdings[1].Code != "000001" || got.Holdings[1].Amount != 300 {
		t.Fatalf("appended holding = %+v", got.Holdings[1])
	}
	// The existing position keeps everything it had — an append must not be a
	// partial rewrite that drops the cost basis.
	first := got.Holdings[0]
	if first.Name != "贵州茅台" || first.CostAmount != 900 || first.HoldingGain != 100 {
		t.Fatalf("existing holding was altered: %+v", first)
	}
	if got.Name != "核心" || got.Description != "说明" || got.CashAmount != 500 || got.RiskProfile != domain.RiskProfileBalanced {
		t.Fatalf("portfolio metadata was altered: %+v", got)
	}
}

func TestAddHoldingRejectsADuplicate(t *testing.T) {
	repo := &fakePortfolioRepo{store: map[string]domain.Portfolio{
		"p1": {ID: "p1", Name: "核心", Holdings: []domain.Holding{{Code: "600519", Amount: 1000}}},
	}}
	svc := NewPortfolioManagementService(repo, nil)

	// Lower case + whitespace is the same holding.
	err := svc.AddHolding(context.Background(), testUserID, "p1", domain.Holding{Code: " 600519 ", Amount: 50})
	if err == nil {
		t.Fatal("expected a duplicate to be refused")
	}
	if !errors.Is(err, ErrHoldingExists) {
		t.Fatalf("error should be ErrHoldingExists so the handler can answer 409: %v", err)
	}
	if len(repo.store["p1"].Holdings) != 1 {
		t.Fatal("a refused append must not change the portfolio")
	}
}

func TestAddHoldingValidatesTheNewHolding(t *testing.T) {
	repo := &fakePortfolioRepo{store: map[string]domain.Portfolio{
		"p1": {ID: "p1", Name: "核心", Holdings: []domain.Holding{{Code: "600519", Amount: 1000}}},
	}}
	svc := NewPortfolioManagementService(repo, nil)

	for name, holding := range map[string]domain.Holding{
		"no code":         {Amount: 100},
		"zero amount":     {Code: "000001"},
		"negative amount": {Code: "000001", Amount: -5},
	} {
		t.Run(name, func(t *testing.T) {
			if err := svc.AddHolding(context.Background(), testUserID, "p1", holding); err == nil {
				t.Fatal("expected validation to refuse it")
			}
			if len(repo.store["p1"].Holdings) != 1 {
				t.Fatal("a refused append must not change the portfolio")
			}
		})
	}
}

func TestAddHoldingOnAMissingPortfolio(t *testing.T) {
	svc := NewPortfolioManagementService(&fakePortfolioRepo{store: map[string]domain.Portfolio{}}, nil)
	err := svc.AddHolding(context.Background(), testUserID, "nope", domain.Holding{Code: "000001", Amount: 100})
	if err == nil {
		t.Fatal("expected an error for a portfolio that does not exist")
	}
}
