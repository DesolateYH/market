package application

import (
	"context"
	"time"

	"market-backend/internal/domain"
)

// maxAssetVerdicts bounds the judgement timeline on the detail page.
const maxAssetVerdicts = 20

// AssetPortfolios lists the account's portfolios with their holdings.
type AssetPortfolios interface {
	List(ctx context.Context, userID string) ([]domain.Portfolio, error)
}

// AssetHolding is one portfolio's position in the asset.
type AssetHolding struct {
	PortfolioID   string  `json:"portfolio_id"`
	PortfolioName string  `json:"portfolio_name"`
	Amount        float64 `json:"amount"`
	// WeightPct is the position's share of that portfolio, 0-100. The same
	// ¥10,000 is a rounding error in one book and a concentrated bet in another.
	WeightPct float64 `json:"weight_pct"`
}

// AssetDetail is everything the app knows about one code, gathered in one place.
//
// It exists because the information was already there and unreachable: the net
// value was on the analysis page, the position in the portfolio table, the
// judgements in a run detail, and the news in a feed — four pages to answer
// "what do I know about this fund".
type AssetDetail struct {
	Code string `json:"code"`
	Name string `json:"name"`
	// Industry is the board a listed share trades under. Empty for a fund, an
	// index ETF or an offshore name — none of those have one, which is a fact
	// rather than a lookup that failed.
	Industry   string             `json:"industry,omitempty"`
	Quote      *domain.AssetQuote `json:"quote,omitempty"`
	QuoteError string             `json:"quote_error,omitempty"`
	// HeldIn is empty for a code that is only watched, not held. That is a real
	// state, not a missing one.
	HeldIn      []AssetHolding        `json:"held_in"`
	TotalAmount float64               `json:"total_amount"`
	Disclosure  *domain.FundPortfolio `json:"disclosure,omitempty"`
	Verdicts    []domain.Verdict      `json:"verdicts"`
	News        []domain.NewsItem     `json:"news"`
}

type AssetDetailServiceArgs struct {
	Portfolios AssetPortfolios
	Quotes     MarketDataProvider
	Fund       FundPortfolioFetcher
	Verdicts   AskVerdicts
	News       AssetNews
	Industries StockIndustryClassifier
}

// AssetNews yields recent headlines mentioning a name.
type AssetNews interface {
	List(ctx context.Context, source, category, keyword string, limit int) ([]domain.NewsItem, error)
}

type AssetDetailService struct {
	portfolios AssetPortfolios
	quotes     MarketDataProvider
	fund       FundPortfolioFetcher
	verdicts   AskVerdicts
	news       AssetNews
	industries StockIndustryClassifier
}

func NewAssetDetailService(args AssetDetailServiceArgs) *AssetDetailService {
	return &AssetDetailService{
		portfolios: args.Portfolios,
		quotes:     args.Quotes,
		fund:       args.Fund,
		verdicts:   args.Verdicts,
		news:       args.News,
		industries: args.Industries,
	}
}

// Detail gathers what is known about one code.
//
// Every source is best-effort and independent: a fund with no disclosure still
// shows its positions, and a code with no quote still shows its judgement
// history. One upstream being down must not blank the page.
func (s *AssetDetailService) Detail(ctx context.Context, userID, code string) (AssetDetail, error) {
	normalized := domain.NormalizeCode(code)
	detail := AssetDetail{
		Code:     normalized,
		HeldIn:   []AssetHolding{},
		Verdicts: []domain.Verdict{},
		News:     []domain.NewsItem{},
	}

	if s.quotes != nil {
		quote, err := s.quotes.Quote(ctx, normalized, "")
		if err != nil {
			detail.QuoteError = err.Error()
		} else {
			detail.Quote = &quote
			detail.Name = quote.Name
		}
	}

	if s.portfolios != nil {
		portfolios, err := s.portfolios.List(ctx, userID)
		if err == nil {
			for _, portfolio := range portfolios {
				total := 0.0
				for _, holding := range portfolio.Holdings {
					total += holding.Amount
				}
				for _, holding := range portfolio.Holdings {
					if domain.NormalizeCode(holding.Code) != normalized {
						continue
					}
					entry := AssetHolding{
						PortfolioID:   portfolio.ID,
						PortfolioName: portfolio.Name,
						Amount:        holding.Amount,
					}
					if total > 0 {
						entry.WeightPct = holding.Amount / total * 100
					}
					detail.HeldIn = append(detail.HeldIn, entry)
					detail.TotalAmount += holding.Amount
					if detail.Name == "" {
						detail.Name = holding.Name
					}
				}
			}
		}
	}

	if s.fund != nil {
		disclosures, _ := s.fund.FundPortfolios(ctx, []string{normalized}, 15*time.Second)
		if disclosure, ok := disclosures[normalized]; ok {
			detail.Disclosure = &disclosure
		}
	}

	// Best-effort like everything else here: a code with no industry board (a
	// fund, an index ETF, an offshore name) simply has no industry to show.
	//
	// The name check is the six-digit collision guard: 000001 is 华夏成长混合 to
	// the fund API and 平安银行 to the exchange, and this page knows both names.
	// 「所属行业 银行Ⅱ」 printed under the title 华夏成长混合 is worse than nothing.
	if s.industries != nil {
		industries, _ := s.industries.StockIndustries(ctx, []string{normalized}, 10*time.Second)
		if industry, ok := industries[normalized]; ok && domain.NamesAgree(detail.Name, industry.Name) {
			detail.Industry = industry.Industry
			if detail.Name == "" {
				detail.Name = industry.Name
			}
		}
	}

	if s.verdicts != nil {
		verdicts, err := s.verdicts.ListByCode(ctx, userID, normalized, maxAssetVerdicts)
		if err == nil {
			detail.Verdicts = verdicts
		}
	}

	// Search by display name, not by code: Chinese financial feeds write 易方达消费
	// rather than 110022, so a code search returns nothing for every fund.
	if s.news != nil && len([]rune(detail.Name)) >= 2 {
		items, err := s.news.List(ctx, "", "", detail.Name, 10)
		if err == nil {
			detail.News = items
		}
	}

	if detail.Name == "" {
		detail.Name = normalized
	}
	return detail, nil
}
