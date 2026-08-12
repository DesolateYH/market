//go:build live

package marketdata

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

// One-off smoke against the real endpoint:
// go test -tags live -run TestLiveFundLookThrough ./internal/infrastructure/marketdata/
func TestLiveFundLookThrough(t *testing.T) {
	provider := NewFundPortfolioProvider(FundPortfolioArgs{Timeout: 15 * time.Second})
	cache := NewCachingFundPortfolio(provider, FundPortfolioTTL)

	// Two consumer-sector funds, one broad fund: the pair should overlap, the
	// third should not.
	holdings := []domain.Holding{
		{Code: "110022", Name: "易方达消费行业股票", Amount: 30000},
		{Code: "519068", Name: "汇添富焦点成长混合", Amount: 20000},
		{Code: "000961", Name: "天弘沪深300ETF联接A", Amount: 50000},
	}
	codes := make([]string, 0, len(holdings))
	for _, holding := range holdings {
		codes = append(codes, holding.Code)
	}

	disclosures, reasons := FetchFundPortfolios(context.Background(), cache, codes, 30*time.Second)
	for code, reason := range reasons {
		t.Logf("未穿透 %s：%s", code, reason)
	}
	for code, disclosure := range disclosures {
		t.Logf("%s 报告期=%s 覆盖=%.2f%% 条数=%d",
			code, disclosure.ReportDate, disclosure.CoveragePct(), len(disclosure.Holdings))
	}

	result := domain.LookThrough(holdings, disclosures, reasons, time.Now())
	t.Logf("组合总额=%.0f 已覆盖=%.0f 加权覆盖率=%.2f%% 最早报告期=%s",
		result.TotalAmount, result.CoveredAmount, result.WeightedCoveragePct, result.OldestReportDate)

	t.Log("--- 穿透后个股 Top 10 ---")
	for i, stock := range result.Stocks {
		if i >= 10 {
			break
		}
		t.Logf("#%d %s %s %.2f%% (%.0f 元) 经由 %v",
			i+1, stock.StockCode, stock.StockName, stock.WeightPct, stock.Amount, stock.ViaFunds)
	}

	t.Log("--- 基金重叠 ---")
	for _, overlap := range result.Overlaps {
		t.Logf("%s × %s 重叠 %.2f%%，共 %d 只：%v",
			overlap.FundA, overlap.FundB, overlap.OverlapPct, len(overlap.SharedStocks), overlap.SharedStocks)
	}

	t.Log("--- X-ray ---")
	for _, finding := range result.Findings {
		t.Logf("[%s/%s] %s — %s", finding.Severity, finding.Rule, finding.Title, finding.Detail)
	}

	if len(disclosures) == 0 {
		t.Fatal("一只基金都没穿透到，上游可能已改版")
	}
}
