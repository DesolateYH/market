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
	case domain.MetricHoldingGainPct:
		return evalHoldingGainPct(in)
	case domain.MetricPortfolioGainPct:
		return evalPortfolioGainPct(in)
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

// evalPortfolioPct is the book's move today, weighted by position size.
//
// Holdings with no usable quote are left out of both sides — averaging them in
// at zero would dilute a real move — and the message says how many, the same way
// the gain-based rule does. Without that, one tradable name out of ten reports
// "组合加权涨跌幅 -8%" as if it described the whole book, and this message is
// what lands in an email, where there is nothing else to check it against.
func evalPortfolioPct(in Inputs) Result {
	var weightedSum, totalWeight, missingAmount float64
	missing := 0
	for _, h := range in.Holdings {
		pct, ok, _ := in.changePct(h.Code)
		if !ok {
			missing++
			missingAmount += h.Amount
			continue
		}
		weightedSum += h.Amount * pct
		totalWeight += h.Amount
	}
	if totalWeight == 0 {
		return Result{Message: "组合内暂无可比较的两次行情观测"}
	}
	observed := weightedSum / totalWeight
	message := fmt.Sprintf("组合加权涨跌幅 %.2f%% %s 阈值 %.2f%%", observed, comparatorWord(in.Rule.Comparator), in.Rule.Threshold)
	if missing > 0 {
		// The share of money left out, not just the count: two skipped holdings
		// are a footnote at 3% of the book and the whole story at 90%.
		message += fmt.Sprintf("（%d 个持仓暂无行情，未计入，占持仓金额 %.0f%%）",
			missing, missingAmount/(totalWeight+missingAmount)*100)
	}
	return Result{
		Triggered: in.Rule.Comparator.Compare(observed, in.Rule.Threshold),
		Observed:  observed,
		Message:   message,
	}
}

// evalHoldingGainPct is the position's return against its own cost — a stop-loss
// or take-profit. It reads the amounts the user recorded, so it needs no quote:
// "down 15% since I bought" does not depend on today's price move.
func evalHoldingGainPct(in Inputs) Result {
	for _, h := range in.Holdings {
		if h.Code != in.Rule.Code {
			continue
		}
		if h.CostAmount <= 0 {
			return Result{Message: fmt.Sprintf("%s 未记录成本，无法计算持有收益率", in.subject())}
		}
		pct := h.HoldingGain / h.CostAmount * 100
		if !isFinite(pct) {
			return Result{Message: fmt.Sprintf("%s 的成本或收益数据异常", in.subject())}
		}
		return Result{
			Triggered: in.Rule.Comparator.Compare(pct, in.Rule.Threshold),
			Observed:  pct,
			Message: fmt.Sprintf("%s 持有收益率 %.2f%% %s 阈值 %.2f%%",
				in.subject(), pct, comparatorWord(in.Rule.Comparator), in.Rule.Threshold),
		}
	}
	return Result{Message: fmt.Sprintf("组合中没有持仓 %s", in.Rule.Code)}
}

// evalPortfolioGainPct is the whole book's return against its cost. Positions
// with no recorded cost are left out of both sides rather than counted at zero
// gain, which would dilute a real loss; the message says how many.
func evalPortfolioGainPct(in Inputs) Result {
	var gain, cost float64
	missing := 0
	for _, h := range in.Holdings {
		if h.CostAmount <= 0 {
			missing++
			continue
		}
		gain += h.HoldingGain
		cost += h.CostAmount
	}
	if cost <= 0 {
		return Result{Message: "组合内没有记录成本的持仓，无法计算持有收益率"}
	}
	pct := gain / cost * 100
	if !isFinite(pct) {
		return Result{Message: "组合的成本或收益数据异常"}
	}
	message := fmt.Sprintf("组合持有收益率 %.2f%% %s 阈值 %.2f%%",
		pct, comparatorWord(in.Rule.Comparator), in.Rule.Threshold)
	if missing > 0 {
		message += fmt.Sprintf("（%d 个持仓未记录成本，未计入）", missing)
	}
	return Result{
		Triggered: in.Rule.Comparator.Compare(pct, in.Rule.Threshold),
		Observed:  pct,
		Message:   message,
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
