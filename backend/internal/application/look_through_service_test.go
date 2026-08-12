package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type stubLookThroughPortfolios struct {
	portfolio domain.Portfolio
	err       error
	gotUserID string
	gotID     string
}

func (s *stubLookThroughPortfolios) Get(_ context.Context, userID, id string) (domain.Portfolio, error) {
	s.gotUserID, s.gotID = userID, id
	return s.portfolio, s.err
}

type stubFundPortfolioFetcher struct {
	disclosures map[string]domain.FundPortfolio
	reasons     map[string]string
	gotCodes    []string
	gotBudget   time.Duration
}

func (s *stubFundPortfolioFetcher) FundPortfolios(_ context.Context, codes []string, budget time.Duration) (map[string]domain.FundPortfolio, map[string]string) {
	s.gotCodes = append([]string(nil), codes...)
	s.gotBudget = budget
	return s.disclosures, s.reasons
}

func TestLookThroughServiceResolvesThePortfoliosHoldings(t *testing.T) {
	portfolios := &stubLookThroughPortfolios{portfolio: domain.Portfolio{
		ID: "p1",
		Holdings: []domain.Holding{
			{Code: "110022", Amount: 10000},
			{Code: "005827", Amount: 10000},
		},
	}}
	// Both funds also disclose a name of their own, so each clears the coverage
	// floor the way a real equity fund's top ten does.
	fetcher := &stubFundPortfolioFetcher{disclosures: map[string]domain.FundPortfolio{
		"110022": {FundCode: "110022", ReportDate: "2026-06-30", Holdings: []domain.FundHolding{
			{StockCode: "600519", StockName: "贵州茅台", WeightPct: 10},
			{StockCode: "000858", StockName: "五粮液", WeightPct: 35},
		}},
		"005827": {FundCode: "005827", ReportDate: "2026-06-30", Holdings: []domain.FundHolding{
			{StockCode: "600519", StockName: "贵州茅台", WeightPct: 8},
			{StockCode: "300750", StockName: "宁德时代", WeightPct: 35},
		}},
	}}
	service := NewLookThroughService(portfolios, fetcher)

	result, err := service.LookThrough(context.Background(), "u1", "p1")
	if err != nil {
		t.Fatalf("穿透失败: %v", err)
	}
	if portfolios.gotUserID != "u1" || portfolios.gotID != "p1" {
		t.Fatalf("组合读取未按账号作用域，得到 %q/%q", portfolios.gotUserID, portfolios.gotID)
	}
	var moutai *domain.LookThroughStock
	for i := range result.Stocks {
		if result.Stocks[i].StockCode == "600519" {
			moutai = &result.Stocks[i]
		}
	}
	if moutai == nil || moutai.WeightPct != 9 {
		t.Fatalf("穿透结果不对: %+v", result.Stocks)
	}
	if fetcher.gotBudget != lookThroughBudget {
		t.Fatalf("预算应传给取数层，得到 %v", fetcher.gotBudget)
	}
}

func TestLookThroughServicePropagatesTheRepositoryError(t *testing.T) {
	wanted := errors.New("组合不存在")
	service := NewLookThroughService(&stubLookThroughPortfolios{err: wanted}, &stubFundPortfolioFetcher{})

	if _, err := service.LookThrough(context.Background(), "u1", "gone"); !errors.Is(err, wanted) {
		t.Fatalf("仓库错误应原样传出，得到 %v", err)
	}
}

// Zero-amount rows are the placeholder lines a half-filled form leaves behind.
// Asking the upstream about them wastes a request and, worse, would put a
// "could not see through" reason on a holding that has no money in it.
func TestLookThroughServiceSkipsZeroAmountHoldings(t *testing.T) {
	portfolios := &stubLookThroughPortfolios{portfolio: domain.Portfolio{Holdings: []domain.Holding{
		{Code: "110022", Amount: 10000},
		{Code: "000000", Amount: 0},
	}}}
	fetcher := &stubFundPortfolioFetcher{disclosures: map[string]domain.FundPortfolio{}}
	service := NewLookThroughService(portfolios, fetcher)

	if _, err := service.LookThrough(context.Background(), "u1", "p1"); err != nil {
		t.Fatalf("穿透失败: %v", err)
	}
	for _, code := range fetcher.gotCodes {
		if code == "000000" {
			t.Fatal("金额为 0 的持仓不应去取披露")
		}
	}
}
