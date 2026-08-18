package application

import (
	"context"
	"math"
	"sort"

	"market-backend/internal/domain"
)

// CodeRealized is what one code has done across the whole account.
//
// It answers "which fund actually made me money", which was reachable only one
// book at a time inside a tab — and never for a code held in several books.
type CodeRealized struct {
	Code string `json:"code"`
	Name string `json:"name,omitempty"`
	// RealizedPnL sums only the books whose cost could be amortized;
	// UnamortizedBooks is how many were left out. It is a plain number rather than
	// a pointer because a code with a ledger has at least a 0 to report — the buy
	// total beside it is what says whether that 0 means "never sold".
	RealizedPnL      float64 `json:"realized_pnl"`
	UnamortizedBooks int     `json:"unamortized_books,omitempty"`
	BuyAmount        float64 `json:"buy_amount"`
	SellAmount       float64 `json:"sell_amount"`
	DividendAmount   float64 `json:"dividend_amount"`
	TradeCount       int     `json:"trade_count"`
	// BookCount is how many portfolios traded it, so a reader can tell one
	// position from the same code held in three books.
	BookCount int    `json:"book_count"`
	FirstDate string `json:"first_date,omitempty"`
	LastDate  string `json:"last_date,omitempty"`
}

// RealizedByCode rolls the account's ledger up per code, biggest banked figure
// first.
//
// Each (book, code) pair is amortized on its own and only then summed. Pooling a
// code across books would price one book's sale off another book's cost, which is
// the invariant every other realized figure in this app holds.
//
// Order is biggest-first rather than worst-first: the question is which holding
// earned its place, and the losers are one scroll away either way.
func (s *TradeService) RealizedByCode(ctx context.Context, userID string) ([]CodeRealized, error) {
	trades, err := s.trades.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	byBook := map[string][]domain.Trade{}
	for _, trade := range trades {
		byBook[trade.PortfolioID] = append(byBook[trade.PortfolioID], trade)
	}
	rows := map[string]*CodeRealized{}
	order := []string{}
	for _, book := range byBook {
		for _, perCode := range domain.BuildLedgerBasis(book).ByCode {
			row, ok := rows[perCode.Code]
			if !ok {
				row = &CodeRealized{Code: perCode.Code}
				rows[perCode.Code] = row
				order = append(order, perCode.Code)
			}
			if perCode.Name != "" {
				row.Name = perCode.Name
			}
			row.BuyAmount += perCode.BuyAmount
			row.SellAmount += perCode.SellAmount
			row.DividendAmount += perCode.DividendAmount
			row.TradeCount += perCode.TradeCount
			row.BookCount++
			if perCode.RealizedPnL != nil {
				row.RealizedPnL += *perCode.RealizedPnL
			} else {
				row.UnamortizedBooks++
			}
			if row.FirstDate == "" || (perCode.FirstDate != "" && perCode.FirstDate < row.FirstDate) {
				row.FirstDate = perCode.FirstDate
			}
			if perCode.LastDate > row.LastDate {
				row.LastDate = perCode.LastDate
			}
		}
	}

	out := make([]CodeRealized, 0, len(order))
	for _, code := range order {
		row := *rows[code]
		row.RealizedPnL = math.Round(row.RealizedPnL*100) / 100
		row.BuyAmount = math.Round(row.BuyAmount*100) / 100
		row.SellAmount = math.Round(row.SellAmount*100) / 100
		row.DividendAmount = math.Round(row.DividendAmount*100) / 100
		out = append(out, row)
	}
	// Code as the tie-breaker: map iteration decided the order otherwise, so two
	// codes that banked the same amount would swap places between requests.
	sort.Slice(out, func(i, j int) bool {
		if out[i].RealizedPnL != out[j].RealizedPnL {
			return out[i].RealizedPnL > out[j].RealizedPnL
		}
		return out[i].Code < out[j].Code
	})
	return out, nil
}
