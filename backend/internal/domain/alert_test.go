package domain

import (
	"math"
	"strings"
	"testing"
)

func TestAlertMetricValid(t *testing.T) {
	for _, m := range []AlertMetric{MetricHoldingPriceAbs, MetricHoldingPricePct, MetricPortfolioPricePct, MetricPortfolioDrawdownPct} {
		if !m.Valid() {
			t.Fatalf("expected %q valid", m)
		}
	}
	if AlertMetric("bogus").Valid() {
		t.Fatal("bogus metric should be invalid")
	}
}

func TestAlertMetricRequiresCode(t *testing.T) {
	if !MetricHoldingPriceAbs.RequiresCode() || !MetricHoldingPricePct.RequiresCode() {
		t.Fatal("holding metrics require a code")
	}
	if MetricPortfolioPricePct.RequiresCode() {
		t.Fatal("portfolio metric must not require a code")
	}
	if MetricPortfolioDrawdownPct.RequiresCode() {
		t.Fatal("portfolio_drawdown_pct must not require a code")
	}
}

func TestComparatorValidAndCompare(t *testing.T) {
	if !ComparatorGT.Valid() || !ComparatorLT.Valid() || Comparator("x").Valid() {
		t.Fatal("comparator validity wrong")
	}
	if !ComparatorGT.Compare(5, 3) || ComparatorGT.Compare(3, 5) {
		t.Fatal("gt compare wrong")
	}
	if !ComparatorLT.Compare(3, 5) || ComparatorLT.Compare(5, 3) {
		t.Fatal("lt compare wrong")
	}
}

func TestValidateAlertRule(t *testing.T) {
	base := AlertRule{PortfolioID: "p1", Name: "r", Metric: MetricHoldingPriceAbs, Comparator: ComparatorLT, Code: "AAPL"}
	if err := ValidateAlertRule(base); err != nil {
		t.Fatalf("expected valid, got %v", err)
	}
	if err := ValidateAlertRule(AlertRule{PortfolioID: "p1", Name: "", Metric: MetricHoldingPriceAbs, Comparator: ComparatorLT, Code: "AAPL"}); err == nil {
		t.Fatal("blank name should fail")
	}
	if err := ValidateAlertRule(AlertRule{PortfolioID: "  ", Name: "r", Metric: MetricHoldingPriceAbs, Comparator: ComparatorLT, Code: "AAPL"}); err == nil {
		t.Fatal("blank portfolio_id should fail")
	}
	if err := ValidateAlertRule(AlertRule{PortfolioID: "p1", Name: "r", Metric: "bogus", Comparator: ComparatorLT}); err == nil {
		t.Fatal("bad metric should fail")
	}
	if err := ValidateAlertRule(AlertRule{PortfolioID: "p1", Name: "r", Metric: MetricHoldingPriceAbs, Comparator: "x", Code: "AAPL"}); err == nil {
		t.Fatal("bad comparator should fail")
	}
	if err := ValidateAlertRule(AlertRule{PortfolioID: "p1", Name: "r", Metric: MetricHoldingPriceAbs, Comparator: ComparatorLT, Code: ""}); err == nil {
		t.Fatal("holding metric without code should fail")
	}
}

func TestValidateAlertRuleRejectsANonNumericThreshold(t *testing.T) {
	// A NaN threshold compares false against every observation, so the rule sits
	// in the list looking enabled and never fires. validateAlertPatch has rejected
	// this since the assistant learned to edit thresholds; the create paths — the
	// form, the assistant's create_alert, and a restored backup — did not.
	base := AlertRule{PortfolioID: "p1", Name: "r", Metric: MetricHoldingPriceAbs, Comparator: ComparatorLT, Code: "AAPL"}
	for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		rule := base
		rule.Threshold = bad
		err := ValidateAlertRule(rule)
		if err == nil {
			t.Fatalf("threshold %v should be rejected", bad)
		}
		if !strings.Contains(err.Error(), "阈值") {
			t.Fatalf("threshold %v: message should name 阈值, got %v", bad, err)
		}
	}
	// Zero and negatives are ordinary thresholds — a stop-loss is written as -15 —
	// so the guard must reject only the values that are not numbers.
	for _, good := range []float64{0, -15, -0.0001, 1e12} {
		rule := base
		rule.Threshold = good
		if err := ValidateAlertRule(rule); err != nil {
			t.Fatalf("threshold %v should be accepted, got %v", good, err)
		}
	}
}

func TestQuotePrice(t *testing.T) {
	if p, ok := QuotePrice(AssetQuote{Price: 190.5}); !ok || p != 190.5 {
		t.Fatalf("expected Price preferred, got %v %v", p, ok)
	}
	if p, ok := QuotePrice(AssetQuote{Close: 12.3}); !ok || p != 12.3 {
		t.Fatalf("expected Close fallback, got %v %v", p, ok)
	}
	if p, ok := QuotePrice(AssetQuote{NetValue: "1.2345"}); !ok || p != 1.2345 {
		t.Fatalf("expected NetValue parse, got %v %v", p, ok)
	}
	if _, ok := QuotePrice(AssetQuote{}); ok {
		t.Fatal("empty quote should have no price")
	}
}

func TestValidateAlertRuleMessagesAreInTheUILanguage(t *testing.T) {
	// The alert form renders these verbatim next to Chinese labels.
	cases := []struct {
		rule AlertRule
		want string
	}{
		{AlertRule{PortfolioID: "p1", Metric: MetricPortfolioPricePct, Comparator: ComparatorLT}, "请填写规则名称"},
		{AlertRule{Name: "r", Metric: MetricPortfolioPricePct, Comparator: ComparatorLT}, "请选择组合"},
		{AlertRule{Name: "r", PortfolioID: "p1", Metric: MetricHoldingPriceAbs, Comparator: ComparatorLT}, "需要填写标的代码"},
	}
	for _, tc := range cases {
		err := ValidateAlertRule(tc.rule)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("expected %q, got %v", tc.want, err)
		}
	}
}
