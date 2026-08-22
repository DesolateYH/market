package domain

import (
	"fmt"
	"strings"
	"testing"
)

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

// The chase guard re-checks the ¥100 floor against the amount it trimmed
// (TestChaseGuardTurnsDustBuysIntoWatch). Turnover and cash scaling did not,
// even though they multiply every trade by the same ratio: a ¥4,000 sell scaled
// by 0.025 shipped as an executable ¥100-under trade.
func TestComputeRecommendationActionsReappliesMinTradeAmountAfterScaling(t *testing.T) {
	actions, _ := ComputeRecommendationActions(ComputeRecommendationActionsArgs{
		Positions: []CurrentPosition{
			{Code: "110011", Name: "Fund A", Amount: 5000},
			{Code: "161725", Name: "Fund B", Amount: 5000},
		},
		CashAmount: 0,
		Targets: []RecommendationTarget{
			{Code: "110011", Name: "Fund A", TargetWeight: 0.10, Reason: "trim", Validated: true},
			{Code: "161725", Name: "Fund B", TargetWeight: 0.40, Reason: "add", Validated: true},
		},
		// A 1% turnover budget on ¥10,000 is ¥100 against ~¥4,000 of raw
		// trades, so every amount is scaled by about 0.025.
		Rules: RiskRules{MinCashWeight: 0.08, MaxAssetWeight: 0.40, MaxDailyTurnoverWeight: 0.01, MinTradeAmount: 100},
	})
	for _, action := range actions {
		if action.Executable && action.Amount < 100 {
			t.Fatalf("scaling produced an executable trade below the ¥100 minimum: %+v", action)
		}
	}
}

// With no cash and no surviving sells, scaleBuysToCash divides by available=0
// and every buy becomes ¥0 — while keeping Type=buy and Executable=true. That
// put "买入 Core ¥0.00" into the copied trade list and counted it in the
// "will execute N buys" confirmation.
//
// The book here is the shape that reaches it: one core holding plus forty ¥99
// tails the plan wants consolidated into it. Each tail is under the ¥100 floor,
// so none is sold, and nothing is left to pay for the top-up.
func TestComputeRecommendationActionsNeverShipsAnUnfundedBuy(t *testing.T) {
	positions := []CurrentPosition{{Code: "110011", Name: "Core", Amount: 6040}}
	for i := 0; i < 40; i++ {
		positions = append(positions, CurrentPosition{
			Code:   fmt.Sprintf("00%04d", i+1),
			Name:   fmt.Sprintf("Tail %d", i+1),
			Amount: 99,
		})
	}
	actions, warnings := ComputeRecommendationActions(ComputeRecommendationActionsArgs{
		Positions:  positions,
		CashAmount: 0,
		Targets: []RecommendationTarget{
			{Code: "110011", Name: "Core", TargetWeight: 0.9999, Reason: "consolidate into the core", Validated: true},
		},
		Rules: RiskRules{MinCashWeight: 0, MaxAssetWeight: 1, MaxDailyTurnoverWeight: 1, MinTradeAmount: 100},
	})
	for _, action := range actions {
		if action.Executable && action.Amount < 100 {
			t.Fatalf("executable trade below the ¥100 minimum: %+v", action)
		}
	}
	if !strings.Contains(strings.Join(warnings, "\n"), "最小交易金额") {
		t.Fatalf("expected a run-level warning naming the minimum-trade rule, got %+v", warnings)
	}
	core := findAction(t, actions, "110011")
	if core.Type == RecommendationActionBuy {
		t.Fatalf("an unfundable top-up must not stay a buy: %+v", core)
	}
	if core.Warning == "" {
		t.Fatalf("the suppressed top-up must say why: %+v", core)
	}
}

// The minimum-trade rule used to be the one clamp that left no trace: every
// other one appends a warning. A target the AI wanted moved, suppressed for
// being a small delta, rendered as 持有 · 无需调整 — indistinguishable from the AI
// having recommended holding it.
func TestComputeRecommendationActionsSaysWhenATradeWasTooSmallToMake(t *testing.T) {
	actions, _ := ComputeRecommendationActions(ComputeRecommendationActionsArgs{
		Positions:  []CurrentPosition{{Code: "110011", Name: "Fund A", Amount: 1000}},
		CashAmount: 0,
		// 98% of ¥1,000 lands ¥20 away from the current amount.
		Targets: []RecommendationTarget{
			{Code: "110011", Name: "Fund A", TargetWeight: 0.98, Reason: "keep as is", Validated: true},
		},
		Rules: RiskRules{MinCashWeight: 0, MaxAssetWeight: 1, MaxDailyTurnoverWeight: 1, MinTradeAmount: 100},
	})
	if len(actions) != 1 {
		t.Fatalf("expected one action, got %+v", actions)
	}
	if actions[0].Type != RecommendationActionHold {
		t.Fatalf("a sub-minimum delta on a held position should stay held, got %+v", actions[0])
	}
	if actions[0].Warning == "" {
		t.Fatalf("a suppressed trade must say why it was suppressed: %+v", actions[0])
	}
}

// A target the account does not hold, whose buy is suppressed, is not being
// "held" — there is nothing to hold. It belongs with the watch items, the one
// group whose amount column reads 暂不建仓 rather than 无需调整.
func TestComputeRecommendationActionsWatchesRatherThanHoldsAnUnboughtTarget(t *testing.T) {
	actions, _ := ComputeRecommendationActions(ComputeRecommendationActionsArgs{
		Positions:  []CurrentPosition{{Code: "110011", Name: "Fund A", Amount: 10000}},
		CashAmount: 50,
		Targets: []RecommendationTarget{
			{Code: "110011", Name: "Fund A", TargetWeight: 0.99, Reason: "core", Validated: true},
			// 0.1% of ~¥10,050 is ~¥10: a real intention, too small to trade.
			{Code: "510300", Name: "ETF C", TargetWeight: 0.001, Reason: "toe in", IsNew: true, Validated: true},
		},
		Rules: RiskRules{MinCashWeight: 0, MaxAssetWeight: 1, MaxDailyTurnoverWeight: 1, MinTradeAmount: 100},
	})
	etf := findAction(t, actions, "510300")
	if etf.Type != RecommendationActionWatch {
		t.Fatalf("a target that was never bought should be a watch item, got %+v", etf)
	}
	if etf.Executable {
		t.Fatalf("watch items are not executable: %+v", etf)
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

// Four clamps narrow a plan, and the two scaling ones said only that they had
// fired: "买卖金额已按单日最大调仓比例缩放" — scaled from what, to what, against
// which limit? The row it changed said nothing at all, so a ¥1,000 buy shown as
// ¥228 looked like the number the AI asked for. Every other clamp in this file
// names its limit; these now do too, and mark the rows they touched.
func TestTurnoverScalingNamesTheLimitAndTheRowsItChanged(t *testing.T) {
	actions, warnings := ComputeRecommendationActions(ComputeRecommendationActionsArgs{
		Positions: []CurrentPosition{
			{Code: "110011", Name: "Fund A", Amount: 6000},
			{Code: "161725", Name: "Fund B", Amount: 4000},
		},
		CashAmount: 2000,
		Targets: []RecommendationTarget{
			{Code: "110011", Name: "Fund A", TargetWeight: 0.30, Reason: "trim", Validated: true},
			{Code: "510300", Name: "ETF C", TargetWeight: 0.30, Reason: "add", IsNew: true, Validated: true},
		},
		Rules: RiskRules{MinCashWeight: 0.08, MaxAssetWeight: 0.30, MaxDailyTurnoverWeight: 0.25, MinTradeAmount: 100},
	})

	joined := strings.Join(warnings, "\n")
	// 25% of ¥12,000 is a ¥3,000 budget; both the percentage and the money it
	// works out to belong in the sentence.
	for _, want := range []string{"25%", "3000"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("the turnover warning must name the limit (%q missing): %v", want, warnings)
		}
	}

	scaled := 0
	for _, action := range actions {
		if action.Executable && strings.Contains(action.Warning, "缩放") {
			scaled++
		}
	}
	if scaled == 0 {
		t.Fatalf("every row whose amount was scaled must say so: %+v", actions)
	}
}

// Cash scaling is reachable by exactly one route, which is worth writing down.
// Target weights are normalised to at most 1, so the buys they imply can never
// exceed the sells they imply plus the cash on hand — sum(target-current) over
// the positive side equals (T-1)*total plus the negative side, and T <= 1. The
// only thing that breaks the identity is a sell being dropped for falling under
// the minimum trade, which is what the tails below do.
func TestCashScalingNamesWhatWasAvailable(t *testing.T) {
	positions := []CurrentPosition{{Code: "110011", Name: "Core", Amount: 6040}}
	for i := 0; i < 40; i++ {
		positions = append(positions, CurrentPosition{
			Code:   fmt.Sprintf("00%04d", i+1),
			Name:   fmt.Sprintf("Tail %d", i+1),
			Amount: 99,
		})
	}
	_, warnings := ComputeRecommendationActions(ComputeRecommendationActionsArgs{
		Positions:  positions,
		CashAmount: 500,
		Targets: []RecommendationTarget{
			{Code: "110011", Name: "Core", TargetWeight: 0.9999, Reason: "consolidate", Validated: true},
		},
		Rules: RiskRules{MinCashWeight: 0, MaxAssetWeight: 1, MaxDailyTurnoverWeight: 1, MinTradeAmount: 100},
	})

	joined := strings.Join(warnings, "\n")
	if !strings.Contains(joined, "可用资金") {
		t.Fatalf("expected the cash scaling to fire: %v", warnings)
	}
	// The ¥500 of cash is the whole of what was available, the tails having
	// been dropped; saying so is the difference between "we scaled it" and an
	// explanation.
	if !strings.Contains(joined, "500") {
		t.Fatalf("the cash warning must name what was available: %v", warnings)
	}
}

// The single-asset cap and the minimum-cash floor rewrite the weights the AI
// asked for. Naming only the rule leaves the user unable to tell a 2% haircut
// from a 20% one.
func TestWeightClampsNameTheLimitAndTheOriginalWeight(t *testing.T) {
	_, warnings := ComputeRecommendationActions(ComputeRecommendationActionsArgs{
		CashAmount: 10000,
		Targets: []RecommendationTarget{
			{Code: "110011", Name: "Fund A", TargetWeight: 0.80, Reason: "conviction", Validated: true},
			{Code: "161725", Name: "Fund B", TargetWeight: 0.60, Reason: "conviction", Validated: true},
		},
		Rules: RiskRules{MinCashWeight: 0.10, MaxAssetWeight: 0.30, MaxDailyTurnoverWeight: 1, MinTradeAmount: 100},
	})

	joined := strings.Join(warnings, "\n")
	for _, want := range []string{"80.0%", "30%"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("the single-asset cap must name the original weight and the limit (%q missing): %v", want, warnings)
		}
	}
	// Both were capped to 30%, summing to 60% — under the 90% investable
	// ceiling, so the cash floor should not have fired at all.
	if strings.Contains(joined, "最低现金比例") {
		t.Fatalf("the cash floor fired when the targets already fit: %v", warnings)
	}
}

func TestMinimumCashFloorNamesWhatItScaledTo(t *testing.T) {
	_, warnings := ComputeRecommendationActions(ComputeRecommendationActionsArgs{
		CashAmount: 10000,
		Targets: []RecommendationTarget{
			{Code: "110011", TargetWeight: 0.50, Validated: true},
			{Code: "161725", TargetWeight: 0.50, Validated: true},
		},
		Rules: RiskRules{MinCashWeight: 0.20, MaxAssetWeight: 0.50, MaxDailyTurnoverWeight: 1, MinTradeAmount: 100},
	})

	joined := strings.Join(warnings, "\n")
	// 100% of targets against a 20% cash floor: scaled down to 80%.
	for _, want := range []string{"20%", "80.0%"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("the cash floor must name the limit and the result (%q missing): %v", want, warnings)
		}
	}
}
