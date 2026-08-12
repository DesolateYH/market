package domain

import (
	"math"
	"strings"
	"testing"
	"time"
)

func fundPortfolio(code, reportDate string, lines ...FundHolding) FundPortfolio {
	return FundPortfolio{FundCode: code, ReportDate: reportDate, Holdings: lines}
}

func line(stockCode, stockName string, weight float64) FundHolding {
	return FundHolding{StockCode: stockCode, StockName: stockName, WeightPct: weight}
}

func TestLookThroughSumsAStockAcrossFunds(t *testing.T) {
	holdings := []Holding{
		{Code: "110022", Amount: 10000},
		{Code: "005827", Amount: 10000},
	}
	// Each fund also discloses a name of its own, so both clear the coverage
	// floor the way a real equity fund's top ten does.
	disclosures := map[string]FundPortfolio{
		"110022": fundPortfolio("110022", "2026-06-30", line("600519", "贵州茅台", 10), line("000858", "五粮液", 35)),
		"005827": fundPortfolio("005827", "2026-06-30", line("600519", "贵州茅台", 8), line("300750", "宁德时代", 35)),
	}

	result := LookThrough(holdings, disclosures, nil, time.Date(2026, 8, 12, 0, 0, 0, 0, time.UTC))

	var got *LookThroughStock
	for i := range result.Stocks {
		if result.Stocks[i].StockCode == "600519" {
			got = &result.Stocks[i]
		}
	}
	if got == nil {
		t.Fatalf("未找到穿透后的贵州茅台，得到 %+v", result.Stocks)
	}
	// 10000*10% + 10000*8% = 1800, over a 20000 portfolio = 9%.
	if math.Abs(got.Amount-1800) > 0.001 {
		t.Fatalf("穿透金额期望 1800，得到 %.4f", got.Amount)
	}
	if math.Abs(got.WeightPct-9) > 0.001 {
		t.Fatalf("穿透权重期望 9%%，得到 %.4f", got.WeightPct)
	}
	if len(got.ViaFunds) != 2 {
		t.Fatalf("期望经由 2 只基金，得到 %v", got.ViaFunds)
	}
}

// A fund with no disclosure must not quietly shrink the coverage denominator's
// numerator while staying in its denominator: coverage has to describe what was
// actually seen, and the money that was not seen has to be listed by name.
func TestLookThroughKeepsUndisclosedFundsOutOfCoverage(t *testing.T) {
	holdings := []Holding{
		{Code: "110022", Amount: 10000},
		{Code: "999999", Name: "查不到的基金", Amount: 30000},
	}
	disclosures := map[string]FundPortfolio{
		"110022": fundPortfolio("110022", "2026-06-30", line("600519", "贵州茅台", 50)),
	}

	result := LookThrough(holdings, disclosures, map[string]string{"999999": "上游未返回"}, time.Now())

	if math.Abs(result.TotalAmount-40000) > 0.001 {
		t.Fatalf("组合总额期望 40000，得到 %.2f", result.TotalAmount)
	}
	if math.Abs(result.CoveredAmount-10000) > 0.001 {
		t.Fatalf("已覆盖金额期望 10000，得到 %.2f", result.CoveredAmount)
	}
	if math.Abs(result.WeightedCoveragePct-50) > 0.001 {
		t.Fatalf("加权覆盖率应只对已覆盖金额算，期望 50%%，得到 %.2f", result.WeightedCoveragePct)
	}
	if len(result.UncoveredFunds) != 1 || result.UncoveredFunds[0].Code != "999999" {
		t.Fatalf("未覆盖基金应被逐个列出，得到 %+v", result.UncoveredFunds)
	}
	if result.UncoveredFunds[0].Reason != "上游未返回" {
		t.Fatalf("未覆盖原因应原样带出，得到 %q", result.UncoveredFunds[0].Reason)
	}
	// The stock's weight is over the whole portfolio, not over the covered part:
	// 5000 of 40000. Dividing by the covered amount would report 50% and tell the
	// owner they are half in Moutai when they are an eighth in it.
	if math.Abs(result.Stocks[0].WeightPct-12.5) > 0.001 {
		t.Fatalf("穿透权重分母应是组合总额，期望 12.5%%，得到 %.2f", result.Stocks[0].WeightPct)
	}
}

func overlapFor(result LookThroughResult, a, b string) *FundOverlap {
	for i := range result.Overlaps {
		if result.Overlaps[i].FundA == a && result.Overlaps[i].FundB == b {
			return &result.Overlaps[i]
		}
	}
	return nil
}

func TestLookThroughOverlapIsTheSumOfTheSmallerWeights(t *testing.T) {
	holdings := []Holding{
		{Code: "A", Amount: 10000},
		{Code: "B", Amount: 10000},
		{Code: "C", Amount: 80000},
	}
	disclosures := map[string]FundPortfolio{
		"A": fundPortfolio("A", "2026-06-30", line("600519", "贵州茅台", 40), line("000858", "五粮液", 10)),
		"B": fundPortfolio("B", "2026-06-30", line("600519", "贵州茅台", 30), line("300750", "宁德时代", 20)),
		"C": fundPortfolio("C", "2026-06-30", line("601318", "中国平安", 50)),
	}

	result := LookThrough(holdings, disclosures, nil, time.Now())

	pair := overlapFor(result, "A", "B")
	if pair == nil {
		t.Fatalf("期望 A 与 B 有重叠记录，得到 %+v", result.Overlaps)
	}
	// Only 600519 is shared: min(40, 30) = 30. The two funds are 30% the same
	// position — measured on each fund's own net value, so how much of each fund
	// is held does not move the number.
	if math.Abs(pair.OverlapPct-30) > 0.001 {
		t.Fatalf("重叠度应是逐只取较小占比后累加，期望 30%%，得到 %.2f", pair.OverlapPct)
	}
	for _, overlap := range result.Overlaps {
		if overlap.FundA == overlap.FundB {
			t.Fatalf("基金不应与自己计算重叠：%+v", overlap)
		}
	}
}

// The case that made this metric necessary. Held amounts differ by 10x, but
// "are these two funds the same bet" is a property of the funds, not of the
// position sizes — the answer must not move when one is bought more of.
func TestLookThroughOverlapIgnoresHowMuchOfEachFundIsHeld(t *testing.T) {
	disclosures := map[string]FundPortfolio{
		"A": fundPortfolio("A", "2026-06-30", line("600519", "贵州茅台", 40), line("000858", "五粮液", 10)),
		"B": fundPortfolio("B", "2026-06-30", line("600519", "贵州茅台", 30), line("300750", "宁德时代", 20)),
	}
	even := LookThrough([]Holding{{Code: "A", Amount: 10000}, {Code: "B", Amount: 10000}}, disclosures, nil, time.Now())
	lopsided := LookThrough([]Holding{{Code: "A", Amount: 1000}, {Code: "B", Amount: 100000}}, disclosures, nil, time.Now())

	a, b := overlapFor(even, "A", "B"), overlapFor(lopsided, "A", "B")
	if a == nil || b == nil {
		t.Fatal("两种持仓比例下都应有重叠记录")
	}
	if math.Abs(a.OverlapPct-b.OverlapPct) > 0.001 {
		t.Fatalf("重叠度不应随持有比例变化：等额 %.2f%%，悬殊 %.2f%%", a.OverlapPct, b.OverlapPct)
	}
}

// A feeder fund discloses a rounding error of itself: its top ten are real
// lines but describe almost none of it. Letting them in drags the portfolio's
// coverage down and manufactures overlaps out of pocket change — a real
// 沪深300ETF联接 came back at 0.53% coverage and scored a 33% "overlap" with an
// equity fund under the old denominator.
func TestLookThroughRejectsFundsThatDiscloseAlmostNothing(t *testing.T) {
	holdings := []Holding{
		{Code: "110022", Amount: 30000},
		{Code: "000961", Name: "沪深300ETF联接", Amount: 50000},
	}
	disclosures := map[string]FundPortfolio{
		"110022": fundPortfolio("110022", "2026-06-30", line("600519", "贵州茅台", 60)),
		"000961": fundPortfolio("000961", "2026-06-30", line("600519", "贵州茅台", 0.53)),
	}

	result := LookThrough(holdings, disclosures, nil, time.Now())

	if len(result.UncoveredFunds) != 1 || result.UncoveredFunds[0].Code != "000961" {
		t.Fatalf("披露占比过低的基金应归入未穿透，得到 %+v", result.UncoveredFunds)
	}
	if !strings.Contains(result.UncoveredFunds[0].Reason, "联接基金") {
		t.Fatalf("原因应说清它为什么不可用，得到 %q", result.UncoveredFunds[0].Reason)
	}
	if math.Abs(result.CoveredAmount-30000) > 0.001 {
		t.Fatalf("它的金额不应算进已覆盖，期望 30000，得到 %.2f", result.CoveredAmount)
	}
	if math.Abs(result.WeightedCoveragePct-60) > 0.001 {
		t.Fatalf("加权覆盖率不应被它拖低，期望 60%%，得到 %.2f", result.WeightedCoveragePct)
	}
	if len(result.Overlaps) != 0 {
		t.Fatalf("它不应参与重叠计算，得到 %+v", result.Overlaps)
	}
}

func TestLookThroughKeepsFundsExactlyAtTheCoverageFloor(t *testing.T) {
	result := LookThrough(
		[]Holding{{Code: "A", Amount: 10000}},
		map[string]FundPortfolio{"A": fundPortfolio("A", "2026-06-30", line("600519", "贵州茅台", MinFundCoveragePct))},
		nil, time.Now())

	if len(result.UncoveredFunds) != 0 {
		t.Fatalf("恰好等于下限应被接受，得到 %+v", result.UncoveredFunds)
	}
}

func TestFundPortfolioCoverageIsTheSumOfDisclosedWeights(t *testing.T) {
	portfolio := fundPortfolio("110022", "2026-06-30",
		line("600519", "贵州茅台", 9.5),
		line("000858", "五粮液", 8.2),
	)
	if math.Abs(portfolio.CoveragePct()-17.7) > 0.001 {
		t.Fatalf("覆盖率期望 17.7%%，得到 %.4f", portfolio.CoveragePct())
	}
}

func TestFundPortfolioReportAgeRejectsUnparseableDates(t *testing.T) {
	portfolio := FundPortfolio{ReportDate: "不是日期"}
	if age := portfolio.ReportAgeDays(time.Now()); age != -1 {
		t.Fatalf("无法解析的报告期应返回 -1 而不是一个看起来正常的天数，得到 %d", age)
	}
}

func TestLookThroughWithNoDisclosuresHasNoEvidence(t *testing.T) {
	result := LookThrough([]Holding{{Code: "110022", Amount: 10000}}, nil, nil, time.Now())
	if result.HasEvidence() {
		t.Fatal("一份什么都没穿透到的结果不应报告有证据")
	}
	if len(result.Findings) != 0 {
		t.Fatalf("没有覆盖时不应产出体检结论，得到 %+v", result.Findings)
	}
}
