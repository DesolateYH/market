package domain

import "testing"

func TestDrawdownFromRecentHigh(t *testing.T) {
	trend := []FundNetValuePoint{
		{Date: "2026-07-01", NetValue: 1.00},
		{Date: "2026-07-02", NetValue: 1.20},
		{Date: "2026-07-03", NetValue: 1.08},
	}
	dd, ok := DrawdownFromRecentHigh(trend)
	if !ok {
		t.Fatal("expected ok for a real trend")
	}
	if dd != -10.0 {
		t.Fatalf("expected -10.0 (1.08 vs 1.20 high), got %v", dd)
	}
}

func TestDrawdownFromRecentHighAtTheHighIsZero(t *testing.T) {
	trend := []FundNetValuePoint{
		{Date: "2026-07-01", NetValue: 1.00},
		{Date: "2026-07-02", NetValue: 1.30},
	}
	dd, ok := DrawdownFromRecentHigh(trend)
	if !ok || dd != 0 {
		t.Fatalf("expected 0 at the high, got %v ok=%v", dd, ok)
	}
}

func TestDrawdownFromRecentHighUnknownWhenCurveMissing(t *testing.T) {
	cases := map[string][]FundNetValuePoint{
		"nil":          nil,
		"single point": {{Date: "2026-07-01", NetValue: 1.0}},
		"all zero":     {{NetValue: 0}, {NetValue: 0}},
		"last zero":    {{NetValue: 1.2}, {NetValue: 0}},
	}
	for name, trend := range cases {
		if _, ok := DrawdownFromRecentHigh(trend); ok {
			t.Fatalf("%s: expected ok=false", name)
		}
	}
}
