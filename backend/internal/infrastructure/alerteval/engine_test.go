package alerteval

import (
	"math"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestEvaluate_HoldingPriceAbs(t *testing.T) {
	rule := domain.AlertRule{Metric: domain.MetricHoldingPriceAbs, Comparator: domain.ComparatorLT, Threshold: 150, Code: "AAPL"}
	in := Inputs{Rule: rule, Recent: map[string][]float64{"AAPL": {148.0, 152.0}}}

	res := Evaluate(in)
	if !res.Triggered {
		t.Fatalf("expected trigger (148 < 150), got %+v", res)
	}
	if !approx(res.Observed, 148.0) {
		t.Fatalf("expected observed 148, got %v", res.Observed)
	}

	// Not triggered when price above threshold
	in2 := Inputs{Rule: rule, Recent: map[string][]float64{"AAPL": {155.0}}}
	if Evaluate(in2).Triggered {
		t.Fatal("expected no trigger when price above threshold")
	}
}

func TestEvaluate_HoldingPricePct(t *testing.T) {
	// dropped from 100 to 95 => -5%
	rule := domain.AlertRule{Metric: domain.MetricHoldingPricePct, Comparator: domain.ComparatorLT, Threshold: -2, Code: "AAPL"}
	in := Inputs{Rule: rule, Recent: map[string][]float64{"AAPL": {95.0, 100.0}}}
	res := Evaluate(in)
	if !res.Triggered {
		t.Fatalf("expected trigger (-5%% < -2%%), got %+v", res)
	}
	if !approx(res.Observed, -5.0) {
		t.Fatalf("expected observed -5, got %v", res.Observed)
	}

	// rose 3% => not triggered for lt -2
	in2 := Inputs{Rule: rule, Recent: map[string][]float64{"AAPL": {103.0, 100.0}}}
	if Evaluate(in2).Triggered {
		t.Fatal("expected no trigger on +3% with lt -2")
	}

	// insufficient data => not triggered
	in3 := Inputs{Rule: rule, Recent: map[string][]float64{"AAPL": {100.0}}}
	if Evaluate(in3).Triggered {
		t.Fatal("expected no trigger with a single observation")
	}
}

func TestEvaluate_PortfolioPricePct(t *testing.T) {
	// AAPL weight 100, -10% ; MSFT weight 300, +2% => weighted = (100*-10 + 300*2)/400 = (-1000+600)/400 = -1
	rule := domain.AlertRule{Metric: domain.MetricPortfolioPricePct, Comparator: domain.ComparatorLT, Threshold: -0.5}
	in := Inputs{
		Rule:     rule,
		Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}, {Code: "MSFT", Amount: 300}},
		Recent: map[string][]float64{
			"AAPL": {90.0, 100.0},
			"MSFT": {102.0, 100.0},
		},
	}
	res := Evaluate(in)
	if !res.Triggered {
		t.Fatalf("expected trigger (-1%% < -0.5%%), got %+v", res)
	}
	if !approx(res.Observed, -1.0) {
		t.Fatalf("expected weighted -1.0, got %v", res.Observed)
	}
}

func TestEvaluate_PortfolioPricePct_NoData(t *testing.T) {
	rule := domain.AlertRule{Metric: domain.MetricPortfolioPricePct, Comparator: domain.ComparatorLT, Threshold: -0.5}
	in := Inputs{Rule: rule, Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}}, Recent: map[string][]float64{"AAPL": {100.0}}}
	if Evaluate(in).Triggered {
		t.Fatal("expected no trigger when no holding has two observations")
	}
}

func TestEvaluate_UsesTheHoldingLabelInMessages(t *testing.T) {
	// A notification that reads "110011 现价 …" makes the reader look the code
	// up; the holding already has a name.
	rule := domain.AlertRule{Metric: domain.MetricHoldingPriceAbs, Comparator: domain.ComparatorLT, Threshold: 10, Code: "110011"}
	in := Inputs{Rule: rule, Label: "易方达优质精选混合", Recent: map[string][]float64{"110011": {4.05}}}

	res := Evaluate(in)
	if !strings.Contains(res.Message, "易方达优质精选混合(110011)") {
		t.Fatalf("expected the labelled code, got %q", res.Message)
	}
}

func TestEvaluate_FallsBackToTheBareCodeWithoutALabel(t *testing.T) {
	rule := domain.AlertRule{Metric: domain.MetricHoldingPricePct, Comparator: domain.ComparatorLT, Threshold: -2, Code: "AAPL"}
	in := Inputs{Rule: rule, Recent: map[string][]float64{"AAPL": {95, 100}}}
	if msg := Evaluate(in).Message; !strings.HasPrefix(msg, "AAPL ") {
		t.Fatalf("expected the bare code, got %q", msg)
	}
}

func TestEvaluate_LabelsTheNoDataMessagesToo(t *testing.T) {
	rule := domain.AlertRule{Metric: domain.MetricHoldingPriceAbs, Comparator: domain.ComparatorLT, Threshold: 10, Code: "110011"}
	in := Inputs{Rule: rule, Label: "易方达优质精选混合"}
	if msg := Evaluate(in).Message; !strings.Contains(msg, "易方达优质精选混合(110011)") {
		t.Fatalf("expected the labelled code in the no-data message, got %q", msg)
	}
}

// An alert that fires on garbage is worse than one that stays quiet: it trains
// the user to ignore alerts. These pin "no data / bad data → no trigger".
func TestEvaluateNeverFiresOnNonFiniteNumbers(t *testing.T) {
	inf := math.Inf(1)
	nan := math.NaN()

	for _, tc := range []struct {
		name   string
		recent map[string][]float64
	}{
		{"NaN latest price", map[string][]float64{"AAPL": {nan, 100}}},
		{"infinite latest price", map[string][]float64{"AAPL": {inf, 100}}},
		{"NaN previous price", map[string][]float64{"AAPL": {100, nan}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := Evaluate(Inputs{
				Rule: domain.AlertRule{
					Metric: domain.MetricHoldingPricePct, Code: "AAPL",
					Comparator: domain.ComparatorLT, Threshold: -5,
				},
				Recent: tc.recent,
			})
			if res.Triggered {
				t.Fatalf("fired on %s: %+v", tc.name, res)
			}
		})
	}
}

func TestEvaluateHandlesAThresholdExactlyOnTheBoundary(t *testing.T) {
	// Comparators are strict: at exactly the threshold, nothing fires.
	res := Evaluate(Inputs{
		Rule: domain.AlertRule{
			Metric: domain.MetricHoldingPriceAbs, Code: "AAPL",
			Comparator: domain.ComparatorLT, Threshold: 100,
		},
		Recent: map[string][]float64{"AAPL": {100}},
	})
	if res.Triggered {
		t.Fatalf("100 < 100 should not fire: %+v", res)
	}
	if res.Observed != 100 {
		t.Fatalf("observed = %v, want 100", res.Observed)
	}
}

func TestEvaluatePortfolioIgnoresPositionsWithoutTwoObservations(t *testing.T) {
	res := Evaluate(Inputs{
		Rule: domain.AlertRule{
			Metric: domain.MetricPortfolioPricePct, Comparator: domain.ComparatorLT, Threshold: -1,
		},
		Holdings: []domain.Holding{
			{Code: "A", Amount: 9000}, // only one observation: must not count
			{Code: "B", Amount: 1000}, // -10%
		},
		Recent: map[string][]float64{
			"A": {50},
			"B": {90, 100},
		},
	})
	// Weighted over B alone, not diluted by A's missing data.
	if !res.Triggered {
		t.Fatalf("expected -10%% to trip a -1%% threshold: %+v", res)
	}
	if res.Observed < -10.001 || res.Observed > -9.999 {
		t.Fatalf("observed = %v, want -10 (A must not dilute it)", res.Observed)
	}
}

func TestEvaluateSaysSoForAMetricItCannotHandle(t *testing.T) {
	// Drawdown is evaluated by the service (it needs the performance series),
	// so the pure engine can't do it — but a silent empty result is how a rule
	// ends up permanently quiet with no explanation.
	res := Evaluate(Inputs{
		Rule: domain.AlertRule{Metric: domain.MetricPortfolioDrawdownPct, Comparator: domain.ComparatorLT},
	})
	if res.Triggered {
		t.Fatal("an unsupported metric must not fire")
	}
	if res.Message == "" {
		t.Fatal("an unsupported metric should say why nothing happened")
	}
}
