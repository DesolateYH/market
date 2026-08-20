package domain

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// PriceBasis names which of a quote's several numbers a value was computed from,
// and the day it belongs to.
//
// It exists because "按最新行情" is a claim the app cannot honestly make without
// saying which price and when: a fund's published net value is yesterday's close,
// its intraday estimate is a guess the fund company publishes and later revises,
// and a share's last trade may be from Friday. A figure derived from any of them is
// only as good as the reader's ability to see which.
type PriceBasis struct {
	Price float64 `json:"price"`
	// Label is the Chinese name of the field the price came from.
	Label string `json:"label"`
	// Date is the day the price belongs to, empty when the quote did not say.
	Date string `json:"date,omitempty"`
	// Estimated marks an intraday estimate rather than a settled price. The fund
	// company revises these after the close, so a value built on one will move
	// again on its own.
	Estimated bool `json:"estimated,omitempty"`
}

// QuotePriceBasis is QuotePrice with the provenance kept.
//
// The fallback order is identical, deliberately: two functions disagreeing about
// which number is "the price" would put two different values on one screen.
func QuotePriceBasis(q AssetQuote) (PriceBasis, bool) {
	switch {
	case q.Price != 0:
		return PriceBasis{Price: q.Price, Label: "最新价", Date: firstNonEmpty(q.TradeDate, q.Date)}, true
	case q.Close != 0:
		return PriceBasis{Price: q.Close, Label: "收盘价", Date: firstNonEmpty(q.TradeDate, q.Date)}, true
	}
	if v, ok := parsePrice(q.NetValue); ok {
		return PriceBasis{Price: v, Label: "净值", Date: q.Date}, true
	}
	if v, ok := parsePrice(q.EstimateValue); ok {
		return PriceBasis{Price: v, Label: "盘中估值", Date: q.Date, Estimated: true}, true
	}
	return PriceBasis{}, false
}

func parsePrice(s string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || v == 0 {
		return 0, false
	}
	return v, true
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// MarkSuggestion is what one holding would be worth at the current price.
type MarkSuggestion struct {
	Code string `json:"code"`
	Name string `json:"name,omitempty"`
	// CurrentAmount is what the user has recorded today.
	CurrentAmount float64 `json:"current_amount"`
	// Shares comes from the trade ledger, not from dividing the recorded amount by
	// a price: deriving it that way would make the suggestion equal to the amount it
	// is meant to replace.
	Shares float64    `json:"shares"`
	Basis  PriceBasis `json:"basis"`
	Amount float64    `json:"amount"`
	Delta  float64    `json:"delta"`
	// DividendCaveat marks a value whose share count may be understated because the
	// position has dividends in its ledger and a reinvested one adds no shares here.
	DividendCaveat bool `json:"dividend_caveat,omitempty"`
	// LargeMove marks a rewrite big enough to be worth a second look.
	//
	// A fund split or 份额折算 changes the share count without producing a trade, so
	// the ledger's count silently stops matching reality — and that count is what
	// gets multiplied by a price here. The app cannot tell a split from a book nobody
	// has updated in a year, so it flags the size of the difference instead of
	// choosing between the two explanations.
	LargeMove bool `json:"large_move,omitempty"`
	// CostGap marks a holding with no recorded cost whose ledger knows one.
	//
	// Filling it is a different action (回填到持仓成本) on purpose: overwriting a cost
	// someone typed in is not this feature's business. But leaving the row silently
	// without 持有收益, beside a newly added row that has one, reads as a bug rather
	// than as a second thing to do.
	CostGap bool `json:"cost_gap,omitempty"`
	// CostAmount carries through so the caller can keep 持有收益 consistent.
	CostAmount float64 `json:"-"`
}

// LedgerPosition is what the trade ledger knows about one code.
//
// A struct rather than parallel maps: the shares and the cost have to stay together,
// because a position added from the ledger wants both — an amount with no cost beside
// it would show the whole thing as profit.
type LedgerPosition struct {
	Shares float64
	// Cost is the position's remaining cost, nil when the ledger could not amortize
	// it. Never 0 in that case: 0 would claim the position was free.
	Cost *float64
	Name string
	// HasDividends marks a position whose ledger contains a dividend.
	//
	// The app models a dividend as cash: it never adds shares. A reinvested dividend
	// recorded that way therefore understates the share count, and this figure is
	// multiplied by a price to overwrite a real money number — so the caveat has to
	// travel to the reader rather than be discovered from a wrong total.
	HasDividends bool
}

// MarkSkip is a holding that cannot be marked, and why.
//
// Every holding lands in exactly one of the two lists. A holding silently missing
// from both would leave the user with a book that is part fresh and part months old,
// looking uniformly current.
type MarkSkip struct {
	Code   string `json:"code"`
	Name   string `json:"name,omitempty"`
	Reason string `json:"reason"`
}

// MarkToMarket works out what each holding is worth now.
//
// The amounts in a book are market values typed in by hand; nothing in the app
// refreshes them, so a book goes stale the moment the market moves. Where the ledger
// knows how many shares are held and a price is available, that is a multiplication
// the app can do for the user — and where either is missing it says so rather than
// guessing, because a wrong amount is worse than an old one the reader knows is old.
//
// It also reports positions the ledger holds that the book does not list at all.
// Recording a buy does not touch the holdings, so a code bought and never added is
// invisible to every figure in the app while sitting in the ledger — and iterating
// the holdings alone could never find it.
//
// ledger comes from the trade ledger and quoteByCode from the market cache; both are
// keyed by normalized code.
func MarkToMarket(
	holdings []Holding,
	ledger map[string]LedgerPosition,
	quoteByCode map[string]AssetQuote,
) ([]MarkSuggestion, []MarkSkip, []MarkSuggestion) {
	suggestions := []MarkSuggestion{}
	skipped := []MarkSkip{}
	missing := []MarkSuggestion{}

	// A code may appear on more than one row — DiffPositions sums repeated codes for
	// exactly that reason. The ledger's share count belongs to the position, so
	// valuing each row at the full count would double the position and inflate the
	// whole book. Splitting it between the rows would be inventing an allocation the
	// ledger does not have, so both rows are reported instead.
	rowsPerCode := map[string]int{}
	for _, h := range holdings {
		rowsPerCode[NormalizeCode(h.Code)]++
	}

	for _, h := range holdings {
		code := NormalizeCode(h.Code)
		name := strings.TrimSpace(h.Name)
		skip := func(reason string) {
			skipped = append(skipped, MarkSkip{Code: h.Code, Name: name, Reason: reason})
		}

		if rowsPerCode[code] > 1 {
			skip("持仓里这个代码有多行，份额没法对应到某一行——请先把它们合并成一行")
			continue
		}

		position, known := ledger[code]
		shares := position.Shares
		switch {
		case !known:
			skip("流水里没有这个标的，算不出持有份额")
			continue
		case shares <= 0:
			// Closed in the ledger but still carrying an amount: the two records
			// disagree, and picking one silently would destroy the evidence.
			skip("流水显示已清仓（份额 0），但持仓里还有金额，请先核对流水")
			continue
		}

		quote, hasQuote := quoteByCode[code]
		if !hasQuote {
			skip("这次取不到行情")
			continue
		}
		basis, priced := QuotePriceBasis(quote)
		if !priced {
			skip("行情里没有可用价格")
			continue
		}

		amount := roundMoney(shares * basis.Price)
		if name == "" {
			name = strings.TrimSpace(quote.Name)
		}
		suggestions = append(suggestions, MarkSuggestion{
			Code: h.Code, Name: name, CurrentAmount: h.Amount,
			Shares: shares, Basis: basis,
			Amount: amount, Delta: roundMoney(amount - h.Amount),
			CostAmount: h.CostAmount, DividendCaveat: position.HasDividends,
			CostGap: h.CostAmount <= 0 && position.Cost != nil && *position.Cost > 0,
			// Nothing to compare against when the row was recorded as zero.
			LargeMove: h.Amount > 0 && math.Abs(amount-h.Amount) > h.Amount*largeMoveFraction,
		})
	}

	// Positions the ledger holds and the book never listed. Sorted so the report is
	// stable rather than following map order.
	listed := map[string]bool{}
	for _, h := range holdings {
		listed[NormalizeCode(h.Code)] = true
	}
	codes := make([]string, 0, len(ledger))
	for code := range ledger {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	for _, code := range codes {
		position := ledger[code]
		if listed[code] || position.Shares <= 0 {
			// Nothing left of a closed position, so nothing to add.
			continue
		}
		basis, priced := QuotePriceBasis(quoteByCode[code])
		if !priced {
			// Worth naming: the reader is holding something the app cannot show them.
			skipped = append(skipped, MarkSkip{
				Code: code, Name: position.Name,
				Reason: "流水里有这个标的但持仓表里没有，而且这次取不到它的价格",
			})
			continue
		}
		amount := roundMoney(position.Shares * basis.Price)
		suggestion := MarkSuggestion{
			Code: code, Name: position.Name, CurrentAmount: 0,
			Shares: position.Shares, Basis: basis,
			Amount: amount, Delta: amount, DividendCaveat: position.HasDividends,
		}
		if position.Cost != nil {
			suggestion.CostAmount = *position.Cost
		}
		missing = append(missing, suggestion)
	}
	return suggestions, skipped, missing
}

// largeMoveFraction is the size of rewrite that earns a warning.
//
// High enough to be rare for anyone who updates every month or two, low enough to
// catch the split cases (a 1:2 split halves the ledger's implied value). A book nobody
// has touched in a year can move this much honestly, which is why the wording asks
// rather than asserts.
const largeMoveFraction = 0.4

// markMoveFloor is the fraction of a position an amount has to move by before it is
// worth rewriting.
//
// Rewriting a row to a value a few cents away costs the reader a changed row, an
// updated timestamp and nothing else — while making the book look freshly maintained.
// The same 0.5% reasoning as the position-change floor: below it the difference is
// rounding and price-basis noise rather than a market move.
const markMoveFloor = 0.005

// Material reports whether a suggestion is worth writing.
func (m MarkSuggestion) Material() bool {
	scale := math.Max(math.Abs(m.CurrentAmount), math.Abs(m.Amount))
	// An absolute floor underneath, for a position rounding to nothing.
	return math.Abs(m.Delta) > math.Max(0.01, scale*markMoveFloor)
}

// AsOfNote describes the prices a set of suggestions was built from.
//
// One sentence for the whole operation rather than a label per row: the dates are
// almost always the same, and "按 2026-08-19 的净值" is the thing the reader has to
// see before accepting the numbers.
func AsOfNote(suggestions []MarkSuggestion) string {
	if len(suggestions) == 0 {
		return ""
	}
	labels := map[string]bool{}
	dates := map[string]bool{}
	estimated := 0
	for _, s := range suggestions {
		labels[s.Basis.Label] = true
		if s.Basis.Date != "" {
			dates[s.Basis.Date] = true
		}
		if s.Basis.Estimated {
			estimated++
		}
	}
	note := "按" + joinSorted(dates, "、") + "的" + joinSorted(labels, "/")
	if len(dates) == 0 {
		note = "按" + joinSorted(labels, "/")
	}
	if estimated > 0 {
		note += fmt.Sprintf("；其中 %d 个用的是盘中估值，收盘后基金公司还会修正", estimated)
	}
	return note
}

func joinSorted(set map[string]bool, sep string) string {
	out := make([]string, 0, len(set))
	for v := range set {
		out = append(out, v)
	}
	sort.Strings(out)
	return strings.Join(out, sep)
}
