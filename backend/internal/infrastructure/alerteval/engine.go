package alerteval

import (
	"fmt"
	"math"

	"market-backend/internal/domain"
)

// Inputs is everything the pure engine needs to evaluate one rule.
//   - Recent maps a code to its recent prices, NEWEST FIRST (index 0 = latest).
//   - Holdings carries portfolio amounts for weighting portfolio-scope metrics.
type Inputs struct {
	Rule     domain.AlertRule
	Holdings []domain.Holding
	Recent   map[string][]float64
	// Reported is the move the market source itself gives for today, per code,
	// for the codes that have one. The cache the Recent series comes from is
	// written by whatever last refreshed quotes — often a dashboard visit
	// seconds earlier — so a two-row delta is a few-seconds move, not today's.
	Reported map[string]float64
	// Label is the holding's display name for the rule's code, so messages read
	// "易方达优质精选混合(110011) 现价 …" instead of a bare code. Optional.
	Label string
}

// subject is how a holding is named in a message.
func (in Inputs) subject() string {
	if in.Label == "" {
		return in.Rule.Code
	}
	return in.Label + "(" + in.Rule.Code + ")"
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
		// Drawdown is evaluated by the service (it needs the performance
		// series). Anything reaching here is a metric this engine cannot do —
		// say so, rather than returning a silent "did not fire" that leaves a
		// rule permanently quiet with no explanation.
		return Result{Message: fmt.Sprintf("指标 %q 无法在此评估", in.Rule.Metric)}
	}
}

func evalHoldingAbs(in Inputs) Result {
	prices := in.Recent[in.Rule.Code]
	if len(prices) < 1 {
		return Result{Message: fmt.Sprintf("%s 暂无行情数据", in.subject())}
	}
	now := prices[0]
	triggered := in.Rule.Comparator.Compare(now, in.Rule.Threshold)
	return Result{
		Triggered: triggered,
		Observed:  now,
		Message:   fmt.Sprintf("%s 现价 %.4g %s 阈值 %.4g", in.subject(), now, comparatorWord(in.Rule.Comparator), in.Rule.Threshold),
	}
}

func evalHoldingPct(in Inputs) Result {
	pct, ok, why := in.changePct(in.Rule.Code)
	if !ok {
		return Result{Message: fmt.Sprintf("%s %s", in.subject(), why)}
	}
	triggered := in.Rule.Comparator.Compare(pct, in.Rule.Threshold)
	return Result{
		Triggered: triggered,
		Observed:  pct,
		Message:   fmt.Sprintf("%s 涨跌幅 %.2f%% %s 阈值 %.2f%%", in.subject(), pct, comparatorWord(in.Rule.Comparator), in.Rule.Threshold),
	}
}

func evalPortfolioPct(in Inputs) Result {
	var weightedSum, totalWeight float64
	for _, h := range in.Holdings {
		pct, ok, _ := in.changePct(h.Code)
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

// changePct is the code's move today: what the source reported when it reported
// one, else the delta between the two most recent cached observations. The
// string is the reason when there is no usable value.
func (in Inputs) changePct(code string) (float64, bool, string) {
	if pct, present := in.Reported[code]; present && isFinite(pct) {
		return pct, true, ""
	}
	prices := in.Recent[code]
	if len(prices) < 2 {
		return 0, false, "数据不足（需要至少两次观测）"
	}
	pct, ok := pctChange(prices[0], prices[1])
	if !ok {
		return 0, false, "上一次价格为 0，无法计算涨跌幅"
	}
	return pct, true, ""
}

func isFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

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
