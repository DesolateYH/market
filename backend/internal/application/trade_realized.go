package application

import (
	"context"
	"math"
	"sort"

	"market-backend/internal/domain"
)

// PortfolioRealized is one book's banked P&L. It exists so a list of portfolios
// can show the figure without asking for each ledger in turn — N books meant N
// requests, which is why the cards had no P&L on them at all.
type PortfolioRealized struct {
	PortfolioID string  `json:"portfolio_id"`
	RealizedPnL float64 `json:"realized_pnl"`
	// TradeCount is the ledger's size, so a caller can tell "nothing banked yet"
	// from "banked exactly zero".
	TradeCount int `json:"trade_count"`
	// SkippedCodes names what the total leaves out — codes sold without a share
	// count cannot be amortized. A sum that drops them quietly reads as complete.
	SkippedCodes []string `json:"skipped_codes,omitempty"`
}

// RealizedByPortfolio derives every book's realized P&L in one pass over the
// account's ledger.
//
// Each portfolio is amortized against its own trades only. Pooling by code across
// books would net a buy in one against a sale in another, and the number on the
// card would then contradict the ledger tab that is supposed to explain it — the
// same invariant the dashboard total is built on.
//
// Books with no trades are absent from the result rather than present with a
// zero: "已实现 0.00" on a book nobody has recorded a trade for is a claim about
// data that does not exist.
func (s *TradeService) RealizedByPortfolio(ctx context.Context, userID string) ([]PortfolioRealized, error) {
	trades, err := s.trades.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	byPortfolio := map[string][]domain.Trade{}
	order := []string{}
	for _, trade := range trades {
		if _, seen := byPortfolio[trade.PortfolioID]; !seen {
			order = append(order, trade.PortfolioID)
		}
		byPortfolio[trade.PortfolioID] = append(byPortfolio[trade.PortfolioID], trade)
	}
	out := make([]PortfolioRealized, 0, len(order))
	for _, portfolioID := range order {
		book := byPortfolio[portfolioID]
		basis := domain.BuildLedgerBasis(book)
		item := PortfolioRealized{
			PortfolioID:  portfolioID,
			RealizedPnL:  math.Round(basis.RealizedPnL*100) / 100,
			TradeCount:   len(book),
			SkippedCodes: basis.SkippedCodes,
		}
		sort.Strings(item.SkippedCodes)
		out = append(out, item)
	}
	return out, nil
}
