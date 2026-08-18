package domain

// BookPnL splits one book's profit into the part that is banked and the part
// that is still on the table.
//
// The two halves lived in different places and were never added up: 已实现盈亏
// on the portfolio card, 持有收益 as a column in the holdings table. "How much
// have I made on this book" had no answer anywhere in the app.
type BookPnL struct {
	Realized float64 `json:"realized_pnl"`
	// RealizedSkippedCodes are the codes the banked figure could not amortize.
	// Carried here so one block can state both gaps at once.
	RealizedSkippedCodes []string `json:"realized_skipped_codes,omitempty"`
	// Unrealized is nil when the book holds positions but none of them has a cost
	// recorded. 0 would claim the book is exactly break-even on everything it
	// holds — the same lie a 0 cost basis tells about a return rate. A book that
	// holds nothing at all is a genuine 0: there is nothing on the table.
	Unrealized *float64 `json:"unrealized_pnl,omitempty"`
	// Total is nil whenever Unrealized is. The sum of a number and an unknown is
	// not a number.
	Total *float64 `json:"total_pnl,omitempty"`
	// UncostedCodes are held positions with no cost recorded. They contribute
	// nothing to Unrealized, and UncostedAmount is how much money that is — a
	// caveat without its size cannot be judged.
	UncostedCodes  []string `json:"uncosted_codes,omitempty"`
	UncostedAmount float64  `json:"uncosted_amount,omitempty"`
	// CostedAmount is the market value the unrealized figure does cover, so the
	// reader can see its denominator next to it.
	CostedAmount float64 `json:"costed_amount,omitempty"`
}

// BuildBookPnL combines a book's holdings with what its ledger banked.
//
// Unrealized sums the stored HoldingGain of the positions that carry a cost —
// not a fresh 金额 − 成本 subtraction. The two agree whenever the row was written
// by this app (TradeService.ApplyCostBasis writes both from one subtraction),
// but a hand-edited row can disagree, and 持有收益 is the number every table and
// card in the app already renders. Re-deriving it here would put two different
// figures for the same position on the same screen.
//
// A cost of 0 counts as unrecorded: that is what an unfilled form field leaves
// behind, and reading it as "acquired for free" turns the whole position into
// profit.
func BuildBookPnL(holdings []Holding, basis LedgerBasis) BookPnL {
	out := BookPnL{
		Realized:             round2(basis.RealizedPnL),
		RealizedSkippedCodes: basis.SkippedCodes,
	}

	unrealized := 0.0
	costed := 0
	for _, holding := range holdings {
		if holding.CostAmount <= 0 {
			out.UncostedCodes = append(out.UncostedCodes, holding.Code)
			out.UncostedAmount += holding.Amount
			continue
		}
		unrealized += holding.HoldingGain
		out.CostedAmount += holding.Amount
		costed++
	}
	out.UncostedAmount = round2(out.UncostedAmount)
	out.CostedAmount = round2(out.CostedAmount)

	// Nothing held is a real zero; something held with no cost recorded is not.
	if costed == 0 && len(holdings) > 0 {
		return out
	}
	value := round2(unrealized)
	out.Unrealized = &value
	total := round2(out.Realized + value)
	out.Total = &total
	return out
}
