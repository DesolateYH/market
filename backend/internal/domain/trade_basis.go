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
	// FeeTotal is every fee recorded in the ledger.
	//
	// It is already inside RealizedPnL — a buy's fee raises the cost and a sale's
	// lowers the proceeds — so this is not a further deduction. It is here because
	// fees are real money that only ever appeared one row at a time, and the total is
	// the answer to "am I trading too much". Codes whose cost could not be amortized
	// still paid theirs, so they count: dropping them would understate the figure for
	// exactly the book most worth looking at.
	FeeTotal float64 `json:"fee_total"`
	// ByYear decomposes RealizedPnL by the year the money was banked in, newest
	// first. Years with no realizing event are absent rather than zero.
	ByYear []YearlyRealized `json:"by_year,omitempty"`
}

// YearlyRealized is one calendar year's share of the banked P&L.
//
// It cannot be produced by slicing the ledger into years and amortizing each
// separately: the cost carried into 2026 was paid in 2025, and a 2026-only walk
// has no basis to amortize against. Attribution happens inside the single walk,
// at the moment of each sale.
type YearlyRealized struct {
	Year        string  `json:"year"`
	RealizedPnL float64 `json:"realized_pnl"`
	// RealizingCount is how many sales and dividends this figure is made of —
	// only the ones actually counted, so it never disagrees with the amount.
	RealizingCount int `json:"realizing_count"`
	// SkippedCodes are codes that realized something this year but could not be
	// amortized. Without them the year reads as complete while missing a sale.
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
	// Year attribution lives beside the amortization state rather than inside it:
	// it is only merged into the totals once a code turns out to be amortizable
	// at all, and that is not known until the walk is over.
	banked := map[string]map[string]float64{}
	realizingYears := map[string]map[string]int{}
	bank := func(code, tradeDate string, amount float64) {
		year := tradeYear(tradeDate)
		if year == "" {
			return
		}
		if banked[code] == nil {
			banked[code] = map[string]float64{}
		}
		banked[code][year] += amount
	}
	touch := func(code, tradeDate string) {
		year := tradeYear(tradeDate)
		if year == "" {
			return
		}
		if realizingYears[code] == nil {
			realizingYears[code] = map[string]int{}
		}
		realizingYears[code][year]++
	}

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
			// Marked before the amortization can bail out: a sale whose shares
			// are missing still happened in this year, and the year has to be
			// able to say so.
			touch(trade.Code, trade.TradeDate)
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
			bank(trade.Code, trade.TradeDate, trade.Amount-trade.Fee-removed)
		case TradeSideDividend:
			state.out.DividendAmount += trade.Amount
			state.realized += trade.Amount - trade.Fee
			bank(trade.Code, trade.TradeDate, trade.Amount-trade.Fee)
			touch(trade.Code, trade.TradeDate)
		}
	}

	amortizable := map[string]bool{}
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
		basis.FeeTotal += out.FeeAmount
		if out.RealizedPnL != nil {
			basis.RealizedPnL += *out.RealizedPnL
			amortizable[out.Code] = true
		} else {
			basis.SkippedCodes = append(basis.SkippedCodes, out.Code)
		}
	}
	basis.ByYear = foldYears(order, amortizable, banked, realizingYears)
	sort.Slice(basis.ByCode, func(i, j int) bool { return basis.ByCode[i].Code < basis.ByCode[j].Code })
	sort.Strings(basis.SkippedCodes)
	basis.NetInvested = round2(basis.NetInvested)
	basis.FeeTotal = round2(basis.FeeTotal)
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

// tradeYear is the calendar year of a trade date. Dates are validated on the way
// in, so anything shorter than a year here is a row this ledger cannot place in
// time and is left out rather than filed under "".
func tradeYear(tradeDate string) string {
	if len(tradeDate) < 4 {
		return ""
	}
	return tradeDate[:4]
}

// foldYears merges every amortizable code's per-year figures into one series,
// newest first, and names the codes each year had to leave out.
//
// A code that could not be amortized contributes no money to any year — its
// realized P&L is unknown, not zero — but the years it traded in still list it.
// Otherwise a year reads as complete while a sale is missing from it.
func foldYears(order []string, amortizable map[string]bool,
	banked map[string]map[string]float64, realizingYears map[string]map[string]int) []YearlyRealized {
	totals := map[string]float64{}
	counts := map[string]int{}
	skipped := map[string][]string{}
	years := map[string]bool{}

	for _, code := range order {
		for year, count := range realizingYears[code] {
			years[year] = true
			if !amortizable[code] {
				skipped[year] = append(skipped[year], code)
				continue
			}
			counts[year] += count
			totals[year] += banked[code][year]
		}
	}
	if len(years) == 0 {
		return nil
	}
	out := make([]YearlyRealized, 0, len(years))
	for year := range years {
		codes := skipped[year]
		sort.Strings(codes)
		out = append(out, YearlyRealized{
			Year:           year,
			RealizedPnL:    round2(totals[year]),
			RealizingCount: counts[year],
			SkippedCodes:   codes,
		})
	}
	// Newest first: "what did I bank this year" is the question being asked.
	sort.Slice(out, func(i, j int) bool { return out[i].Year > out[j].Year })
	return out
}
