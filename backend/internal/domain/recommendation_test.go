package domain

import "testing"

func TestRiskProfileRules(t *testing.T) {
	tests := []struct {
		profile RiskProfile
		minCash float64
		maxOne  float64
		maxTurn float64
	}{
		{RiskProfileConservative, 0.15, 0.20, 0.15},
		{RiskProfileBalanced, 0.08, 0.30, 0.25},
		{RiskProfileAggressive, 0.03, 0.40, 0.40},
		{"", 0.08, 0.30, 0.25},
	}
	for _, tt := range tests {
		rules := RulesForRiskProfile(tt.profile)
		if rules.MinCashWeight != tt.minCash || rules.MaxAssetWeight != tt.maxOne || rules.MaxDailyTurnoverWeight != tt.maxTurn {
			t.Fatalf("unexpected rules for %q: %+v", tt.profile, rules)
		}
		if rules.MinTradeAmount != 100 {
			t.Fatalf("expected default min trade amount 100, got %v", rules.MinTradeAmount)
		}
	}
}

func TestComputeRecommendationActionsAppliesCashAndTurnoverRules(t *testing.T) {
	actions, warnings := ComputeRecommendationActions(ComputeRecommendationActionsArgs{
		Positions: []CurrentPosition{
			{Code: "110011", Name: "Fund A", Amount: 600},
			{Code: "161725", Name: "Fund B", Amount: 400},
		},
		CashAmount: 200,
		Targets: []RecommendationTarget{
			{Code: "110011", Name: "Fund A", TargetWeight: 0.30, Reason: "lower concentration", Validated: true},
			{Code: "510300", Name: "ETF C", TargetWeight: 0.30, Reason: "broad market", IsNew: true, Validated: true},
		},
		Rules: RiskRules{MinCashWeight: 0.08, MaxAssetWeight: 0.30, MaxDailyTurnoverWeight: 0.25, MinTradeAmount: 100},
	})
	if len(warnings) == 0 {
		t.Fatal("expected warning when turnover is scaled")
	}
	var buyAmount, sellAmount float64
	for _, action := range actions {
		switch action.Type {
		case RecommendationActionBuy:
			buyAmount += action.Amount
		case RecommendationActionSell:
			sellAmount += action.Amount
		}
	}
	if buyAmount <= 0 || sellAmount <= 0 {
		t.Fatalf("expected both buy and sell actions, got %+v", actions)
	}
	if buyAmount+sellAmount > 300.0001 {
		t.Fatalf("turnover should be capped to 25%% of 1200, got buy+sell=%v", buyAmount+sellAmount)
	}
}

func TestComputeRecommendationActionsConvertsInvalidTargetsToWatch(t *testing.T) {
	actions, warnings := ComputeRecommendationActions(ComputeRecommendationActionsArgs{
		Positions:  []CurrentPosition{{Code: "110011", Name: "Fund A", Amount: 1000}},
		CashAmount: 100,
		Targets: []RecommendationTarget{
			{Code: "BAD", Name: "Bad Fund", TargetWeight: 0.20, Reason: "ai suggested", Validated: false, Warning: "quote unavailable"},
		},
		Rules: RulesForRiskProfile(RiskProfileBalanced),
	})
	if len(warnings) == 0 {
		t.Fatal("expected warning for invalid target")
	}
	if len(actions) != 2 {
		t.Fatalf("expected watch plus sell action for current position, got %+v", actions)
	}
	if actions[0].Type != RecommendationActionWatch || actions[0].Executable {
		t.Fatalf("invalid target should become non-executable watch, got %+v", actions[0])
	}
}
