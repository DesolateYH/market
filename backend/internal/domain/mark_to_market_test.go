package domain

import (
	"strings"
	"testing"
)

// ledgerOf builds a share-only ledger map, for the cases that are not about cost.
func ledgerOf(shares map[string]float64) map[string]LedgerPosition {
	out := make(map[string]LedgerPosition, len(shares))
	for code, n := range shares {
		out[code] = LedgerPosition{Shares: n}
	}
	return out
}

// The whole point: the amounts in a book are typed in by hand and nothing refreshes
// them, so a book is stale the moment the market moves. Where the ledger knows the
// share count, this is a multiplication the app can do.
func TestMarkToMarketValuesAHoldingAtTheCurrentPrice(t *testing.T) {
	holdings := []Holding{{Code: "110022", Name: "易方达消费", Amount: 10000, CostAmount: 9000}}
	ledger := ledgerOf(map[string]float64{"110022": 5000})
	quotes := map[string]AssetQuote{"110022": {Code: "110022", NetValue: "2.2000", Date: "2026-08-19"}}

	got, skipped, _ := MarkToMarket(holdings, ledger, quotes)
	if len(skipped) != 0 {
		t.Fatalf("skipped = %+v", skipped)
	}
	if len(got) != 1 {
		t.Fatalf("suggestions = %+v", got)
	}
	if got[0].Amount != 11000 {
		t.Fatalf("amount = %.2f, want 5000 × 2.20", got[0].Amount)
	}
	if got[0].Delta != 1000 {
		t.Fatalf("delta = %.2f, want 1000", got[0].Delta)
	}
	// The basis has to travel with the number: 净值 on 2026-08-19 is yesterday's
	// close, and a reader accepting the figure is entitled to know that.
	if got[0].Basis.Label != "净值" || got[0].Basis.Date != "2026-08-19" {
		t.Fatalf("basis = %+v", got[0].Basis)
	}
	// Cost comes through untouched so the caller can keep 持有收益 consistent.
	if got[0].CostAmount != 9000 {
		t.Fatalf("cost = %.2f", got[0].CostAmount)
	}
}

// Shares come from the ledger, never from dividing the recorded amount by the price
// — that would make the suggestion equal to the amount it exists to replace.
func TestMarkToMarketNeedsTheLedgerForShares(t *testing.T) {
	holdings := []Holding{{Code: "005827", Amount: 4000}}
	quotes := map[string]AssetQuote{"005827": {Code: "005827", NetValue: "1.5"}}

	got, skipped, _ := MarkToMarket(holdings, map[string]LedgerPosition{}, quotes)
	if len(got) != 0 {
		t.Fatalf("valued a holding with no ledger: %+v", got)
	}
	if len(skipped) != 1 || !strings.Contains(skipped[0].Reason, "流水") {
		t.Fatalf("skip = %+v", skipped)
	}
}

// A ledger that says the position is closed while the book still carries an amount
// is two records disagreeing. Writing either one silently would destroy the evidence.
func TestMarkToMarketRefusesAClosedPositionThatStillCarriesMoney(t *testing.T) {
	holdings := []Holding{{Code: "110022", Amount: 10000}}
	ledger := ledgerOf(map[string]float64{"110022": 0})
	quotes := map[string]AssetQuote{"110022": {Code: "110022", NetValue: "2.2"}}

	got, skipped, _ := MarkToMarket(holdings, ledger, quotes)
	if len(got) != 0 {
		t.Fatalf("marked a closed position: %+v", got)
	}
	if len(skipped) != 1 || !strings.Contains(skipped[0].Reason, "清仓") {
		t.Fatalf("skip = %+v", skipped)
	}
}

// No quote is not a reason to leave a stale number in place quietly.
func TestMarkToMarketReportsAMissingQuote(t *testing.T) {
	holdings := []Holding{{Code: "110022", Amount: 10000}}
	ledger := ledgerOf(map[string]float64{"110022": 5000})

	got, skipped, _ := MarkToMarket(holdings, ledger, map[string]AssetQuote{})
	if len(got) != 0 || len(skipped) != 1 {
		t.Fatalf("got=%+v skipped=%+v", got, skipped)
	}
	if !strings.Contains(skipped[0].Reason, "行情") {
		t.Fatalf("reason = %q", skipped[0].Reason)
	}
}

// A quote that arrived but carries no usable number is a different failure from no
// quote at all, and the reader can act on the difference.
func TestMarkToMarketReportsAnUnpriceableQuote(t *testing.T) {
	holdings := []Holding{{Code: "110022", Amount: 10000}}
	ledger := ledgerOf(map[string]float64{"110022": 5000})
	quotes := map[string]AssetQuote{"110022": {Code: "110022", Name: "易方达消费"}}

	_, skipped, _ := MarkToMarket(holdings, ledger, quotes)
	if len(skipped) != 1 || !strings.Contains(skipped[0].Reason, "没有可用价格") {
		t.Fatalf("skip = %+v", skipped)
	}
}

// Every holding lands in exactly one list. One silently in neither would leave a
// book that is part fresh and part months old, looking uniformly current.
func TestMarkToMarketAccountsForEveryHolding(t *testing.T) {
	holdings := []Holding{
		{Code: "110022", Amount: 10000},
		{Code: "005827", Amount: 4000},
		{Code: "600519", Amount: 8000},
	}
	ledger := ledgerOf(map[string]float64{"110022": 5000, "600519": 100})
	quotes := map[string]AssetQuote{"110022": {NetValue: "2.2"}}

	got, skipped, _ := MarkToMarket(holdings, ledger, quotes)
	if len(got)+len(skipped) != len(holdings) {
		t.Fatalf("%d suggestions + %d skips for %d holdings", len(got), len(skipped), len(holdings))
	}
}

// An intraday estimate is a guess the fund company revises after the close. A value
// built on one will move again on its own, which the reader has to be told.
func TestMarkToMarketMarksAnEstimateAsAnEstimate(t *testing.T) {
	holdings := []Holding{{Code: "110022", Amount: 10000}}
	ledger := ledgerOf(map[string]float64{"110022": 5000})
	quotes := map[string]AssetQuote{"110022": {EstimateValue: "2.1", Date: "2026-08-20"}}

	got, _, _ := MarkToMarket(holdings, ledger, quotes)
	if len(got) != 1 || !got[0].Basis.Estimated {
		t.Fatalf("basis = %+v", got[0].Basis)
	}
	if note := AsOfNote(got); !strings.Contains(note, "盘中估值") || !strings.Contains(note, "修正") {
		t.Fatalf("note = %q", note)
	}
}

// The note is what the reader checks before accepting the numbers.
func TestAsOfNoteNamesThePriceAndTheDay(t *testing.T) {
	got := AsOfNote([]MarkSuggestion{
		{Basis: PriceBasis{Label: "净值", Date: "2026-08-19"}},
		{Basis: PriceBasis{Label: "净值", Date: "2026-08-19"}},
	})
	if got != "按2026-08-19的净值" {
		t.Fatalf("note = %q", got)
	}
}

// Mixed sources have to say so rather than picking the flattering one.
func TestAsOfNoteReportsEveryBasisInPlay(t *testing.T) {
	got := AsOfNote([]MarkSuggestion{
		{Basis: PriceBasis{Label: "净值", Date: "2026-08-19"}},
		{Basis: PriceBasis{Label: "收盘价", Date: "2026-08-20"}},
	})
	for _, want := range []string{"净值", "收盘价", "2026-08-19", "2026-08-20"} {
		if !strings.Contains(got, want) {
			t.Fatalf("note %q is missing %q", got, want)
		}
	}
}

func TestAsOfNoteIsEmptyWithNothingToDescribe(t *testing.T) {
	if got := AsOfNote(nil); got != "" {
		t.Fatalf("note = %q", got)
	}
}

// Rewriting a row to a value a few cents away costs a changed row and an updated
// timestamp, and makes the book look freshly maintained for nothing.
func TestMaterialIgnoresARoundingSizedMove(t *testing.T) {
	if (MarkSuggestion{CurrentAmount: 10000, Amount: 10020, Delta: 20}).Material() {
		t.Fatal("a 0.2% move should not be written")
	}
	if !(MarkSuggestion{CurrentAmount: 10000, Amount: 11000, Delta: 1000}).Material() {
		t.Fatal("a 10% move is a real move")
	}
	// A tiny position is not exempt: the floor is relative.
	if !(MarkSuggestion{CurrentAmount: 100, Amount: 50, Delta: -50}).Material() {
		t.Fatal("halving a small position is a real move")
	}
}

// QuotePriceBasis must agree with QuotePrice about which number is the price, or two
// screens would show two different values for the same holding.
func TestQuotePriceBasisAgreesWithQuotePrice(t *testing.T) {
	for _, q := range []AssetQuote{
		{Price: 12.5},
		{Close: 11.5},
		{NetValue: "2.2"},
		{EstimateValue: "2.1"},
		{Price: 12.5, Close: 11.5, NetValue: "2.2"},
		{},
	} {
		want, wantOK := QuotePrice(q)
		got, gotOK := QuotePriceBasis(q)
		if wantOK != gotOK || got.Price != want {
			t.Fatalf("for %+v: QuotePrice=%v/%v QuotePriceBasis=%v/%v", q, want, wantOK, got.Price, gotOK)
		}
	}
}

// The holdings table allows the same code on more than one row — DiffPositions sums
// them for exactly that reason. The ledger's share count belongs to the position, not
// to either row, so valuing both rows at the full count would double the position and
// silently inflate the whole book.
func TestMarkToMarketRefusesADuplicatedCode(t *testing.T) {
	holdings := []Holding{
		{Code: "110022", Name: "易方达消费", Amount: 6000},
		{Code: "110022", Name: "易方达消费", Amount: 4000},
	}
	ledger := ledgerOf(map[string]float64{"110022": 5000})
	quotes := map[string]AssetQuote{"110022": {NetValue: "2.2"}}

	got, skipped, _ := MarkToMarket(holdings, ledger, quotes)
	if len(got) != 0 {
		t.Fatalf("valued a duplicated code: %+v", got)
	}
	if len(skipped) != 2 {
		t.Fatalf("both rows have to be accounted for: %+v", skipped)
	}
	for _, s := range skipped {
		if !strings.Contains(s.Reason, "多行") {
			t.Fatalf("reason does not name the cause: %q", s.Reason)
		}
	}
}

// Normalization has to be applied before deciding a code is duplicated, or the same
// position written two ways would be valued at the full share count twice.
func TestMarkToMarketSpotsADuplicateAcrossCodeSpellings(t *testing.T) {
	holdings := []Holding{{Code: "110022", Amount: 6000}, {Code: " 110022 ", Amount: 4000}}
	ledger := ledgerOf(map[string]float64{"110022": 5000})
	quotes := map[string]AssetQuote{"110022": {NetValue: "2.2"}}

	got, skipped, _ := MarkToMarket(holdings, ledger, quotes)
	if len(got) != 0 || len(skipped) != 2 {
		t.Fatalf("got=%+v skipped=%+v", got, skipped)
	}
}

// One row per code is the normal case and must stay untouched by the guard.
func TestMarkToMarketValuesDistinctCodesNormally(t *testing.T) {
	holdings := []Holding{{Code: "110022", Amount: 6000}, {Code: "005827", Amount: 4000}}
	ledger := ledgerOf(map[string]float64{"110022": 3000, "005827": 2000})
	quotes := map[string]AssetQuote{"110022": {NetValue: "2.2"}, "005827": {NetValue: "2.1"}}

	got, skipped, _ := MarkToMarket(holdings, ledger, quotes)
	if len(got) != 2 || len(skipped) != 0 {
		t.Fatalf("got=%+v skipped=%+v", got, skipped)
	}
}

// Recording a buy does not touch the holdings, so a code bought and never added sits
// in the ledger while being invisible to every figure in the app. Iterating the
// holdings alone could never find it.
func TestMarkToMarketReportsALedgerPositionTheBookNeverListed(t *testing.T) {
	cost := 9000.0
	ledger := map[string]LedgerPosition{
		"110022": {Shares: 5000, Cost: &cost, Name: "易方达消费"},
	}
	quotes := map[string]AssetQuote{"110022": {NetValue: "2.2", Date: "2026-08-19"}}

	got, skipped, missing := MarkToMarket(nil, ledger, quotes)
	if len(got) != 0 || len(skipped) != 0 {
		t.Fatalf("got=%+v skipped=%+v", got, skipped)
	}
	if len(missing) != 1 {
		t.Fatalf("missing = %+v", missing)
	}
	if missing[0].Amount != 11000 || missing[0].CurrentAmount != 0 {
		t.Fatalf("missing position = %+v", missing[0])
	}
	// The cost comes along, or a newly added holding would show its whole value as
	// profit.
	if missing[0].CostAmount != 9000 {
		t.Fatalf("cost = %.2f", missing[0].CostAmount)
	}
	if missing[0].Name != "易方达消费" {
		t.Fatalf("name = %q", missing[0].Name)
	}
}

// A code the book already lists is not missing, however stale its amount.
func TestMarkToMarketDoesNotCallAListedCodeMissing(t *testing.T) {
	holdings := []Holding{{Code: "110022", Amount: 10000}}
	ledger := map[string]LedgerPosition{"110022": {Shares: 5000}}
	quotes := map[string]AssetQuote{"110022": {NetValue: "2.2"}}

	got, _, missing := MarkToMarket(holdings, ledger, quotes)
	if len(got) != 1 || len(missing) != 0 {
		t.Fatalf("got=%+v missing=%+v", got, missing)
	}
}

// Nothing is left of a closed position, so there is nothing to add.
func TestMarkToMarketDoesNotOfferToAddAClosedPosition(t *testing.T) {
	ledger := map[string]LedgerPosition{"110022": {Shares: 0}}
	quotes := map[string]AssetQuote{"110022": {NetValue: "2.2"}}

	_, _, missing := MarkToMarket(nil, ledger, quotes)
	if len(missing) != 0 {
		t.Fatalf("offered to add a closed position: %+v", missing)
	}
}

// A position nobody can price is still worth naming: the reader is holding something
// the app cannot show them.
func TestMarkToMarketNamesAnUnpriceableMissingPosition(t *testing.T) {
	ledger := map[string]LedgerPosition{"110022": {Shares: 5000, Name: "易方达消费"}}

	_, skipped, missing := MarkToMarket(nil, ledger, map[string]AssetQuote{})
	if len(missing) != 0 {
		t.Fatalf("missing = %+v", missing)
	}
	if len(skipped) != 1 || !strings.Contains(skipped[0].Reason, "持仓表里没有") {
		t.Fatalf("skipped = %+v", skipped)
	}
}

// A ledger with no cost for the position leaves the cost at zero rather than
// inventing one — and the caller must not then compute a gain against it.
func TestMarkToMarketLeavesAnUnknownCostAtZero(t *testing.T) {
	ledger := map[string]LedgerPosition{"110022": {Shares: 5000}}
	quotes := map[string]AssetQuote{"110022": {NetValue: "2.2"}}

	_, _, missing := MarkToMarket(nil, ledger, quotes)
	if len(missing) != 1 || missing[0].CostAmount != 0 {
		t.Fatalf("missing = %+v", missing)
	}
}

// The report has to be stable between requests, or the same account produces a
// different order every time the map is walked.
func TestMarkToMarketReportsMissingPositionsInAStableOrder(t *testing.T) {
	ledger := map[string]LedgerPosition{
		"600519": {Shares: 100}, "005827": {Shares: 200}, "110022": {Shares: 300},
	}
	quotes := map[string]AssetQuote{
		"600519": {NetValue: "1"}, "005827": {NetValue: "1"}, "110022": {NetValue: "1"},
	}

	for i := 0; i < 5; i++ {
		_, _, missing := MarkToMarket(nil, ledger, quotes)
		if len(missing) != 3 {
			t.Fatalf("missing = %+v", missing)
		}
		if missing[0].Code != "005827" || missing[1].Code != "110022" || missing[2].Code != "600519" {
			t.Fatalf("unstable order: %+v", missing)
		}
	}
}

// Found by running the thing: after an apply, a newly added position showed 持有收益
// (it came with its ledger cost) while an existing one beside it showed nothing,
// because filling an existing row's cost is a different action. Two rows behaving
// differently for an unstated reason reads as a bug.
func TestMarkToMarketFlagsAHoldingWhoseCostTheLedgerKnows(t *testing.T) {
	cost := 9000.0
	holdings := []Holding{{Code: "110022", Amount: 10000}} // no cost recorded
	ledger := map[string]LedgerPosition{"110022": {Shares: 5000, Cost: &cost}}
	quotes := map[string]AssetQuote{"110022": {NetValue: "2.2"}}

	got, _, _ := MarkToMarket(holdings, ledger, quotes)
	if len(got) != 1 || !got[0].CostGap {
		t.Fatalf("suggestion = %+v", got)
	}
}

// A holding that already has a cost is not a gap, whatever the ledger says: this
// feature does not overwrite a cost someone typed in.
func TestMarkToMarketDoesNotFlagAHoldingThatHasACost(t *testing.T) {
	cost := 9000.0
	holdings := []Holding{{Code: "110022", Amount: 10000, CostAmount: 8000}}
	ledger := map[string]LedgerPosition{"110022": {Shares: 5000, Cost: &cost}}
	quotes := map[string]AssetQuote{"110022": {NetValue: "2.2"}}

	got, _, _ := MarkToMarket(holdings, ledger, quotes)
	if got[0].CostGap {
		t.Fatalf("flagged a holding that already has a cost: %+v", got[0])
	}
}

// No ledger cost means nothing to point at.
func TestMarkToMarketDoesNotFlagAGapTheLedgerCannotFill(t *testing.T) {
	holdings := []Holding{{Code: "110022", Amount: 10000}}
	ledger := map[string]LedgerPosition{"110022": {Shares: 5000}}
	quotes := map[string]AssetQuote{"110022": {NetValue: "2.2"}}

	got, _, _ := MarkToMarket(holdings, ledger, quotes)
	if got[0].CostGap {
		t.Fatalf("flagged a gap with no ledger cost: %+v", got[0])
	}
}

// A fund split or 份额折算 changes the share count without producing a trade, so the
// ledger's count silently stops matching reality — and this feature multiplies that
// count by a price and writes it over a real money figure. The app cannot tell a split
// from a book nobody has updated in a year, so it says so instead of choosing.
func TestMarkToMarketFlagsASuspiciouslyLargeMove(t *testing.T) {
	holdings := []Holding{{Code: "110022", Amount: 10000}}
	// Half the recorded value: what a 1:2 split looks like from the ledger's side.
	ledger := ledgerOf(map[string]float64{"110022": 5000})
	quotes := map[string]AssetQuote{"110022": {NetValue: "1.0"}}

	got, _, _ := MarkToMarket(holdings, ledger, quotes)
	if len(got) != 1 {
		t.Fatalf("suggestions = %+v", got)
	}
	if !got[0].LargeMove {
		t.Fatalf("a −50%% rewrite was offered without comment: %+v", got[0])
	}
}

// An ordinary market move must not be flagged, or the warning stops meaning anything.
func TestMarkToMarketDoesNotFlagAnOrdinaryMove(t *testing.T) {
	holdings := []Holding{{Code: "110022", Amount: 10000}}
	ledger := ledgerOf(map[string]float64{"110022": 5000})
	quotes := map[string]AssetQuote{"110022": {NetValue: "2.2"}} // +10%

	got, _, _ := MarkToMarket(holdings, ledger, quotes)
	if got[0].LargeMove {
		t.Fatalf("a 10%% move was flagged: %+v", got[0])
	}
}

// A position being added for the first time has nothing to differ from, so the
// comparison is meaningless there.
func TestMarkToMarketDoesNotFlagANewlyAddedPosition(t *testing.T) {
	ledger := map[string]LedgerPosition{"110022": {Shares: 5000}}
	quotes := map[string]AssetQuote{"110022": {NetValue: "2.2"}}

	_, _, missing := MarkToMarket(nil, ledger, quotes)
	if len(missing) != 1 || missing[0].LargeMove {
		t.Fatalf("missing = %+v", missing)
	}
}

// A row recorded as zero is not evidence of anything either.
func TestMarkToMarketDoesNotFlagAMoveFromZero(t *testing.T) {
	holdings := []Holding{{Code: "110022", Amount: 0}}
	ledger := ledgerOf(map[string]float64{"110022": 5000})
	quotes := map[string]AssetQuote{"110022": {NetValue: "2.2"}}

	got, _, _ := MarkToMarket(holdings, ledger, quotes)
	if got[0].LargeMove {
		t.Fatalf("flagged a move from a zero row: %+v", got[0])
	}
}
