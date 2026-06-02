package alerteval

import (
	"fmt"

	"market-backend/internal/domain"
)

// Inputs is everything the pure engine needs to evaluate one rule.
//   - Recent maps a code to its recent prices, NEWEST FIRST (index 0 = latest).
//   - Holdings carries portfolio amounts for weighting portfolio-scope metrics.
type Inputs struct {
	Rule     domain.AlertRule
	Holdings []domain.Holding
	Recent   map[string][]float64
}

// Result is the outcome of evaluating a rule.
type Result struct {
	Triggered bool
	Observed  float64
	Message   string
}

// Evaluate applies the rule's metric to the inputs and reports whether it fires.
// Insufficient data (missing prices / too few observations) yields Triggered=false.
func Evaluate(in Inputs) Result {
	switch in.Rule.Metric {
	case domain.MetricHoldingPriceAbs:
		return evalHoldingAbs(in)
	case domain.MetricHoldingPricePct:
		return evalHoldingPct(in)
	case domain.MetricPortfolioPricePct:
		return evalPortfolioPct(in)
	default:
		return Result{}
	}
}

func evalHoldingAbs(in Inputs) Result {
	prices := in.Recent[in.Rule.Code]
	if len(prices) < 1 {
		return Result{Message: fmt.Sprintf("%s 暂无行情数据", in.Rule.Code)}
	}
	now := prices[0]
	triggered := in.Rule.Comparator.Compare(now, in.Rule.Threshold)
	return Result{
		Triggered: triggered,
		Observed:  now,
		Message:   fmt.Sprintf("%s 现价 %.4g %s 阈值 %.4g", in.Rule.Code, now, comparatorWord(in.Rule.Comparator), in.Rule.Threshold),
	}
}

func evalHoldingPct(in Inputs) Result {
	prices := in.Recent[in.Rule.Code]
	if len(prices) < 2 {
		return Result{Message: fmt.Sprintf("%s 数据不足（需要至少两次观测）", in.Rule.Code)}
	}
	pct, ok := pctChange(prices[0], prices[1])
	if !ok {
		return Result{Message: fmt.Sprintf("%s 上一次价格为 0，无法计算涨跌幅", in.Rule.Code)}
	}
	triggered := in.Rule.Comparator.Compare(pct, in.Rule.Threshold)
	return Result{
		Triggered: triggered,
		Observed:  pct,
		Message:   fmt.Sprintf("%s 涨跌幅 %.2f%% %s 阈值 %.2f%%", in.Rule.Code, pct, comparatorWord(in.Rule.Comparator), in.Rule.Threshold),
	}
}

func evalPortfolioPct(in Inputs) Result {
	var weightedSum, totalWeight float64
	for _, h := range in.Holdings {
		prices := in.Recent[h.Code]
		if len(prices) < 2 {
			continue
		}
		pct, ok := pctChange(prices[0], prices[1])
		if !ok {
			continue
		}
		weightedSum += h.Amount * pct
		totalWeight += h.Amount
	}
	if totalWeight == 0 {
		return Result{Message: "组合内暂无可比较的两次行情观测"}
	}
	observed := weightedSum / totalWeight
	triggered := in.Rule.Comparator.Compare(observed, in.Rule.Threshold)
	return Result{
		Triggered: triggered,
		Observed:  observed,
		Message:   fmt.Sprintf("组合加权涨跌幅 %.2f%% %s 阈值 %.2f%%", observed, comparatorWord(in.Rule.Comparator), in.Rule.Threshold),
	}
}

func pctChange(now, prev float64) (float64, bool) {
	if prev == 0 {
		return 0, false
	}
	return (now - prev) / prev * 100, true
}

func comparatorWord(c domain.Comparator) string {
	if c == domain.ComparatorLT {
		return "低于"
	}
	return "高于"
}
