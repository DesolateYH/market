package alerteval

import (
	"math"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

func approxEq(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func gainRule(metric domain.AlertMetric, cmp domain.Comparator, threshold float64, code string) domain.AlertRule {
	return domain.AlertRule{ID: "r1", Metric: metric, Comparator: cmp, Threshold: threshold, Code: code}
}

func TestEvalHoldingGainPct(t *testing.T) {
	holdings := []domain.Holding{
		{Code: "110011", Name: "易方达优质精选混合", Amount: 8500, CostAmount: 10000, HoldingGain: -1500},
	}
	// A stop-loss: fire when the position is down more than 12%.
	res := Evaluate(Inputs{
		Rule:     gainRule(domain.MetricHoldingGainPct, domain.ComparatorLT, -12, "110011"),
		Holdings: holdings,
		Label:    "易方达优质精选混合",
	})
	if !res.Triggered {
		t.Fatalf("expected a -15%% position to trip a -12%% stop-loss: %+v", res)
	}
	if !approxEq(res.Observed, -15) {
		t.Fatalf("observed = %v, want -15", res.Observed)
	}
	if !strings.Contains(res.Message, "持有收益率 -15.00%") {
		t.Fatalf("message = %q", res.Message)
	}
	if !strings.Contains(res.Message, "易方达优质精选混合(110011)") {
		t.Fatalf("message should name the holding: %q", res.Message)
	}
}

func TestEvalHoldingGainPctTakeProfit(t *testing.T) {
	holdings := []domain.Holding{{Code: "600519", Amount: 13000, CostAmount: 10000, HoldingGain: 3000}}
	res := Evaluate(Inputs{
		Rule:     gainRule(domain.MetricHoldingGainPct, domain.ComparatorGT, 25, "600519"),
		Holdings: holdings,
	})
	if !res.Triggered || !approxEq(res.Observed, 30) {
		t.Fatalf("expected +30%% to trip a +25%% take-profit: %+v", res)
	}
}

func TestEvalHoldingGainPctNeedsACostBasis(t *testing.T) {
	for name, holding := range map[string]domain.Holding{
		"no cost":       {Code: "600519", Amount: 13000, HoldingGain: 3000},
		"zero cost":     {Code: "600519", Amount: 13000, CostAmount: 0, HoldingGain: 3000},
		"negative cost": {Code: "600519", Amount: 13000, CostAmount: -100, HoldingGain: 3000},
	} {
		t.Run(name, func(t *testing.T) {
			res := Evaluate(Inputs{
				Rule:     gainRule(domain.MetricHoldingGainPct, domain.ComparatorLT, -12, "600519"),
				Holdings: []domain.Holding{holding},
			})
			if res.Triggered {
				t.Fatalf("must not fire without a cost basis: %+v", res)
			}
			if !strings.Contains(res.Message, "成本") {
				t.Fatalf("message should say the cost is missing: %q", res.Message)
			}
		})
	}
}

func TestEvalHoldingGainPctUnknownCode(t *testing.T) {
	res := Evaluate(Inputs{
		Rule:     gainRule(domain.MetricHoldingGainPct, domain.ComparatorLT, -12, "NOTHELD"),
		Holdings: []domain.Holding{{Code: "600519", Amount: 100, CostAmount: 100}},
	})
	if res.Triggered {
		t.Fatalf("a code the portfolio does not hold must not fire: %+v", res)
	}
	if res.Message == "" {
		t.Fatal("expected an explanation")
	}
}

func TestEvalPortfolioGainPctWeightsByCost(t *testing.T) {
	holdings := []domain.Holding{
		{Code: "A", Amount: 9000, CostAmount: 10000, HoldingGain: -1000},
		{Code: "B", Amount: 32000, CostAmount: 30000, HoldingGain: 2000},
	}
	// (-1000 + 2000) / 40000 = +2.5%
	res := Evaluate(Inputs{
		Rule:     gainRule(domain.MetricPortfolioGainPct, domain.ComparatorGT, 2, ""),
		Holdings: holdings,
	})
	if !res.Triggered || !approxEq(res.Observed, 2.5) {
		t.Fatalf("expected +2.5%%: %+v", res)
	}
	if !strings.Contains(res.Message, "组合持有收益率 2.50%") {
		t.Fatalf("message = %q", res.Message)
	}
}

func TestEvalPortfolioGainPctIgnoresHoldingsWithoutCost(t *testing.T) {
	holdings := []domain.Holding{
		{Code: "A", Amount: 9000, CostAmount: 10000, HoldingGain: -2000},
		// No cost recorded: it must not dilute the denominator into a smaller loss.
		{Code: "B", Amount: 90000},
	}
	res := Evaluate(Inputs{
		Rule:     gainRule(domain.MetricPortfolioGainPct, domain.ComparatorLT, -15, ""),
		Holdings: holdings,
	})
	if !res.Triggered || !approxEq(res.Observed, -20) {
		t.Fatalf("expected -20%% over the positions that have a cost: %+v", res)
	}
	if !strings.Contains(res.Message, "1 个持仓未记录成本") {
		t.Fatalf("message should say what it left out: %q", res.Message)
	}
}

func TestEvalPortfolioGainPctNeedsAtLeastOneCost(t *testing.T) {
	res := Evaluate(Inputs{
		Rule:     gainRule(domain.MetricPortfolioGainPct, domain.ComparatorLT, -15, ""),
		Holdings: []domain.Holding{{Code: "A", Amount: 9000}},
	})
	if res.Triggered {
		t.Fatalf("must not fire with no cost anywhere: %+v", res)
	}
	if !strings.Contains(res.Message, "成本") {
		t.Fatalf("message = %q", res.Message)
	}
}

func TestGainMetricsAreValidAndScoped(t *testing.T) {
	if !domain.MetricHoldingGainPct.Valid() || !domain.MetricPortfolioGainPct.Valid() {
		t.Fatal("the new metrics must be accepted by validation")
	}
	if !domain.MetricHoldingGainPct.RequiresCode() {
		t.Fatal("a per-holding gain rule needs a code")
	}
	if domain.MetricPortfolioGainPct.RequiresCode() {
		t.Fatal("a portfolio-wide gain rule must not demand a code")
	}
}
