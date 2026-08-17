package domain

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// XRaySeverity is how loudly a finding should be shown. There is no "error"
// level: none of these are wrong, they are shapes the portfolio has that its
// owner may not know about.
type XRaySeverity string

const (
	XRaySeverityInfo    XRaySeverity = "info"
	XRaySeverityWarning XRaySeverity = "warning"
)

// XRay rule thresholds. They are constants rather than settings because every
// one of them is pinned by a boundary test — a rule whose threshold can drift
// is a rule whose test proves nothing.
const (
	// XRayStockConcentrationPct is when one underlying stock is too much of the
	// whole portfolio. Ten percent through five different funds is the case this
	// rule exists for: nobody chose it, it accumulated.
	XRayStockConcentrationPct = 10.0
	// XRayFundOverlapPct is when two funds are substantially the same bet.
	//
	// It is read against Σ min(weight in A, weight in B), which only ever sees
	// the disclosed top ten — typically half of each fund. Twenty points of
	// identical net value out of the half that is visible already means these two
	// funds are largely one position, and the true figure is higher than what was
	// measured, never lower.
	XRayFundOverlapPct = 20.0
	// XRayStaleReportDays is when a disclosure is old enough that the fund has
	// had a full quarter to change its mind.
	XRayStaleReportDays = 120
	// XRayLowCoveragePct is when so little of the money was seen through that the
	// findings above are not worth trusting. This one is reported first.
	XRayLowCoveragePct = 40.0
	// XRayIndustryConcentrationPct is when one industry is too much of the book.
	//
	// Higher than the single-stock threshold on purpose: an industry is a broader
	// bucket, and a quarter of a portfolio in one of them is a deliberate tilt
	// rather than an accident. Past that it is usually not deliberate — several
	// funds each modestly overweight the same sector, which is exactly what a
	// per-fund view cannot show.
	XRayIndustryConcentrationPct = 25.0
	// XRayLowIndustryCoveragePct is when too little of the book could be
	// classified for the shares above it to be read as the portfolio's shape.
	XRayLowIndustryCoveragePct = 60.0
)

// XRayFinding is one thing worth knowing about the portfolio's shape.
type XRayFinding struct {
	Rule     string       `json:"rule"`
	Severity XRaySeverity `json:"severity"`
	Title    string       `json:"title"`
	Detail   string       `json:"detail"`
	// Codes are the holdings or stocks the finding is about, so the UI can link
	// to them instead of making the reader search.
	Codes []string `json:"codes,omitempty"`
}

// XRayFindings runs every rule over a resolved look-through.
//
// Order matters: low coverage comes first because it qualifies everything after
// it. A 60% concentration finding computed from 20% of the portfolio is a
// different claim than the same number computed from 90%, and the reader has to
// see which one they are looking at before they read the number.
func XRayFindings(result LookThroughResult, disclosures map[string]FundPortfolio, now time.Time) []XRayFinding {
	findings := []XRayFinding{}

	if result.CoveredAmount <= 0 {
		return findings
	}

	if result.WeightedCoveragePct < XRayLowCoveragePct {
		findings = append(findings, XRayFinding{
			Rule:     "low_coverage",
			Severity: XRaySeverityWarning,
			Title:    "穿透覆盖率偏低",
			Detail: fmt.Sprintf(
				"已披露的十大重仓合计只占这些基金净值的 %.1f%%，低于 %.0f%%。下面的集中度与重叠度都只描述这一部分，剩余仓位看不见。",
				result.WeightedCoveragePct, XRayLowCoveragePct),
		})
	}

	for _, stock := range result.Stocks {
		if stock.WeightPct <= XRayStockConcentrationPct {
			continue
		}
		via := strings.Join(stock.ViaFunds, "、")
		findings = append(findings, XRayFinding{
			Rule:     "stock_concentration",
			Severity: XRaySeverityWarning,
			Title:    fmt.Sprintf("穿透后单一个股占比 %.1f%%：%s", stock.WeightPct, displayName(stock.StockName, stock.StockCode)),
			Detail: fmt.Sprintf(
				"通过 %d 只基金（%s）合计持有，超过 %.0f%% 阈值。这个仓位不是一次买入决定的，是多只基金叠出来的。",
				len(stock.ViaFunds), via, XRayStockConcentrationPct),
			Codes: append([]string{stock.StockCode}, stock.ViaFunds...),
		})
	}

	for _, overlap := range result.Overlaps {
		if overlap.OverlapPct <= XRayFundOverlapPct {
			continue
		}
		findings = append(findings, XRayFinding{
			Rule:     "fund_overlap",
			Severity: XRaySeverityWarning,
			Title:    fmt.Sprintf("%s 与 %s 重仓重叠 %.1f%%", overlap.FundA, overlap.FundB, overlap.OverlapPct),
			Detail: fmt.Sprintf(
				"两只基金各自净值的 %.1f%% 押在同一批 %d 只股票上（按每只股票在两边的较小占比累加），分散程度低于持有两只基金看起来的样子。只算了已披露的十大重仓，真实重叠只会更高。",
				overlap.OverlapPct, len(overlap.SharedStocks)),
			Codes: []string{overlap.FundA, overlap.FundB},
		})
	}

	stale := []string{}
	oldest := 0
	for code, disclosure := range disclosures {
		age := disclosure.ReportAgeDays(now)
		if age < 0 || age <= XRayStaleReportDays {
			continue
		}
		stale = append(stale, code)
		if age > oldest {
			oldest = age
		}
	}
	if len(stale) > 0 {
		sort.Strings(stale)
		findings = append(findings, XRayFinding{
			Rule:     "stale_report",
			Severity: XRaySeverityInfo,
			Title:    fmt.Sprintf("%d 只基金的持仓披露已超过 %d 天", len(stale), XRayStaleReportDays),
			Detail: fmt.Sprintf(
				"最久的一份距今 %d 天。基金按季度披露，这段时间里的调仓在这里看不到。",
				oldest),
			Codes: stale,
		})
	}

	return findings
}

func displayName(name, code string) string {
	if strings.TrimSpace(name) != "" {
		return name
	}
	return code
}
