package application

import (
	"context"
	"sort"

	"market-backend/internal/domain"
)

// TradeExportRow is one ledger row with the book it belongs to.
//
// The per-portfolio export has no such column because the file is scoped by the
// route it came from. Account-wide it is the only thing separating five ledgers
// stacked in one file.
type TradeExportRow struct {
	PortfolioName string
	Trade         domain.Trade
}

// ExportAll is the whole account's ledger, grouped by book and oldest first
// inside each one.
//
// Grouping rather than one global date order: someone splitting this file back
// into per-book imports reads each book's rows in the order they appear, and the
// importer replays them in order — a same-day sale has to follow the buy it
// amortizes against. Interleaving the books by date breaks that the moment one
// book is pulled out on its own.
//
// A book deleted while its trades survived keeps its id as the label, so the rows
// do not vanish from the one place they can still be read.
func (s *TradeService) ExportAll(ctx context.Context, userID string) ([]TradeExportRow, error) {
	trades, err := s.trades.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	portfolios, err := s.portfolios.List(ctx, userID)
	if err != nil {
		return nil, err
	}

	names := make(map[string]string, len(portfolios))
	order := make([]string, 0, len(portfolios))
	for _, portfolio := range portfolios {
		names[portfolio.ID] = portfolio.Name
		order = append(order, portfolio.ID)
	}
	byBook := map[string][]domain.Trade{}
	for _, trade := range trades {
		if _, known := names[trade.PortfolioID]; !known {
			names[trade.PortfolioID] = trade.PortfolioID
			order = append(order, trade.PortfolioID)
		}
		byBook[trade.PortfolioID] = append(byBook[trade.PortfolioID], trade)
	}

	rows := make([]TradeExportRow, 0, len(trades))
	for _, portfolioID := range order {
		book := byBook[portfolioID]
		sort.SliceStable(book, func(i, j int) bool {
			if book[i].TradeDate != book[j].TradeDate {
				return book[i].TradeDate < book[j].TradeDate
			}
			return book[i].CreatedAt.Before(book[j].CreatedAt)
		})
		for _, trade := range book {
			rows = append(rows, TradeExportRow{PortfolioName: names[portfolioID], Trade: trade})
		}
	}
	return rows, nil
}
