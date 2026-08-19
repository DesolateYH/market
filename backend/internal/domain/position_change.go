package domain

import (
	"math"
	"sort"
)

// PositionChangeKind is what happened to one code between two observations.
type PositionChangeKind string

const (
	PositionAdded     PositionChangeKind = "added"
	PositionRemoved   PositionChangeKind = "removed"
	PositionIncreased PositionChangeKind = "increased"
	PositionReduced   PositionChangeKind = "reduced"
)

// PositionChange is one code's movement between two observations.
//
// The distinction this type exists to make: an amount-based holding's value moves
// every day with the market, so "金额变大了" is not "你加仓了". A change is only
// reported as a trade when the share count moved, which needs a usable price at
// both ends. Where that cannot be established, Attributed is false and the amounts
// are reported without calling them a trade.
type PositionChange struct {
	Code string             `json:"code"`
	Name string             `json:"name,omitempty"`
	Kind PositionChangeKind `json:"kind"`
	// BeforeAmount and AfterAmount are the market values at each end.
	BeforeAmount float64 `json:"before_amount"`
	AfterAmount  float64 `json:"after_amount"`
	// SharesDelta is how many shares were added or removed. nil when either end
	// had no usable price — the change is real but its cause is unknown.
	SharesDelta *float64 `json:"shares_delta,omitempty"`
	// Attributed says the movement was established from the share count rather
	// than inferred from the amount. A false here is why the UI must not say
	// "加仓" about the row.
	Attributed bool `json:"attributed"`
}

// PositionChanges is the movement of a whole book between two observations.
type PositionChanges struct {
	// FromDate and ToDate are the observation dates actually compared, which may
	// be narrower than the window asked for. Stating them is the point: "近 30 天
	// 无变动" reads very differently when the book only has two days of history.
	FromDate string           `json:"from_date"`
	ToDate   string           `json:"to_date"`
	Changes  []PositionChange `json:"changes"`
	// Unchanged is how many codes were held at both ends and did not move. It is
	// the denominator for "3 处变动" — three out of four is a rearranged book,
	// three out of forty is a nudge.
	Unchanged int `json:"unchanged"`
	// Unattributed counts the changes whose cause could not be established from a
	// share count. Carried separately so a caller can say so once rather than
	// per row.
	Unattributed int `json:"unattributed"`
}

// shareMoveFloor is the fraction of a position a share count must move by before
// it counts as a trade.
//
// An absolute epsilon is not enough. Shares are derived as amount/price, and
// QuotePrice falls back through Price → Close → NetValue → EstimateValue — so the
// same fund snapshotted against its intraday estimate one day and its published
// NAV the next yields a share count a few tenths of a percent apart with nobody
// having traded. At 5,000 shares that is a dozen shares, thousands of times any
// float-dust epsilon.
//
// 0.5% is above that wobble and far below any deliberate trade: nobody trims half
// a percent of a position on purpose. The floor is relative, so a small position
// is not exempt — one that halves is a trade whatever its size.
const shareMoveFloor = 0.005

// shareDustTolerance is the absolute floor underneath it, for a position whose
// share count is itself near zero and where a percentage of nothing is nothing.
const shareDustTolerance = 1e-4

// DiffPositions reports what moved in a book between two observations.
//
// Both sides are the holdings as recorded at that moment, with whatever quote was
// attached. A code present on one side only is unambiguous — nothing about a price
// can make a position appear or disappear — so those are always attributed. For a
// code on both sides the amounts alone say nothing: they move with the market
// every day. The share count is what distinguishes a trade from a price move, and
// it needs a usable price at both ends, exactly as the performance curve's
// cash-flow attribution does.
func DiffPositions(before, after []AnalyzedHolding, fromDate, toDate string) PositionChanges {
	out := PositionChanges{FromDate: fromDate, ToDate: toDate, Changes: []PositionChange{}}

	type side struct {
		amount float64
		shares float64
		priced bool
		name   string
	}
	index := func(holdings []AnalyzedHolding) map[string]side {
		m := make(map[string]side, len(holdings))
		for _, h := range holdings {
			s := side{amount: h.Amount, name: h.Quote.Name}
			if price, ok := QuotePrice(h.Quote); ok && price > 0 {
				s.shares, s.priced = h.Amount/price, true
			}
			// A code repeated inside one snapshot is one position: sum it rather
			// than letting the last row win.
			if prev, seen := m[h.Code]; seen {
				s.amount += prev.amount
				s.shares += prev.shares
				s.priced = s.priced && prev.priced
				if s.name == "" {
					s.name = prev.name
				}
			}
			m[h.Code] = s
		}
		return m
	}
	from, to := index(before), index(after)

	codes := make([]string, 0, len(from)+len(to))
	seen := map[string]bool{}
	for _, m := range []map[string]side{from, to} {
		for code := range m {
			if !seen[code] {
				seen[code] = true
				codes = append(codes, code)
			}
		}
	}
	sort.Strings(codes)

	for _, code := range codes {
		a, hadBefore := from[code]
		b, hasAfter := to[code]
		name := b.name
		if name == "" {
			name = a.name
		}

		switch {
		case !hadBefore:
			// Nothing about a price can make a position appear.
			out.Changes = append(out.Changes, PositionChange{
				Code: code, Name: name, Kind: PositionAdded,
				AfterAmount: b.amount, Attributed: true,
			})
		case !hasAfter:
			out.Changes = append(out.Changes, PositionChange{
				Code: code, Name: name, Kind: PositionRemoved,
				BeforeAmount: a.amount, Attributed: true,
			})
		case a.priced && b.priced:
			delta := b.shares - a.shares
			// Measured against the larger side: against the smaller one, a position
			// that doubled would have to clear only half a percent of its old self.
			scale := math.Max(math.Abs(a.shares), math.Abs(b.shares))
			if math.Abs(delta) <= math.Max(shareDustTolerance, scale*shareMoveFloor) {
				out.Unchanged++
				continue
			}
			kind := PositionIncreased
			if delta < 0 {
				kind = PositionReduced
			}
			rounded := math.Round(delta*10000) / 10000
			out.Changes = append(out.Changes, PositionChange{
				Code: code, Name: name, Kind: kind,
				BeforeAmount: a.amount, AfterAmount: b.amount,
				SharesDelta: &rounded, Attributed: true,
			})
		default:
			// No usable price on one side, so the amount move cannot be split into
			// "you traded" and "the market moved". Reported without a claim about
			// which — an unpriced holding that sat still all month would otherwise
			// have to be called a trade or dropped, and both are wrong.
			if math.Abs(b.amount-a.amount) < 0.005 {
				out.Unchanged++
				continue
			}
			kind := PositionIncreased
			if b.amount < a.amount {
				kind = PositionReduced
			}
			out.Unattributed++
			out.Changes = append(out.Changes, PositionChange{
				Code: code, Name: name, Kind: kind,
				BeforeAmount: a.amount, AfterAmount: b.amount,
			})
		}
	}
	return out
}
