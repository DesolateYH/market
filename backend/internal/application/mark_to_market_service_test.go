package application

import (
	"context"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

type stubMarkQuotes struct {
	quotes     map[string]domain.AssetQuote
	askedCodes []string
}

func (s *stubMarkQuotes) Quotes(_ context.Context, _ string, codes []string) (map[string]domain.AssetQuote, []string) {
	s.askedCodes = codes
	return s.quotes, nil
}

// markService wires a book, its ledger and a quote source. Trades go in through the
// store's own Create so they land in the order the service will read them.
func markService(t *testing.T, holdings []domain.Holding, trades []domain.Trade, quotes *stubMarkQuotes) (*TradeService, *fakeTradePortfolios) {
	t.Helper()
	books := &fakeTradePortfolios{owned: map[string]domain.Portfolio{
		"p1": {ID: "p1", Name: "主组合", Holdings: holdings},
	}}
	store := newFakeTradeStore()
	for _, trade := range trades {
		if _, err := store.Create(context.Background(), "u1", trade); err != nil {
			t.Fatalf("seed trade: %v", err)
		}
	}
	svc := NewTradeService(store, books)
	if quotes != nil {
		svc = svc.WithQuotes(quotes)
	}
	return svc, books
}

func markTrade(code string, side domain.TradeSide, date string, amount, shares float64) domain.Trade {
	s := shares
	return domain.Trade{
		PortfolioID: "p1", Code: code, Side: side, TradeDate: date,
		Amount: amount, Shares: &s,
	}
}

// The feature exists because the amounts in a book are typed in by hand: the ledger
// knows the shares, the quote knows the price, and the multiplication is the app's to
// do rather than the user's.
func TestMarkToMarketPreviewValuesTheBook(t *testing.T) {
	svc, _ := markService(t,
		[]domain.Holding{{Code: "110022", Name: "易方达消费", Amount: 10000, CostAmount: 9000}},
		[]domain.Trade{markTrade("110022", domain.TradeSideBuy, "2026-01-05", 10000, 5000)},
		&stubMarkQuotes{quotes: map[string]domain.AssetQuote{
			"110022": {Code: "110022", NetValue: "2.2000", Date: "2026-08-19"},
		}},
	)

	view, err := svc.MarkToMarketPreview(context.Background(), "u1", "p1")
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(view.Suggestions) != 1 || view.Suggestions[0].Amount != 11000 {
		t.Fatalf("suggestions = %+v", view.Suggestions)
	}
	if view.Changed != 1 {
		t.Fatalf("changed = %d", view.Changed)
	}
	// The reader has to see which price before accepting the number.
	if !strings.Contains(view.AsOfNote, "2026-08-19") || !strings.Contains(view.AsOfNote, "净值") {
		t.Fatalf("as-of note = %q", view.AsOfNote)
	}
}

// A preview must not write anything: it exists so the user sees before and after
// first, since this overwrites numbers they typed in.
func TestMarkToMarketPreviewWritesNothing(t *testing.T) {
	svc, books := markService(t,
		[]domain.Holding{{Code: "110022", Amount: 10000}},
		[]domain.Trade{markTrade("110022", domain.TradeSideBuy, "2026-01-05", 10000, 5000)},
		&stubMarkQuotes{quotes: map[string]domain.AssetQuote{"110022": {NetValue: "2.2"}}},
	)

	if _, err := svc.MarkToMarketPreview(context.Background(), "u1", "p1"); err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(books.updated) != 0 {
		t.Fatalf("the preview wrote %d times", len(books.updated))
	}
}

func TestApplyMarkToMarketWritesTheAmountAndKeepsGainConsistent(t *testing.T) {
	svc, books := markService(t,
		[]domain.Holding{{Code: "110022", Amount: 10000, CostAmount: 9000, HoldingGain: 1000}},
		[]domain.Trade{markTrade("110022", domain.TradeSideBuy, "2026-01-05", 9000, 5000)},
		&stubMarkQuotes{quotes: map[string]domain.AssetQuote{"110022": {NetValue: "2.2"}}},
	)

	result, err := svc.ApplyMarkToMarket(context.Background(), "u1", "p1")
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if result.Applied != 1 {
		t.Fatalf("applied = %d", result.Applied)
	}
	got := books.owned["p1"].Holdings[0]
	if got.Amount != 11000 {
		t.Fatalf("amount = %.2f", got.Amount)
	}
	// 持有收益 is 金额 − 成本 everywhere else; leaving 1000 would put two disagreeing
	// numbers on one row.
	if got.HoldingGain != 2000 {
		t.Fatalf("holding gain = %.2f, want 11000 − 9000", got.HoldingGain)
	}
}

// A holding with no recorded cost has no gain to compute; a gain against zero cost
// would report the entire position as profit.
func TestApplyMarkToMarketLeavesGainAloneWithoutACost(t *testing.T) {
	svc, books := markService(t,
		[]domain.Holding{{Code: "110022", Amount: 10000}},
		[]domain.Trade{markTrade("110022", domain.TradeSideBuy, "2026-01-05", 10000, 5000)},
		&stubMarkQuotes{quotes: map[string]domain.AssetQuote{"110022": {NetValue: "2.2"}}},
	)

	if _, err := svc.ApplyMarkToMarket(context.Background(), "u1", "p1"); err != nil {
		t.Fatalf("apply: %v", err)
	}
	got := books.owned["p1"].Holdings[0]
	if got.Amount != 11000 {
		t.Fatalf("amount = %.2f", got.Amount)
	}
	if got.HoldingGain != 0 {
		t.Fatalf("holding gain = %.2f, want it left alone", got.HoldingGain)
	}
}

// A holding the app cannot price must keep its hand-entered amount. The point is to
// stop needing that number, not to destroy it on the way.
func TestApplyMarkToMarketLeavesUnpriceableHoldingsAlone(t *testing.T) {
	svc, books := markService(t,
		[]domain.Holding{
			{Code: "110022", Amount: 10000},
			{Code: "005827", Amount: 4000}, // no ledger
		},
		[]domain.Trade{markTrade("110022", domain.TradeSideBuy, "2026-01-05", 10000, 5000)},
		&stubMarkQuotes{quotes: map[string]domain.AssetQuote{"110022": {NetValue: "2.2"}}},
	)

	result, err := svc.ApplyMarkToMarket(context.Background(), "u1", "p1")
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if result.Applied != 1 || len(result.Skipped) != 1 {
		t.Fatalf("applied=%d skipped=%+v", result.Applied, result.Skipped)
	}
	byCode := map[string]domain.Holding{}
	for _, h := range books.owned["p1"].Holdings {
		byCode[h.Code] = h
	}
	if byCode["005827"].Amount != 4000 {
		t.Fatalf("an unpriceable holding was overwritten: %.2f", byCode["005827"].Amount)
	}
}

// An operation that changed nothing must not move updated_at — that timestamp is
// exactly what the dashboard reads to say how fresh the amounts are, so a no-op
// write would make a stale book look freshly maintained.
func TestApplyMarkToMarketDoesNotWriteWhenNothingMoves(t *testing.T) {
	svc, books := markService(t,
		[]domain.Holding{{Code: "110022", Amount: 11000}},
		[]domain.Trade{markTrade("110022", domain.TradeSideBuy, "2026-01-05", 10000, 5000)},
		&stubMarkQuotes{quotes: map[string]domain.AssetQuote{"110022": {NetValue: "2.2"}}},
	)

	result, err := svc.ApplyMarkToMarket(context.Background(), "u1", "p1")
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if result.Applied != 0 {
		t.Fatalf("applied = %d for an already-current amount", result.Applied)
	}
	if len(books.updated) != 0 {
		t.Fatalf("wrote %d times for a no-op", len(books.updated))
	}
}

// A code whose amortization failed has no trustworthy share count, so it is reported
// rather than valued off a number the ledger itself does not stand behind.
func TestMarkToMarketIgnoresACodeWithUnknownAmortization(t *testing.T) {
	// A sale with no shares recorded leaves the code's basis unknown.
	trades := []domain.Trade{
		markTrade("110022", domain.TradeSideBuy, "2026-01-05", 10000, 5000),
		{PortfolioID: "p1", Code: "110022", Side: domain.TradeSideSell, TradeDate: "2026-02-05", Amount: 2000},
	}
	svc, _ := markService(t,
		[]domain.Holding{{Code: "110022", Amount: 8000}},
		trades,
		&stubMarkQuotes{quotes: map[string]domain.AssetQuote{"110022": {NetValue: "2.2"}}},
	)

	view, err := svc.MarkToMarketPreview(context.Background(), "u1", "p1")
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(view.Suggestions) != 0 {
		t.Fatalf("valued a code with unknown amortization: %+v", view.Suggestions)
	}
	if len(view.Skipped) != 1 {
		t.Fatalf("skipped = %+v", view.Skipped)
	}
}

// Without a quote source there is nothing to value, and saying so once beats
// repeating one deployment-level fact on every row.
func TestMarkToMarketWithoutAQuoteSource(t *testing.T) {
	svc, _ := markService(t,
		[]domain.Holding{{Code: "110022", Amount: 10000}},
		[]domain.Trade{markTrade("110022", domain.TradeSideBuy, "2026-01-05", 10000, 5000)},
		nil,
	)

	view, err := svc.MarkToMarketPreview(context.Background(), "u1", "p1")
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(view.Suggestions) != 0 || len(view.Skipped) != 0 {
		t.Fatalf("view = %+v", view)
	}
	if !strings.Contains(view.Note, "行情源") {
		t.Fatalf("note = %q", view.Note)
	}
}

// An empty book and a book nothing can price must not read the same.
func TestMarkToMarketDistinguishesAnEmptyBookFromAnUnpriceableOne(t *testing.T) {
	empty, _ := markService(t, nil, nil, &stubMarkQuotes{})
	emptyView, _ := empty.MarkToMarketPreview(context.Background(), "u1", "p1")
	if !strings.Contains(emptyView.Note, "还没有持仓") {
		t.Fatalf("empty note = %q", emptyView.Note)
	}

	noLedger, _ := markService(t,
		[]domain.Holding{{Code: "110022", Amount: 10000}}, nil,
		&stubMarkQuotes{quotes: map[string]domain.AssetQuote{"110022": {NetValue: "2.2"}}},
	)
	view, _ := noLedger.MarkToMarketPreview(context.Background(), "u1", "p1")
	if !strings.Contains(view.Note, "交易流水") {
		t.Fatalf("no-ledger note = %q", view.Note)
	}
}

// Already current is its own answer: neither an error nor a silent empty screen.
func TestMarkToMarketSaysWhenNothingNeedsChanging(t *testing.T) {
	svc, _ := markService(t,
		[]domain.Holding{{Code: "110022", Amount: 11000}},
		[]domain.Trade{markTrade("110022", domain.TradeSideBuy, "2026-01-05", 10000, 5000)},
		&stubMarkQuotes{quotes: map[string]domain.AssetQuote{"110022": {NetValue: "2.2"}}},
	)

	view, _ := svc.MarkToMarketPreview(context.Background(), "u1", "p1")
	if view.Changed != 0 || !strings.Contains(view.Note, "没有需要改的") {
		t.Fatalf("view = %+v", view)
	}
}

// One batch for the whole book rather than a request per holding.
func TestMarkToMarketAsksForEveryCodeAtOnce(t *testing.T) {
	quotes := &stubMarkQuotes{quotes: map[string]domain.AssetQuote{}}
	svc, _ := markService(t,
		[]domain.Holding{{Code: "110022", Amount: 1}, {Code: "005827", Amount: 1}},
		[]domain.Trade{markTrade("110022", domain.TradeSideBuy, "2026-01-05", 10000, 5000)},
		quotes,
	)

	if _, err := svc.MarkToMarketPreview(context.Background(), "u1", "p1"); err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(quotes.askedCodes) != 2 {
		t.Fatalf("asked for %+v", quotes.askedCodes)
	}
}

func TestMarkToMarketOnAMissingBook(t *testing.T) {
	svc, _ := markService(t, nil, nil, &stubMarkQuotes{})
	if _, err := svc.MarkToMarketPreview(context.Background(), "u1", "nope"); err == nil {
		t.Fatal("expected a not-found for a book that does not exist")
	}
}

// End to end: a book with the same code on two rows must come back unchanged rather
// than with its position counted twice.
func TestApplyMarkToMarketDoesNotDoubleADuplicatedCode(t *testing.T) {
	svc, books := markService(t,
		[]domain.Holding{{Code: "110022", Amount: 6000}, {Code: "110022", Amount: 4000}},
		[]domain.Trade{markTrade("110022", domain.TradeSideBuy, "2026-01-05", 9000, 5000)},
		&stubMarkQuotes{quotes: map[string]domain.AssetQuote{"110022": {NetValue: "2.2"}}},
	)

	result, err := svc.ApplyMarkToMarket(context.Background(), "u1", "p1")
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if result.Applied != 0 {
		t.Fatalf("applied = %d for a duplicated code", result.Applied)
	}
	total := 0.0
	for _, h := range books.owned["p1"].Holdings {
		total += h.Amount
	}
	if total != 10000 {
		t.Fatalf("book total = %.2f, want the original 10000", total)
	}
	if len(result.Skipped) != 2 {
		t.Fatalf("skipped = %+v", result.Skipped)
	}
}

// Recording a buy does not touch the holdings, so someone who logged a trade and
// forgot to add the position has a real holding invisible to the account total, the
// industry mix and every alert.
func TestMarkToMarketPreviewReportsALedgerPositionTheBookNeverListed(t *testing.T) {
	svc, _ := markService(t,
		nil, // the book lists nothing
		[]domain.Trade{markTrade("110022", domain.TradeSideBuy, "2026-01-05", 9000, 5000)},
		&stubMarkQuotes{quotes: map[string]domain.AssetQuote{"110022": {NetValue: "2.2", Date: "2026-08-19"}}},
	)

	view, err := svc.MarkToMarketPreview(context.Background(), "u1", "p1")
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(view.Missing) != 1 {
		t.Fatalf("missing = %+v (note %q)", view.Missing, view.Note)
	}
	if view.Missing[0].Amount != 11000 || view.Missing[0].CostAmount != 9000 {
		t.Fatalf("missing position = %+v", view.Missing[0])
	}
	// An empty book with a ledger has plenty to say, so the "nothing here" note must
	// not fire.
	if view.Note != "" {
		t.Fatalf("note = %q", view.Note)
	}
}

func TestApplyMarkToMarketAddsAMissingLedgerPosition(t *testing.T) {
	svc, books := markService(t,
		nil,
		[]domain.Trade{markTrade("110022", domain.TradeSideBuy, "2026-01-05", 9000, 5000)},
		&stubMarkQuotes{quotes: map[string]domain.AssetQuote{"110022": {NetValue: "2.2"}}},
	)

	result, err := svc.ApplyMarkToMarket(context.Background(), "u1", "p1")
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if len(result.Added) != 1 || result.Applied != 0 {
		t.Fatalf("added=%+v applied=%d", result.Added, result.Applied)
	}
	holdings := books.owned["p1"].Holdings
	if len(holdings) != 1 || holdings[0].Code != "110022" || holdings[0].Amount != 11000 {
		t.Fatalf("holdings = %+v", holdings)
	}
	// With its ledger cost, so 持有收益 is right from the first render rather than
	// showing the whole position as profit.
	if holdings[0].CostAmount != 9000 || holdings[0].HoldingGain != 2000 {
		t.Fatalf("cost=%.2f gain=%.2f", holdings[0].CostAmount, holdings[0].HoldingGain)
	}
}

// An empty book with an empty ledger is still just an empty book.
func TestMarkToMarketOnAnEmptyBookWithNoLedger(t *testing.T) {
	svc, _ := markService(t, nil, nil, &stubMarkQuotes{})

	view, err := svc.MarkToMarketPreview(context.Background(), "u1", "p1")
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(view.Missing) != 0 || !strings.Contains(view.Note, "还没有持仓") {
		t.Fatalf("view = %+v", view)
	}
}

// A position that only exists in the ledger still needs a price, so its code has to
// reach the quote batch — the holdings list alone would never mention it.
func TestMarkToMarketAsksForAMissingPositionsQuote(t *testing.T) {
	quotes := &stubMarkQuotes{quotes: map[string]domain.AssetQuote{}}
	svc, _ := markService(t,
		[]domain.Holding{{Code: "005827", Amount: 4000}},
		[]domain.Trade{markTrade("110022", domain.TradeSideBuy, "2026-01-05", 9000, 5000)},
		quotes,
	)

	if _, err := svc.MarkToMarketPreview(context.Background(), "u1", "p1"); err != nil {
		t.Fatalf("preview: %v", err)
	}
	asked := strings.Join(quotes.askedCodes, ",")
	if !strings.Contains(asked, "110022") || !strings.Contains(asked, "005827") {
		t.Fatalf("asked for %q", asked)
	}
}

// The app models a dividend as cash and never adds shares for it. A 红利再投 recorded
// that way understates the share count — and that count is multiplied by a price to
// overwrite a real money figure, so the caveat has to reach the reader rather than be
// discovered from a total that looks low.
func TestMarkToMarketFlagsAPositionWithDividendsInItsLedger(t *testing.T) {
	svc, _ := markService(t,
		[]domain.Holding{{Code: "110022", Amount: 10000}},
		[]domain.Trade{
			markTrade("110022", domain.TradeSideBuy, "2026-01-05", 9000, 5000),
			{PortfolioID: "p1", Code: "110022", Side: domain.TradeSideDividend, TradeDate: "2026-06-01", Amount: 200},
		},
		&stubMarkQuotes{quotes: map[string]domain.AssetQuote{"110022": {NetValue: "2.2"}}},
	)

	view, err := svc.MarkToMarketPreview(context.Background(), "u1", "p1")
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(view.Suggestions) != 1 || !view.Suggestions[0].DividendCaveat {
		t.Fatalf("suggestions = %+v", view.Suggestions)
	}
	if view.DividendCaveats != 1 {
		t.Fatalf("caveats = %d", view.DividendCaveats)
	}
}

// A position with no dividends carries no caveat: a warning on every row would be
// noise and would stop meaning anything.
func TestMarkToMarketDoesNotFlagAPositionWithoutDividends(t *testing.T) {
	svc, _ := markService(t,
		[]domain.Holding{{Code: "110022", Amount: 10000}},
		[]domain.Trade{markTrade("110022", domain.TradeSideBuy, "2026-01-05", 9000, 5000)},
		&stubMarkQuotes{quotes: map[string]domain.AssetQuote{"110022": {NetValue: "2.2"}}},
	)

	view, _ := svc.MarkToMarketPreview(context.Background(), "u1", "p1")
	if view.DividendCaveats != 0 || view.Suggestions[0].DividendCaveat {
		t.Fatalf("view = %+v", view)
	}
}

// A split halves the ledger's implied value with no trade to explain it, and this
// feature would write that straight over a real number.
func TestMarkToMarketCountsLargeMoves(t *testing.T) {
	svc, _ := markService(t,
		[]domain.Holding{{Code: "110022", Amount: 10000}},
		[]domain.Trade{markTrade("110022", domain.TradeSideBuy, "2026-01-05", 10000, 5000)},
		&stubMarkQuotes{quotes: map[string]domain.AssetQuote{"110022": {NetValue: "1.0"}}},
	)

	view, err := svc.MarkToMarketPreview(context.Background(), "u1", "p1")
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if view.LargeMoves != 1 {
		t.Fatalf("large moves = %d", view.LargeMoves)
	}
}

func TestMarkToMarketCountsNoLargeMoveForAnOrdinaryOne(t *testing.T) {
	svc, _ := markService(t,
		[]domain.Holding{{Code: "110022", Amount: 10000}},
		[]domain.Trade{markTrade("110022", domain.TradeSideBuy, "2026-01-05", 10000, 5000)},
		&stubMarkQuotes{quotes: map[string]domain.AssetQuote{"110022": {NetValue: "2.2"}}},
	)

	view, _ := svc.MarkToMarketPreview(context.Background(), "u1", "p1")
	if view.LargeMoves != 0 {
		t.Fatalf("large moves = %d for a 10%% move", view.LargeMoves)
	}
}
