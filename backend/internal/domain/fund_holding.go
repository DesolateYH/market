package domain

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// MinFundCoveragePct is the least a fund's disclosed top ten must add up to for
// the look-through to use it at all. Below this the ten lines describe almost
// none of the fund — see the check in LookThrough.
const MinFundCoveragePct = 10.0

// FundHolding is one line of a fund's disclosed top holdings: which stock, and
// how much of the fund's net value it accounts for.
type FundHolding struct {
	StockCode string  `json:"stock_code"`
	StockName string  `json:"stock_name"`
	WeightPct float64 `json:"weight_pct"` // 占该基金净值比例，0-100
}

// FundPortfolio is one fund's top holdings for one reporting period.
//
// It is deliberately not called "holdings": the upstream only discloses the top
// ten, so this is a sample of the fund, never the whole of it. CoveragePct is
// what keeps that visible — see LookThroughResult.
type FundPortfolio struct {
	FundCode   string        `json:"fund_code"`
	FundName   string        `json:"fund_name,omitempty"`
	ReportDate string        `json:"report_date"` // 报告期 YYYY-MM-DD
	Holdings   []FundHolding `json:"holdings"`
}

// CoveragePct is how much of the fund's net value these disclosed lines add up
// to. Ten lines of a diversified equity fund routinely cover only 40-50%; a
// look-through that does not say so reads as a complete holdings list.
func (p FundPortfolio) CoveragePct() float64 {
	total := 0.0
	for _, holding := range p.Holdings {
		total += holding.WeightPct
	}
	return total
}

// ReportAgeDays is how stale the disclosure is. Quarterly reports land weeks
// after the quarter closes, so "as of" is always in the past — the question is
// only by how much.
func (p FundPortfolio) ReportAgeDays(now time.Time) int {
	parsed, err := time.ParseInLocation("2006-01-02", p.ReportDate, now.Location())
	if err != nil {
		return -1
	}
	days := int(now.Sub(parsed).Hours() / 24)
	if days < 0 {
		return 0
	}
	return days
}

// LookThroughStock is one underlying stock as seen through every fund that
// holds it.
type LookThroughStock struct {
	StockCode string `json:"stock_code"`
	StockName string `json:"stock_name"`
	// Amount is the money in this stock, summed across funds.
	Amount float64 `json:"amount"`
	// WeightPct is Amount over the whole portfolio (including cash and the funds
	// with no disclosure), 0-100.
	WeightPct float64 `json:"weight_pct"`
	// ViaFunds lists which funds carry it, biggest contribution first.
	ViaFunds []string `json:"via_funds"`
}

// FundOverlap is a pair of funds that hold the same names.
type FundOverlap struct {
	FundA string `json:"fund_a"`
	FundB string `json:"fund_b"`
	// SharedStocks are the codes both funds disclose.
	SharedStocks []string `json:"shared_stocks"`
	// OverlapPct is Σ min(weight in A, weight in B) over the shared names, each
	// weight being a percentage of that fund's own net value. It reads as "these
	// two funds are X% literally the same position".
	//
	// The obvious alternative — shared money over the two funds' combined
	// disclosed money — is worse in the case that matters. A feeder fund that
	// discloses half a percent of itself, paired with a real equity fund, scores
	// over 30% on that formula: the numerator is almost entirely the second
	// fund's money and the denominator is almost entirely the second fund's
	// money. The minimum caps each shared name at what the *smaller* holder
	// actually owns, so a fund that barely holds something cannot be described as
	// sharing it.
	OverlapPct float64 `json:"overlap_pct"`
}

// UncoveredFund is a holding the look-through could not see into, and why.
type UncoveredFund struct {
	Code   string  `json:"code"`
	Name   string  `json:"name,omitempty"`
	Amount float64 `json:"amount"`
	Reason string  `json:"reason"`
}

// LookThroughResult is the whole answer, caveats included.
type LookThroughResult struct {
	// TotalAmount is the portfolio's holdings total (cash excluded — cash has no
	// underlying to look through to).
	TotalAmount float64 `json:"total_amount"`
	// CoveredAmount is the money in funds that did return a disclosure.
	CoveredAmount float64 `json:"covered_amount"`
	// WeightedCoveragePct is the amount-weighted average of each fund's disclosed
	// coverage, over CoveredAmount. It answers "how much of the money I can see
	// into do I actually see" — the honest denominator for every number below.
	WeightedCoveragePct float64 `json:"weighted_coverage_pct"`
	// OldestReportDate is the stalest disclosure in the mix.
	OldestReportDate string             `json:"oldest_report_date,omitempty"`
	Stocks           []LookThroughStock `json:"stocks"`
	Overlaps         []FundOverlap      `json:"overlaps"`
	UncoveredFunds   []UncoveredFund    `json:"uncovered_funds"`
	Findings         []XRayFinding      `json:"findings"`
}

// HasEvidence reports whether anything was seen through at all. A result with
// no covered money must not be rendered as "your portfolio holds nothing".
func (r LookThroughResult) HasEvidence() bool {
	return r.CoveredAmount > 0 && len(r.Stocks) > 0
}

// LookThrough resolves a portfolio's fund holdings down to the underlying
// stocks.
//
// disclosures is keyed by the normalized holding code. A holding with no entry
// is not an error — it lands in UncoveredFunds with a reason, and its money
// stays out of the coverage denominator so the coverage figure describes what
// was actually seen rather than what was asked for.
func LookThrough(holdings []Holding, disclosures map[string]FundPortfolio, reasons map[string]string, now time.Time) LookThroughResult {
	result := LookThroughResult{
		Stocks:         []LookThroughStock{},
		Overlaps:       []FundOverlap{},
		UncoveredFunds: []UncoveredFund{},
		Findings:       []XRayFinding{},
	}

	byStock := map[string]*LookThroughStock{}
	perFundContribution := map[string]map[string]fundContribution{}
	coverageNumerator := 0.0

	for _, holding := range holdings {
		if holding.Amount <= 0 {
			continue
		}
		result.TotalAmount += holding.Amount
		code := NormalizeCode(holding.Code)
		disclosure, ok := disclosures[code]
		if !ok || len(disclosure.Holdings) == 0 {
			reason := reasons[code]
			if reason == "" {
				reason = "未取到该基金的持仓披露"
			}
			result.UncoveredFunds = append(result.UncoveredFunds, UncoveredFund{
				Code:   code,
				Name:   holding.Name,
				Amount: holding.Amount,
				Reason: reason,
			})
			continue
		}
		// A fund whose whole top ten is a rounding error of itself holds
		// something other than stocks — a feeder fund holds the target fund, a
		// bond fund holds bonds. Its ten lines are real but they describe almost
		// none of it, and letting them in drags the portfolio's coverage down
		// while producing overlaps built from pocket change.
		if disclosure.CoveragePct() < MinFundCoveragePct {
			result.UncoveredFunds = append(result.UncoveredFunds, UncoveredFund{
				Code:   code,
				Name:   holding.Name,
				Amount: holding.Amount,
				Reason: fmt.Sprintf("十大重仓仅占该基金净值的 %.2f%%（低于 %.0f%%），可能是联接基金或以债券为主，穿透结果不可用",
					disclosure.CoveragePct(), MinFundCoveragePct),
			})
			continue
		}

		result.CoveredAmount += holding.Amount
		coverageNumerator += holding.Amount * disclosure.CoveragePct()
		if result.OldestReportDate == "" || disclosure.ReportDate < result.OldestReportDate {
			result.OldestReportDate = disclosure.ReportDate
		}

		perFundContribution[code] = map[string]fundContribution{}
		for _, line := range disclosure.Holdings {
			stockCode := strings.TrimSpace(line.StockCode)
			if stockCode == "" || line.WeightPct <= 0 {
				continue
			}
			amount := holding.Amount * line.WeightPct / 100
			existing, seen := byStock[stockCode]
			if !seen {
				existing = &LookThroughStock{StockCode: stockCode, StockName: line.StockName}
				byStock[stockCode] = existing
			}
			if existing.StockName == "" {
				existing.StockName = line.StockName
			}
			existing.Amount += amount
			existing.ViaFunds = append(existing.ViaFunds, code)
			perFundContribution[code][stockCode] = fundContribution{
				amount:     amount,
				name:       line.StockName,
				fundWeight: line.WeightPct,
			}
		}
	}

	if result.CoveredAmount > 0 {
		result.WeightedCoveragePct = coverageNumerator / result.CoveredAmount
	}

	for _, stock := range byStock {
		if result.TotalAmount > 0 {
			stock.WeightPct = stock.Amount / result.TotalAmount * 100
		}
		result.Stocks = append(result.Stocks, *stock)
	}
	sort.Slice(result.Stocks, func(i, j int) bool {
		if result.Stocks[i].Amount != result.Stocks[j].Amount {
			return result.Stocks[i].Amount > result.Stocks[j].Amount
		}
		return result.Stocks[i].StockCode < result.Stocks[j].StockCode
	})

	result.Overlaps = computeOverlaps(perFundContribution)
	sort.Slice(result.UncoveredFunds, func(i, j int) bool {
		return result.UncoveredFunds[i].Amount > result.UncoveredFunds[j].Amount
	})
	result.Findings = XRayFindings(result, disclosures, now)
	return result
}

// fundContribution is one stock's place in one fund: how much of the
// portfolio's money reaches it, and what share of that fund it is.
type fundContribution struct {
	amount float64
	name   string
	// fundWeight is the stock as a percentage of the fund's own net value —
	// the figure the fund disclosed, independent of how much of the fund is
	// held. Overlap is measured on this, not on amount.
	fundWeight float64
}

// computeOverlaps pairs every two funds that share at least one name and scores
// each pair by Σ min(weight in A, weight in B).
func computeOverlaps(perFund map[string]map[string]fundContribution) []FundOverlap {
	codes := make([]string, 0, len(perFund))
	for code := range perFund {
		codes = append(codes, code)
	}
	sort.Strings(codes)

	overlaps := []FundOverlap{}
	for i := 0; i < len(codes); i++ {
		for j := i + 1; j < len(codes); j++ {
			a, b := codes[i], codes[j]
			shared := []string{}
			overlapPct := 0.0
			for stock, contribA := range perFund[a] {
				contribB, ok := perFund[b][stock]
				if !ok {
					continue
				}
				shared = append(shared, stock)
				overlapPct += math.Min(contribA.fundWeight, contribB.fundWeight)
			}
			if len(shared) == 0 {
				continue
			}
			sort.Strings(shared)
			overlaps = append(overlaps, FundOverlap{
				FundA:        a,
				FundB:        b,
				SharedStocks: shared,
				OverlapPct:   overlapPct,
			})
		}
	}
	sort.Slice(overlaps, func(i, j int) bool {
		if overlaps[i].OverlapPct != overlaps[j].OverlapPct {
			return overlaps[i].OverlapPct > overlaps[j].OverlapPct
		}
		if overlaps[i].FundA != overlaps[j].FundA {
			return overlaps[i].FundA < overlaps[j].FundA
		}
		return overlaps[i].FundB < overlaps[j].FundB
	})
	return overlaps
}
