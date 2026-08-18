package domain

import "testing"

// The mix can compute a concentration nobody chose, but nothing was watching it:
// alerts covered price, drawdown and return, and a book that drifts to 45% in one
// industry over three months does so silently.
func TestIndustryTopWeightIsAValidAlertMetric(t *testing.T) {
	if !MetricIndustryTopWeightPct.Valid() {
		t.Fatal("industry_top_weight_pct 应当是合法指标")
	}
	// It is about the whole book, so a code would be meaningless.
	if MetricIndustryTopWeightPct.RequiresCode() {
		t.Fatal("行业集中度是整本账的指标，不应要求填代码")
	}
}

func mixWith(total, classified float64, slices ...IndustrySlice) IndustryMix {
	return IndustryMix{TotalAmount: total, ClassifiedAmount: classified, Slices: slices}
}

func TestTopIndustryNamesTheBiggestSlice(t *testing.T) {
	mix := mixWith(10000, 9000,
		IndustrySlice{Industry: "银行Ⅱ", Amount: 3000, WeightPct: 30},
		IndustrySlice{Industry: "白酒Ⅱ", Amount: 6000, WeightPct: 60},
	)

	top, ok := TopIndustry(mix)
	if !ok {
		t.Fatal("应当能找出最大行业")
	}
	if top.Industry != "白酒Ⅱ" || top.WeightPct != 60 {
		t.Fatalf("top = %+v", top)
	}
}

// This is the trap the whole metric turns on. Weights are over the whole holdings
// total, so a classifier that is down puts everything in "uncategorized" and the
// largest slice reads 0% — a "超过 25% 就告警" rule then goes permanently quiet
// instead of failing loudly. A silent alert is worse than none.
func TestTopIndustryRefusesToAnswerWhenCoverageIsTooLow(t *testing.T) {
	mix := mixWith(10000, 1000, IndustrySlice{Industry: "白酒Ⅱ", Amount: 1000, WeightPct: 10})

	if _, ok := TopIndustry(mix); ok {
		t.Fatal("覆盖率过低时不应给出最大行业——0% 会让告警永远不响")
	}
}

func TestTopIndustryRefusesToAnswerWithNoSlices(t *testing.T) {
	if _, ok := TopIndustry(mixWith(10000, 10000)); ok {
		t.Fatal("没有任何行业切片时没有最大行业可言")
	}
}

// A book holding nothing has no denominator; dividing by it would produce NaN.
func TestTopIndustryRefusesToAnswerForAnEmptyBook(t *testing.T) {
	if _, ok := TopIndustry(mixWith(0, 0, IndustrySlice{Industry: "白酒Ⅱ", WeightPct: 100})); ok {
		t.Fatal("空账没有行业集中度")
	}
}
