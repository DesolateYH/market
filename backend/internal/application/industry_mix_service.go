package application

import (
	"context"
	"time"

	"market-backend/internal/domain"
)

// industryClassifyBudget bounds the classification pass. The look-through it
// builds on has already spent its own budget by this point, so this is what is
// left before the page gives up: six concurrent lookups clear a hundred codes
// well inside it, and anything slower is reported as uncategorised money with a
// reason rather than holding the request open.
const industryClassifyBudget = 15 * time.Second

// IndustryLookThrough resolves a portfolio down to the stocks underneath it
// (application.LookThroughService).
type IndustryLookThrough interface {
	LookThrough(ctx context.Context, userID, portfolioID string) (domain.LookThroughResult, error)
	// LookThroughHoldings resolves an arbitrary book. The account-wide mix uses
	// it on the merged holdings of every portfolio.
	LookThroughHoldings(ctx context.Context, holdings []domain.Holding) domain.LookThroughResult
}

// IndustryPortfolios lists the account's books (repository.PortfolioRepository).
type IndustryPortfolios interface {
	List(ctx context.Context, userID string) ([]domain.Portfolio, error)
}

// StockIndustryClassifier files many codes at once, answering with an industry
// or a reason for each (marketdata.CachingStockIndustry).
//
// It returns no error: one code the upstream cannot answer for is a gap in the
// mix, not a failure of it.
type StockIndustryClassifier interface {
	StockIndustries(ctx context.Context, codes []string, budget time.Duration) (map[string]domain.StockIndustry, map[string]string)
}

// IndustryMixService answers where a portfolio's money sits by industry.
type IndustryMixService struct {
	look       IndustryLookThrough
	classifier StockIndustryClassifier
	portfolios IndustryPortfolios
	ownedBooks IndustryOwnedBooks
}

func NewIndustryMixService(look IndustryLookThrough, classifier StockIndustryClassifier) *IndustryMixService {
	return &IndustryMixService{look: look, classifier: classifier}
}

// WithPortfolios enables the account-wide mix. It is separate from the
// constructor because the per-portfolio mix — the older and more used of the
// two — needs no portfolio list of its own.
func (s *IndustryMixService) WithPortfolios(portfolios IndustryPortfolios) *IndustryMixService {
	s.portfolios = portfolios
	return s
}

// AccountMix is where the whole account's money sits by industry.
//
// The books are merged by code before anything is resolved, not looked through
// one at a time and added up. The same fund held in two books is one exposure,
// and merging first also means one pass over the disclosures instead of N — this
// runs on the page a user opens first.
func (s *IndustryMixService) AccountMix(ctx context.Context, userID string) (domain.IndustryMix, error) {
	if s.portfolios == nil {
		return domain.IndustryMix{}, nil
	}
	portfolios, err := s.portfolios.List(ctx, userID)
	if err != nil {
		return domain.IndustryMix{}, err
	}
	merged := mergeHoldings(portfolios)
	if len(merged) == 0 {
		return domain.BuildIndustryMix(domain.LookThroughResult{}, nil, nil), nil
	}
	return s.MixFrom(ctx, s.look.LookThroughHoldings(ctx, merged)), nil
}

// mergeHoldings sums every book's positions by code, keeping the first name seen.
// Cash is excluded: it has no industry, and including it would make the
// denominator disagree with the per-portfolio mix.
//
// Archived books are excluded too. The mix answers "where does my money sit",
// which a retired book does not describe — and the background warm-up works from
// the live books only, so while these two disagreed the codes held solely in an
// archived book were never warmed and this call resolved them cold every time.
func mergeHoldings(portfolios []domain.Portfolio) []domain.Holding {
	byCode := map[string]*domain.Holding{}
	order := []string{}
	for _, portfolio := range portfolios {
		if portfolio.Archived() {
			continue
		}
		for _, holding := range portfolio.Holdings {
			if holding.Amount <= 0 {
				continue
			}
			code := domain.NormalizeCode(holding.Code)
			if code == "" {
				continue
			}
			existing, seen := byCode[code]
			if !seen {
				copied := holding
				copied.Code = code
				byCode[code] = &copied
				order = append(order, code)
				continue
			}
			existing.Amount += holding.Amount
			if existing.Name == "" {
				existing.Name = holding.Name
			}
		}
	}
	out := make([]domain.Holding, 0, len(order))
	for _, code := range order {
		out = append(out, *byCode[code])
	}
	return out
}

// MixForHoldings classifies an arbitrary book. The rebalance holds its
// portfolio in hand already and must not re-read it under a different scope.
func (s *IndustryMixService) MixForHoldings(ctx context.Context, holdings []domain.Holding) domain.IndustryMix {
	if len(holdings) == 0 {
		return domain.BuildIndustryMix(domain.LookThroughResult{}, nil, nil)
	}
	return s.MixFrom(ctx, s.look.LookThroughHoldings(ctx, holdings))
}

// IndustryMix looks the portfolio through, classifies everything it surfaced,
// and folds the two together.
//
// Both sides of the look-through are classified, not just the stocks: a share
// held outright has no fund disclosure and so arrives among the "uncovered"
// holdings, where it is perfectly classifiable on its own code.
func (s *IndustryMixService) IndustryMix(ctx context.Context, userID, portfolioID string) (domain.IndustryMix, error) {
	look, err := s.look.LookThrough(ctx, userID, portfolioID)
	if err != nil {
		return domain.IndustryMix{}, err
	}
	return s.MixFrom(ctx, look), nil
}

// MixFrom classifies a look-through the caller already has.
//
// The analysis pipeline resolves one on its way to the model; making it ask for
// another would double every upstream disclosure fetch on the slowest path in
// the app.
func (s *IndustryMixService) MixFrom(ctx context.Context, look domain.LookThroughResult) domain.IndustryMix {
	codes := distinctCodes(look)
	if len(codes) == 0 || s.classifier == nil {
		return domain.BuildIndustryMix(look, map[string]domain.StockIndustry{}, map[string]string{})
	}
	industries, reasons := s.classifier.StockIndustries(ctx, codes, industryClassifyBudget)
	return domain.BuildIndustryMix(look, industries, reasons)
}

// distinctCodes is every code the mix will need a verdict on, deduplicated: the
// same stock sits in several funds' top ten, and asking once per appearance
// turns a ten-fund book into a hundred lookups.
func distinctCodes(look domain.LookThroughResult) []string {
	seen := map[string]bool{}
	codes := []string{}
	appendCode := func(code string) {
		normalized := domain.NormalizeCode(code)
		if normalized == "" || seen[normalized] {
			return
		}
		seen[normalized] = true
		codes = append(codes, normalized)
	}
	for _, stock := range look.Stocks {
		appendCode(stock.StockCode)
	}
	for _, uncovered := range look.UncoveredFunds {
		appendCode(uncovered.Code)
	}
	return codes
}
