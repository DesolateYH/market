package application

import (
	"context"
	"time"

	"market-backend/internal/domain"
)

// lookThroughBudget bounds one resolution. Ten funds at four concurrent is
// three waves; a fund that takes longer than this lands in UncoveredFunds with
// a reason rather than holding the page open.
const lookThroughBudget = 30 * time.Second

// FundPortfolioFetcher resolves many funds' disclosed top holdings at once,
// answering with a disclosure or a reason for every code it was given.
//
// It returns no error on purpose: one unreachable fund is a gap in the
// look-through, not a failure of it.
type FundPortfolioFetcher interface {
	FundPortfolios(ctx context.Context, codes []string, budget time.Duration) (map[string]domain.FundPortfolio, map[string]string)
}

// LookThroughPortfolios reads the portfolio being looked through.
type LookThroughPortfolios interface {
	Get(ctx context.Context, userID, id string) (domain.Portfolio, error)
}

// LookThroughService resolves a portfolio's fund holdings down to the stocks
// underneath them.
type LookThroughService struct {
	portfolios LookThroughPortfolios
	fetcher    FundPortfolioFetcher
	now        func() time.Time
}

func NewLookThroughService(portfolios LookThroughPortfolios, fetcher FundPortfolioFetcher) *LookThroughService {
	return &LookThroughService{portfolios: portfolios, fetcher: fetcher, now: time.Now}
}

// LookThrough resolves the portfolio identified by id.
func (s *LookThroughService) LookThrough(ctx context.Context, userID, portfolioID string) (domain.LookThroughResult, error) {
	portfolio, err := s.portfolios.Get(ctx, userID, portfolioID)
	if err != nil {
		return domain.LookThroughResult{}, err
	}
	return s.LookThroughHoldings(ctx, portfolio.Holdings), nil
}

// LookThroughHoldings resolves an arbitrary holdings list. The analysis
// pipeline calls this directly: it already has the holdings in hand and must
// not re-read them under a different account scope.
func (s *LookThroughService) LookThroughHoldings(ctx context.Context, holdings []domain.Holding) domain.LookThroughResult {
	if s == nil || s.fetcher == nil {
		return domain.LookThroughResult{}
	}
	codes := make([]string, 0, len(holdings))
	for _, holding := range holdings {
		if holding.Amount > 0 {
			codes = append(codes, holding.Code)
		}
	}
	disclosures, reasons := s.fetcher.FundPortfolios(ctx, codes, lookThroughBudget)
	return domain.LookThrough(holdings, disclosures, reasons, s.now())
}
