package domain

import (
	"math"
	"sort"
)

// CodeBasis is everything one code's ledger adds up to.
//
// The pointer fields are the point of this type: a cost basis that cannot be
// derived is nil, never 0. Zero is a real, believable cost — it lands in the same
// field a user types by hand and turns "we don't know" into "you paid nothing",
// which makes every derived 收益率 look spectacular.
type CodeBasis struct {
	Code            string   `json:"code"`
	Name            string   `json:"name,omitempty"`
	BuyAmount       float64  `json:"buy_amount"`
	SellAmount      float64  `json:"sell_amount"`
	DividendAmount  float64  `json:"dividend_amount"`
	FeeAmount       float64  `json:"fee_amount"`
	RemainingCost   *float64 `json:"remaining_cost,omitempty"`
	RemainingShares *float64 `json:"remaining_shares,omitempty"`
	RealizedPnL     *float64 `json:"realized_pnl,omitempty"`
	Closed          bool     `json:"closed"`
	Unknown         string   `json:"unknown,omitempty"`
	TradeCount      int      `json:"trade_count"`
	FirstDate       string   `json:"first_date,omitempty"`
	LastDate        string   `json:"last_date,omitempty"`
}

// LedgerBasis is the portfolio-level roll-up.
type LedgerBasis struct {
	ByCode []CodeBasis `json:"by_code"`
	// NetInvested is cash in minus cash out (买入 + 费用 − 卖出 − 分红). It needs no
	// shares and no amortization, so it stays correct even for codes whose cost
	// basis is unknown — which is exactly why it is reported separately.
	NetInvested float64 `json:"net_invested"`
	// RealizedPnL sums only the codes that could be computed. SkippedCodes names
	// the rest: a total that silently drops them reads as complete.
	RealizedPnL  float64  `json:"realized_pnl"`
	SkippedCodes []string `json:"skipped_codes,omitempty"`
}

// BuildLedgerBasis derives cost basis and realized P&L from a ledger.
//
// Amortization uses the moving weighted average, not FIFO: it is the method
// Chinese fund platforms show ("持仓成本价"), so a figure derived here matches
// what the user sees in their broker app. FIFO on the same ledger produces a
// different realized number, so the choice is pinned by test rather than left
// implicit.
//
// Trades are sorted by trade date, then by the order they were recorded — a buy
// and a sell on the same day amortize differently depending which came first,
// and the ledger's own insertion order is the only evidence available.
//
// The sort is stable and has no further tie-breaker, so rows recorded in the same
// instant keep the caller's order: callers must pass them oldest-first. Falling
// back to comparing ids would be deterministic but meaningless — a uuid ordering
// would decide the amortization.
func BuildLedgerBasis(trades []Trade) LedgerBasis {
	basis := LedgerBasis{ByCode: []CodeBasis{}}
	if len(trades) == 0 {
		return basis
	}

	ordered := make([]Trade, len(trades))
	copy(ordered, trades)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].TradeDate != ordered[j].TradeDate {
			return ordered[i].TradeDate < ordered[j].TradeDate
		}
		return ordered[i].CreatedAt.Before(ordered[j].CreatedAt)
	})

	type running struct {
		out CodeBasis
		// shares/cost track the moving average. sharesKnown goes false the moment
		// a buy or sell arrives without shares; it only matters once something is
		// sold, so a buy-only history stays computable.
		shares      float64
		cost        float64
		sharesKnown bool
		realized    float64
		sold        bool
	}
	states := map[string]*running{}
	order := []string{}

	for _, trade := range ordered {
		state, ok := states[trade.Code]
		if !ok {
			state = &running{sharesKnown: true}
			state.out.Code = trade.Code
			states[trade.Code] = state
			order = append(order, trade.Code)
		}
		if trade.Name != "" {
			state.out.Name = trade.Name
		}
		state.out.TradeCount++
		if state.out.FirstDate == "" {
			state.out.FirstDate = trade.TradeDate
		}
		state.out.LastDate = trade.TradeDate
		state.out.FeeAmount += trade.Fee

		switch trade.Side {
		case TradeSideBuy:
			state.out.BuyAmount += trade.Amount
			state.cost += trade.Amount + trade.Fee
			if trade.Shares == nil {
				state.sharesKnown = false
			} else {
				state.shares += *trade.Shares
			}
		case TradeSideSell:
			state.out.SellAmount += trade.Amount
			state.sold = true
			if trade.Shares == nil {
				state.sharesKnown = false
				break
			}
			if state.out.Unknown != "" {
				break
			}
			if !state.sharesKnown {
				break
			}
			if *trade.Shares > state.shares+shareTolerance {
				state.out.Unknown = "卖出份额多于买入份额，请检查该标的的流水"
				break
			}
			removed := 0.0
			if state.shares > 0 {
				removed = state.cost / state.shares * *trade.Shares
			}
			state.cost -= removed
			state.shares -= *trade.Shares
			if state.shares < shareTolerance {
				// Absorb the rounding dust of a full exit rather than leaving a
				// 0.0000001-share position that reads as "still holding".
				state.shares = 0
				state.cost = 0
			}
			state.realized += trade.Amount - trade.Fee - removed
		case TradeSideDividend:
			state.out.DividendAmount += trade.Amount
			state.realized += trade.Amount - trade.Fee
		}
	}

	for _, code := range order {
		state := states[code]
		out := state.out
		switch {
		case out.Unknown != "":
			// Already explained (an impossible sale).
		case state.sold && !state.sharesKnown:
			out.Unknown = "有卖出记录但缺少份额，无法摊销成本"
		default:
			cost := round2(state.cost)
			out.RemainingCost = &cost
			realized := round2(state.realized)
			out.RealizedPnL = &realized
			if state.sharesKnown {
				shares := state.shares
				out.RemainingShares = &shares
			}
			out.Closed = state.sold && state.sharesKnown && state.shares == 0
		}
		out.BuyAmount = round2(out.BuyAmount)
		out.SellAmount = round2(out.SellAmount)
		out.DividendAmount = round2(out.DividendAmount)
		out.FeeAmount = round2(out.FeeAmount)
		basis.ByCode = append(basis.ByCode, out)

		basis.NetInvested += out.BuyAmount + out.FeeAmount - out.SellAmount - out.DividendAmount
		if out.RealizedPnL != nil {
			basis.RealizedPnL += *out.RealizedPnL
		} else {
			basis.SkippedCodes = append(basis.SkippedCodes, out.Code)
		}
	}
	sort.Slice(basis.ByCode, func(i, j int) bool { return basis.ByCode[i].Code < basis.ByCode[j].Code })
	sort.Strings(basis.SkippedCodes)
	basis.NetInvested = round2(basis.NetInvested)
	basis.RealizedPnL = round2(basis.RealizedPnL)
	return basis
}

// shareTolerance forgives float dust when comparing share counts. Fund shares
// carry two decimals upstream but arrive through division, so an exact == on a
// full redemption fails about as often as it succeeds.
const shareTolerance = 1e-6

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}
