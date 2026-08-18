package application

import (
	"context"
	"sort"

	"market-backend/internal/domain"
)

// PortfolioRealized is one book's profit, both halves of it. It exists so a list
// of portfolios can show the figures without asking for each ledger in turn — N
// books meant N requests, which is why the cards had no P&L on them at all.
type PortfolioRealized struct {
	PortfolioID string `json:"portfolio_id"`
	// RealizedPnL is nil for a book with no trades recorded. "已实现 0.00" there is
	// a claim about data that does not exist.
	RealizedPnL *float64 `json:"realized_pnl,omitempty"`
	// TradeCount is the ledger's size, so a caller can tell "nothing banked yet"
	// from "banked exactly zero".
	TradeCount int `json:"trade_count"`
	// SkippedCodes names what the banked total leaves out — codes sold without a
	// share count cannot be amortized. A sum that drops them quietly reads as
	// complete.
	SkippedCodes []string `json:"skipped_codes,omitempty"`
	// UnrealizedPnL is the paper gain on what this book still holds, nil when it
	// holds positions but none of them carries a cost. UncostedCodes and
	// UncostedAmount say what that figure could not cover.
	UnrealizedPnL  *float64 `json:"unrealized_pnl,omitempty"`
	UncostedCodes  []string `json:"uncosted_codes,omitempty"`
	UncostedAmount float64  `json:"uncosted_amount,omitempty"`
	// TotalPnL is the two halves added, nil whenever either is unknown.
	TotalPnL *float64 `json:"total_pnl,omitempty"`
}

// RealizedByPortfolio derives every book's P&L in one pass over the account.
//
// Each portfolio is amortized against its own trades only, and its paper gain
// comes from its own holdings only. Pooling by code across books would net a buy
// in one against a sale in another, and the number on the card would then
// contradict the ledger tab that is supposed to explain it — the same invariant
// the dashboard total is built on.
//
// Every book the account owns is answered for, even one with no ledger: its paper
// gain is knowable and is half the answer. Books that exist only in the ledger (a
// portfolio deleted while its trades survived) are answered for too, rather than
// having their money vanish from every view at once.
func (s *TradeService) RealizedByPortfolio(ctx context.Context, userID string) ([]PortfolioRealized, error) {
	trades, err := s.trades.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	portfolios, err := s.portfolios.List(ctx, userID)
	if err != nil {
		return nil, err
	}

	byPortfolio := map[string][]domain.Trade{}
	order := []string{}
	seen := map[string]bool{}
	for _, portfolio := range portfolios {
		order = append(order, portfolio.ID)
		seen[portfolio.ID] = true
	}
	for _, trade := range trades {
		if !seen[trade.PortfolioID] {
			order = append(order, trade.PortfolioID)
			seen[trade.PortfolioID] = true
		}
		byPortfolio[trade.PortfolioID] = append(byPortfolio[trade.PortfolioID], trade)
	}
	holdings := map[string][]domain.Holding{}
	for _, portfolio := range portfolios {
		holdings[portfolio.ID] = portfolio.Holdings
	}

	out := make([]PortfolioRealized, 0, len(order))
	for _, portfolioID := range order {
		book := byPortfolio[portfolioID]
		basis := domain.BuildLedgerBasis(book)
		pnl := domain.BuildBookPnL(holdings[portfolioID], basis)

		item := PortfolioRealized{
			PortfolioID:    portfolioID,
			TradeCount:     len(book),
			SkippedCodes:   pnl.RealizedSkippedCodes,
			UnrealizedPnL:  pnl.Unrealized,
			UncostedCodes:  pnl.UncostedCodes,
			UncostedAmount: pnl.UncostedAmount,
		}
		// No ledger means no banked figure, and therefore no total: the sum of a
		// number and an unknown is not a number.
		if len(book) > 0 {
			realized := pnl.Realized
			item.RealizedPnL = &realized
			item.TotalPnL = pnl.Total
		}
		sort.Strings(item.SkippedCodes)
		out = append(out, item)
	}
	return out, nil
}
