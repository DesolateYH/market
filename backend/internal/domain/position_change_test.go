package domain

import "testing"

func priced(code string, amount, price float64) AnalyzedHolding {
	return AnalyzedHolding{Code: code, Amount: amount, Quote: AssetQuote{Code: code, Name: code + "名", Price: price}}
}

func unpriced(code string, amount float64) AnalyzedHolding {
	return AnalyzedHolding{Code: code, Amount: amount, Quote: AssetQuote{Code: code}}
}

func changeFor(t *testing.T, got PositionChanges, code string) PositionChange {
	t.Helper()
	for _, c := range got.Changes {
		if c.Code == code {
			return c
		}
	}
	t.Fatalf("no change reported for %s: %+v", code, got.Changes)
	return PositionChange{}
}

// The trap this whole type exists for: an amount-based holding's value moves with
// the market every single day. A diff on amounts alone reports "加仓 3%" on every
// position, every day, and the feature becomes noise nobody can read.
func TestDiffPositionsDoesNotCallAPriceMoveATrade(t *testing.T) {
	before := []AnalyzedHolding{priced("110022", 10000, 2.0)} // 5000 shares
	after := []AnalyzedHolding{priced("110022", 12000, 2.4)}  // still 5000 shares

	got := DiffPositions(before, after, "2026-07-01", "2026-08-01")

	if len(got.Changes) != 0 {
		t.Fatalf("a 20%% price move was reported as a trade: %+v", got.Changes)
	}
	if got.Unchanged != 1 {
		t.Fatalf("unchanged = %d, want 1", got.Unchanged)
	}
}

// The same amount with fewer shares behind it is a sale, even though the money
// did not move.
func TestDiffPositionsSeesATradeBehindAFlatAmount(t *testing.T) {
	before := []AnalyzedHolding{priced("110022", 10000, 2.0)} // 5000 shares
	after := []AnalyzedHolding{priced("110022", 10000, 2.5)}  // 4000 shares

	got := DiffPositions(before, after, "2026-07-01", "2026-08-01")

	change := changeFor(t, got, "110022")
	if change.Kind != PositionReduced {
		t.Fatalf("kind = %q, want reduced", change.Kind)
	}
	if change.SharesDelta == nil || *change.SharesDelta != -1000 {
		t.Fatalf("shares delta = %v, want -1000", change.SharesDelta)
	}
	if !change.Attributed {
		t.Fatal("a share-count move is exactly what attribution means")
	}
}

// Nothing about a price can make a position appear or disappear, so these two are
// always attributable — including for a holding nobody could price.
func TestDiffPositionsAlwaysAttributesAnAppearanceOrDisappearance(t *testing.T) {
	got := DiffPositions(
		[]AnalyzedHolding{unpriced("005827", 4000)},
		[]AnalyzedHolding{unpriced("159915", 3000)},
		"2026-07-01", "2026-08-01",
	)

	gone := changeFor(t, got, "005827")
	if gone.Kind != PositionRemoved || !gone.Attributed || gone.BeforeAmount != 4000 {
		t.Fatalf("removal not reported cleanly: %+v", gone)
	}
	added := changeFor(t, got, "159915")
	if added.Kind != PositionAdded || !added.Attributed || added.AfterAmount != 3000 {
		t.Fatalf("addition not reported cleanly: %+v", added)
	}
	if got.Unattributed != 0 {
		t.Fatalf("unattributed = %d; neither of these needed a price", got.Unattributed)
	}
}

// Without a price at both ends the amount move cannot be split into "you traded"
// and "the market moved". Reporting it as a trade would be a claim the data does
// not support; dropping it would hide a real change.
func TestDiffPositionsRefusesToAttributeAnUnpricedMove(t *testing.T) {
	got := DiffPositions(
		[]AnalyzedHolding{unpriced("005827", 4000)},
		[]AnalyzedHolding{unpriced("005827", 6000)},
		"2026-07-01", "2026-08-01",
	)

	change := changeFor(t, got, "005827")
	if change.Attributed {
		t.Fatal("an unpriced amount move cannot be attributed to a trade")
	}
	if change.SharesDelta != nil {
		t.Fatalf("shares delta = %v with no price to derive it from", *change.SharesDelta)
	}
	if got.Unattributed != 1 {
		t.Fatalf("unattributed = %d, want 1 so the caller can say so once", got.Unattributed)
	}
}

// An unpriced position that genuinely sat still is not a change.
func TestDiffPositionsLeavesAFlatUnpricedHoldingAlone(t *testing.T) {
	got := DiffPositions(
		[]AnalyzedHolding{unpriced("005827", 4000)},
		[]AnalyzedHolding{unpriced("005827", 4000)},
		"2026-07-01", "2026-08-01",
	)
	if len(got.Changes) != 0 || got.Unchanged != 1 {
		t.Fatalf("a flat holding was reported as a change: %+v", got)
	}
}

// Share counts come out of a division, so an exact == fails about as often as it
// succeeds. A rounding artefact is the same position, not a trade.
func TestDiffPositionsIgnoresShareCountDust(t *testing.T) {
	before := []AnalyzedHolding{priced("110022", 10000, 3.0)}
	after := []AnalyzedHolding{priced("110022", 10000.0001, 3.0)}

	got := DiffPositions(before, after, "2026-07-01", "2026-08-01")
	if len(got.Changes) != 0 {
		t.Fatalf("float dust was reported as a trade: %+v", got.Changes)
	}
}

// The count of what did not move is the denominator: three changes out of four
// positions is a rearranged book, three out of forty is a nudge.
func TestDiffPositionsCountsWhatDidNotMove(t *testing.T) {
	before := []AnalyzedHolding{priced("a", 100, 1), priced("b", 100, 1), priced("c", 100, 1)}
	after := []AnalyzedHolding{priced("a", 100, 1), priced("b", 100, 1), priced("c", 200, 1)}

	got := DiffPositions(before, after, "2026-07-01", "2026-08-01")
	if got.Unchanged != 2 || len(got.Changes) != 1 {
		t.Fatalf("unchanged=%d changes=%d", got.Unchanged, len(got.Changes))
	}
}

// The dates compared may be narrower than the window asked for: "近 30 天无变动"
// means something very different when the book only has two days of history.
func TestDiffPositionsReportsTheDatesItActuallyCompared(t *testing.T) {
	got := DiffPositions(nil, nil, "2026-07-20", "2026-07-22")
	if got.FromDate != "2026-07-20" || got.ToDate != "2026-07-22" {
		t.Fatalf("dates = %q..%q", got.FromDate, got.ToDate)
	}
	// An empty book compares cleanly rather than producing a nil slice the client
	// would have to guard.
	if got.Changes == nil {
		t.Fatal("changes must serialize as [] rather than null")
	}
}

// A code listed twice in one snapshot is one position; letting the last row win
// would report a phantom trade the next day.
func TestDiffPositionsSumsARepeatedCode(t *testing.T) {
	before := []AnalyzedHolding{priced("110022", 6000, 2), priced("110022", 4000, 2)}
	after := []AnalyzedHolding{priced("110022", 10000, 2)}

	got := DiffPositions(before, after, "2026-07-01", "2026-08-01")
	if len(got.Changes) != 0 {
		t.Fatalf("a split row was read as a change: %+v", got.Changes)
	}
}

// QuotePrice falls back through Price → Close → NetValue → EstimateValue, so the
// same fund can be snapshotted against its intraday estimate one day and its
// published NAV the next. The derived share count then moves by a few tenths of a
// percent with nobody having traded anything — and at 5,000 shares that is a
// dozen shares, thousands of times the float-dust tolerance.
//
// Nobody trades 0.3% of a position. A relative floor absorbs both the basis switch
// and the rounding, and still catches any trade worth reporting.
func TestDiffPositionsIgnoresAPriceBasisSwitch(t *testing.T) {
	// 10,000 held. Estimate 1.995 → 5012.5 shares; published NAV 2.000 → 5000.
	before := []AnalyzedHolding{{Code: "110022", Amount: 10000, Quote: AssetQuote{Code: "110022", EstimateValue: "1.995"}}}
	after := []AnalyzedHolding{{Code: "110022", Amount: 10000, Quote: AssetQuote{Code: "110022", NetValue: "2.000"}}}

	got := DiffPositions(before, after, "2026-07-01", "2026-07-02")

	if len(got.Changes) != 0 {
		t.Fatalf("a price-basis switch was reported as a trade: %+v", got.Changes)
	}
	if got.Unchanged != 1 {
		t.Fatalf("unchanged = %d, want 1", got.Unchanged)
	}
}

// The floor must not swallow a real trade. A 1% trim of a large position is small
// in percentage terms and still a deliberate act.
func TestDiffPositionsStillSeesASmallDeliberateTrim(t *testing.T) {
	before := []AnalyzedHolding{priced("110022", 100000, 2.0)} // 50,000 shares
	after := []AnalyzedHolding{priced("110022", 99000, 2.0)}   // 49,500 — a 1% trim

	got := DiffPositions(before, after, "2026-07-01", "2026-08-01")

	change := changeFor(t, got, "110022")
	if change.Kind != PositionReduced || change.SharesDelta == nil || *change.SharesDelta != -500 {
		t.Fatalf("a 1%% trim was swallowed: %+v", change)
	}
}

// A tiny position is not exempt: the floor is relative, so 0.3% of ¥100 is
// nothing, but a position that halves is a trade whatever its size.
func TestDiffPositionsSeesATradeInATinyPosition(t *testing.T) {
	before := []AnalyzedHolding{priced("110022", 100, 1)}
	after := []AnalyzedHolding{priced("110022", 50, 1)}

	got := DiffPositions(before, after, "2026-07-01", "2026-08-01")
	if len(got.Changes) != 1 {
		t.Fatalf("halving a small position is still a trade: %+v", got.Changes)
	}
}
