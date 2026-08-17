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

// The Recent series comes from the market cache, which is written by whatever
// last refreshed quotes — usually a dashboard visit seconds earlier. So a 涨跌幅
// rule was comparing two prices minutes apart and effectively never fired: the
// user set 跌超 3% and got nothing on a -4% day. When the source reports today's
// move, use that.
func TestEvaluatePrefersTheSourceReportedChangeOverTwoCacheRows(t *testing.T) {
	rule := domain.AlertRule{Metric: domain.MetricHoldingPricePct, Comparator: domain.ComparatorLT, Threshold: -3, Code: "110011"}

	// Two cache rows 30 seconds apart show -0.1%; the fund reports -4.2% today.
	in := Inputs{Rule: rule, Recent: map[string][]float64{"110011": {4.095, 4.099}}, Reported: map[string]float64{"110011": -4.2}}
	res := Evaluate(in)
	if !res.Triggered || !approx(res.Observed, -4.2) {
		t.Fatalf("expected the reported -4.2%% to fire against -3%%, got %+v", res)
	}

	// A single observation is enough now, where it used to be 数据不足.
	single := Inputs{Rule: rule, Recent: map[string][]float64{"110011": {4.095}}, Reported: map[string]float64{"110011": -4.2}}
	if !Evaluate(single).Triggered {
		t.Fatalf("one cached quote carrying today's move is enough: %+v", Evaluate(single))
	}

	// Without a reported move the two-observation fallback still applies.
	fallback := Inputs{Rule: rule, Recent: map[string][]float64{"110011": {95, 100}}}
	if res := Evaluate(fallback); !res.Triggered || !approx(res.Observed, -5) {
		t.Fatalf("expected the cache delta as fallback, got %+v", res)
	}

	// A non-finite reported value must not fire, and must not mask the cache.
	bad := Inputs{Rule: rule, Recent: map[string][]float64{"110011": {95, 100}}, Reported: map[string]float64{"110011": math.NaN()}}
	if res := Evaluate(bad); !approx(res.Observed, -5) {
		t.Fatalf("expected NaN to be ignored in favour of the cache, got %+v", res)
	}
}

func TestEvaluatePortfolioPctUsesTheReportedMovePerHolding(t *testing.T) {
	rule := domain.AlertRule{Metric: domain.MetricPortfolioPricePct, Comparator: domain.ComparatorLT, Threshold: -0.5}
	in := Inputs{
		Rule:     rule,
		Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}, {Code: "MSFT", Amount: 300}},
		// AAPL only has one cached row, so before this it was skipped entirely
		// and the weighted average was MSFT's alone.
		Recent:   map[string][]float64{"AAPL": {90}, "MSFT": {102, 100}},
		Reported: map[string]float64{"AAPL": -10},
	}
	res := Evaluate(in)
	if !res.Triggered || !approx(res.Observed, -1.0) {
		t.Fatalf("expected the weighted -1%% from both holdings, got %+v", res)
	}
}

// The weighted move is over the holdings that had a quote, and nothing said so.
// One tradable name out of ten could report "组合加权涨跌幅 -8%" as if it
// described the whole book — and this message is what lands in an email, where
// there is nothing else to check it against. The gain-based rule already says
// how many it left out; this one has the same denominator problem.
func TestEvaluate_PortfolioPricePct_SaysHowManyHoldingsHadNoQuote(t *testing.T) {
	rule := domain.AlertRule{Metric: domain.MetricPortfolioPricePct, Comparator: domain.ComparatorLT, Threshold: -0.5}
	in := Inputs{
		Rule: rule,
		Holdings: []domain.Holding{
			{Code: "AAPL", Amount: 100},
			{Code: "MSFT", Amount: 900},
			{Code: "005827", Amount: 9000},
		},
		Recent: map[string][]float64{"AAPL": {90.0, 100.0}, "MSFT": {90.0, 100.0}},
	}

	res := Evaluate(in)
	if !res.Triggered {
		t.Fatalf("expected a trigger, got %+v", res)
	}
	if !strings.Contains(res.Message, "2 个持仓") && !strings.Contains(res.Message, "1 个持仓") {
		t.Fatalf("message does not state what it left out: %q", res.Message)
	}
	// The one that was skipped is 90% of the book; the reader has to be able to
	// tell that the figure covers a tenth of it.
	if !strings.Contains(res.Message, "未计入") {
		t.Fatalf("message does not say the missing holdings were excluded: %q", res.Message)
	}
}

// Nothing missing, nothing to apologise for: the common case stays a clean line.
func TestEvaluate_PortfolioPricePct_SaysNothingWhenEveryHoldingHadAQuote(t *testing.T) {
	rule := domain.AlertRule{Metric: domain.MetricPortfolioPricePct, Comparator: domain.ComparatorLT, Threshold: -0.5}
	in := Inputs{
		Rule:     rule,
		Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}},
		Recent:   map[string][]float64{"AAPL": {90.0, 100.0}},
	}

	if strings.Contains(Evaluate(in).Message, "未计入") {
		t.Fatalf("nothing was left out: %q", Evaluate(in).Message)
	}
}
