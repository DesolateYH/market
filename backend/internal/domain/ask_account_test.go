package domain

import (
	"strings"
	"testing"
	"time"
)

func archivedBook(name string, holdings []Holding) Portfolio {
	when := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	return Portfolio{ID: name, Name: name, Holdings: holdings, ArchivedAt: &when}
}

func TestAskAccountContextSplitsHeldFromEarned(t *testing.T) {
	shares := 1000.0
	ctx := BuildAskAccountContext(AskAccountInput{
		Books: []Portfolio{
			{ID: "live", Name: "主账户", CashAmount: 5000, Holdings: []Holding{
				{Code: "110022", Amount: 12000, CostAmount: 10000, HoldingGain: 2000},
			}},
			archivedBook("旧账户", []Holding{{Code: "161725", Amount: 8000, CostAmount: 7000, HoldingGain: 1000}}),
		},
		Trades: []Trade{
			{PortfolioID: "旧账户", Code: "000001", Side: TradeSideBuy, Amount: 1000, Shares: &shares, TradeDate: "2026-01-05"},
			{PortfolioID: "旧账户", Code: "000001", Side: TradeSideSell, Amount: 1500, Shares: &shares, TradeDate: "2026-02-05"},
		},
	})

	// 「现在持有」 excludes the archived book, exactly as the dashboard's holdings
	// figures do. Counting it would make this answer disagree with every card.
	if ctx.HeldAmount != 12000 {
		t.Fatalf("held amount = %v, want 12000 (archived book excluded)", ctx.HeldAmount)
	}
	if ctx.LiveBookCount != 1 || ctx.ArchivedBookCount != 1 {
		t.Fatalf("live/archived = %d/%d, want 1/1", ctx.LiveBookCount, ctx.ArchivedBookCount)
	}
	// 「一共赚了」 includes it: money banked in a book you later retired is still
	// money you banked.
	if ctx.RealizedPnL == nil || *ctx.RealizedPnL != 500 {
		t.Fatalf("realized = %v, want 500 (archived book included)", ctx.RealizedPnL)
	}
	// Unrealized comes from live holdings only, so the two halves do not double
	// count the retired book.
	if ctx.UnrealizedPnL == nil || *ctx.UnrealizedPnL != 2000 {
		t.Fatalf("unrealized = %v, want 2000", ctx.UnrealizedPnL)
	}
	if ctx.TotalPnL == nil || *ctx.TotalPnL != 2500 {
		t.Fatalf("total = %v, want 2500", ctx.TotalPnL)
	}
	if !hasNoteContaining(ctx.Notes, "已归档") {
		t.Fatalf("notes must state the split out loud, got %v", ctx.Notes)
	}
}

func TestAskAccountContextAgreesWithBookPnLOnTheSameInputs(t *testing.T) {
	shares := 500.0
	books := []Portfolio{
		{ID: "a", Name: "A", Holdings: []Holding{{Code: "110022", Amount: 9000, CostAmount: 8000, HoldingGain: 1000}}},
		{ID: "b", Name: "B", Holdings: []Holding{{Code: "161725", Amount: 4000, CostAmount: 3500, HoldingGain: 500}}},
	}
	trades := []Trade{
		{PortfolioID: "a", Code: "000001", Side: TradeSideBuy, Amount: 2000, Shares: &shares, TradeDate: "2026-01-05"},
		{PortfolioID: "a", Code: "000001", Side: TradeSideSell, Amount: 2400, Shares: &shares, TradeDate: "2026-03-05"},
	}
	ctx := BuildAskAccountContext(AskAccountInput{Books: books, Trades: trades})

	// The account figure has to be the one the dashboard publishes: per-book
	// amortization summed, then combined with live holdings by the same rule.
	var allHoldings []Holding
	realized := 0.0
	for _, book := range books {
		allHoldings = append(allHoldings, book.Holdings...)
	}
	byBook := map[string][]Trade{}
	for _, trade := range trades {
		byBook[trade.PortfolioID] = append(byBook[trade.PortfolioID], trade)
	}
	for _, book := range byBook {
		realized += BuildLedgerBasis(book).RealizedPnL
	}
	want := BuildBookPnL(allHoldings, LedgerBasis{RealizedPnL: realized})

	if ctx.RealizedPnL == nil || *ctx.RealizedPnL != want.Realized {
		t.Fatalf("realized = %v, want %v", ctx.RealizedPnL, want.Realized)
	}
	if ctx.TotalPnL == nil || want.Total == nil || *ctx.TotalPnL != *want.Total {
		t.Fatalf("total = %v, want %v", ctx.TotalPnL, want.Total)
	}
}

func TestAskAccountContextLeavesRealizedUnknownWithoutALedger(t *testing.T) {
	ctx := BuildAskAccountContext(AskAccountInput{Books: []Portfolio{
		{ID: "a", Name: "A", Holdings: []Holding{
			{Code: "110022", Amount: 9000, CostAmount: 8000, HoldingGain: 1000},
		}},
	}})
	// No trades recorded is not "banked exactly zero", so there is no total either.
	if ctx.RealizedPnL != nil {
		t.Fatalf("realized = %v, want nil without a ledger", *ctx.RealizedPnL)
	}
	if ctx.TotalPnL != nil {
		t.Fatalf("total = %v, want nil when one half is unknown", *ctx.TotalPnL)
	}
	// The paper half is still knowable and is half the answer.
	if ctx.UnrealizedPnL == nil || *ctx.UnrealizedPnL != 1000 {
		t.Fatalf("unrealized = %v, want 1000", ctx.UnrealizedPnL)
	}
	if ctx.FeeTotal != nil {
		t.Fatalf("fee total = %v, want nil without a ledger", *ctx.FeeTotal)
	}
	if !hasNoteContaining(ctx.Notes, "没有任何交易流水") {
		t.Fatalf("an empty ledger must be stated, got %v", ctx.Notes)
	}
}

// A ledger that could not be read is not an empty ledger. Conflating them is a
// defect the dashboard already shipped once: 「还没有流水」 sends the user off to
// record trades they have already recorded.
func TestAskAccountContextTellsAFailedLedgerReadFromAnEmptyOne(t *testing.T) {
	ctx := BuildAskAccountContext(AskAccountInput{
		Books:       []Portfolio{{ID: "a", Name: "A"}},
		LedgerError: "读取失败",
	})
	if ctx.RealizedPnL != nil || ctx.TotalPnL != nil || ctx.FeeTotal != nil {
		t.Fatalf("a failed read must publish no figures, got %v/%v/%v",
			ctx.RealizedPnL, ctx.TotalPnL, ctx.FeeTotal)
	}
	if hasNoteContaining(ctx.Notes, "没有任何交易流水") {
		t.Fatalf("a failed read must not read as an empty ledger, got %v", ctx.Notes)
	}
	if !hasNoteContaining(ctx.Notes, "没读出来") {
		t.Fatalf("notes must say the ledger could not be read, got %v", ctx.Notes)
	}
}

func TestAskAccountContextReportsUncostedHoldingsAsUnknownNotZero(t *testing.T) {
	ctx := BuildAskAccountContext(AskAccountInput{Books: []Portfolio{
		{ID: "a", Name: "A", Holdings: []Holding{{Code: "110022", Amount: 30000}}},
	}})
	if ctx.UnrealizedPnL != nil {
		t.Fatalf("unrealized = %v, want nil when nothing held carries a cost", *ctx.UnrealizedPnL)
	}
	if ctx.UncostedAmount != 30000 || len(ctx.UncostedCodes) != 1 {
		t.Fatalf("uncosted = %v / %v, want 30000 on one code", ctx.UncostedAmount, ctx.UncostedCodes)
	}
	if !hasNoteContaining(ctx.Notes, "没记成本") {
		t.Fatalf("notes must size the gap, got %v", ctx.Notes)
	}
}

func TestAskAccountContextTotalsFeesAndSaysTheyAreAlreadyInside(t *testing.T) {
	shares := 100.0
	ctx := BuildAskAccountContext(AskAccountInput{
		Books: []Portfolio{{ID: "a", Name: "A"}},
		Trades: []Trade{
			{PortfolioID: "a", Code: "000001", Side: TradeSideBuy, Amount: 1000, Shares: &shares, Fee: 12, TradeDate: "2026-01-05"},
			{PortfolioID: "a", Code: "000001", Side: TradeSideSell, Amount: 1100, Shares: &shares, Fee: 3, TradeDate: "2026-02-05"},
		},
	})
	if ctx.FeeTotal == nil || *ctx.FeeTotal != 15 {
		t.Fatalf("fee total = %v, want 15", ctx.FeeTotal)
	}
	if ctx.TradeCount != 2 {
		t.Fatalf("trade count = %d, want 2", ctx.TradeCount)
	}
	if !hasNoteContaining(ctx.Notes, "已包含在") {
		t.Fatalf("notes must say fees are already inside the banked figure, got %v", ctx.Notes)
	}
}

func TestAskAccountContextCountsLedgerOnlyBooks(t *testing.T) {
	shares := 100.0
	ctx := BuildAskAccountContext(AskAccountInput{
		Books: []Portfolio{{ID: "a", Name: "A"}},
		Trades: []Trade{
			{PortfolioID: "gone", Code: "000001", Side: TradeSideBuy, Amount: 1000, Shares: &shares, TradeDate: "2026-01-05"},
			{PortfolioID: "gone", Code: "000001", Side: TradeSideSell, Amount: 1300, Shares: &shares, TradeDate: "2026-02-05"},
		},
	})
	// A portfolio deleted while its trades survived still banked that money.
	if ctx.RealizedPnL == nil || *ctx.RealizedPnL != 300 {
		t.Fatalf("realized = %v, want 300 from the ledger-only book", ctx.RealizedPnL)
	}
	if !hasNoteContaining(ctx.Notes, "已删除") {
		t.Fatalf("notes must disclose ledger-only books, got %v", ctx.Notes)
	}
}

func TestAskAccountContextNamesEachBookWithItsOwnHalves(t *testing.T) {
	shares := 100.0
	ctx := BuildAskAccountContext(AskAccountInput{
		Books: []Portfolio{
			{ID: "a", Name: "主账户", CashAmount: 200, Holdings: []Holding{
				{Code: "110022", Amount: 9000, CostAmount: 8000, HoldingGain: 1000},
			}},
			{ID: "b", Name: "打新", Holdings: []Holding{{Code: "161725", Amount: 1000}}},
		},
		Trades: []Trade{
			{PortfolioID: "a", Code: "000001", Side: TradeSideBuy, Amount: 1000, Shares: &shares, TradeDate: "2026-01-05"},
			{PortfolioID: "a", Code: "000001", Side: TradeSideSell, Amount: 1200, Shares: &shares, TradeDate: "2026-02-05"},
		},
	})
	if len(ctx.Books) != 2 {
		t.Fatalf("books = %d, want 2", len(ctx.Books))
	}
	first := ctx.Books[0]
	if first.Name != "主账户" || first.Amount != 9000 || first.CashAmount != 200 {
		t.Fatalf("first book = %+v", first)
	}
	if first.RealizedPnL == nil || *first.RealizedPnL != 200 {
		t.Fatalf("first book realized = %v, want 200", first.RealizedPnL)
	}
	if first.TradeCount != 2 {
		t.Fatalf("first book trade count = %d, want 2", first.TradeCount)
	}
	second := ctx.Books[1]
	// 「哪本账赚最多」 must not read an uncosted book as break-even.
	if second.UnrealizedPnL != nil {
		t.Fatalf("second book unrealized = %v, want nil", *second.UnrealizedPnL)
	}
	if second.RealizedPnL != nil {
		t.Fatalf("second book realized = %v, want nil without a ledger", *second.RealizedPnL)
	}
	if len(first.Codes) != 1 || first.Codes[0] != "110022" {
		t.Fatalf("first book codes = %v", first.Codes)
	}
}

func TestAskAccountContextStopsListingCodesAndSaysSo(t *testing.T) {
	holdings := make([]Holding, 0, askAccountCodeCap+5)
	for i := 0; i < askAccountCodeCap+5; i++ {
		holdings = append(holdings, Holding{Code: "11002" + string(rune('a'+i%26)), Amount: 100})
	}
	ctx := BuildAskAccountContext(AskAccountInput{
		Books: []Portfolio{{ID: "a", Name: "A", Holdings: holdings}},
	})
	if len(ctx.Books[0].Codes) != askAccountCodeCap {
		t.Fatalf("codes = %d, want %d", len(ctx.Books[0].Codes), askAccountCodeCap)
	}
	if !hasNoteContaining(ctx.Notes, "没列完") {
		t.Fatalf("a truncated list that looks complete is worse than a short one, got %v", ctx.Notes)
	}
}

func hasNoteContaining(notes []string, want string) bool {
	for _, note := range notes {
		if strings.Contains(note, want) {
			return true
		}
	}
	return false
}
