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
}

func NewIndustryMixService(look IndustryLookThrough, classifier StockIndustryClassifier) *IndustryMixService {
	return &IndustryMixService{look: look, classifier: classifier}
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
