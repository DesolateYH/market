package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func booksNamed(ids ...string) *fakeTradePortfolios {
	owned := map[string]domain.Portfolio{}
	for _, id := range ids {
		owned[id] = domain.Portfolio{ID: id, Name: id}
	}
	return &fakeTradePortfolios{owned: owned}
}

// realizedFixture seeds two books that hold the same code at different prices.
// Pooling them would amortize one book's cost against the other's sale.
func realizedFixture() *TradeService {
	store := newFakeTradeStore()
	at := time.Unix(1700000000, 0).UTC()
	store.seed([]domain.Trade{
		{ID: "t1", PortfolioID: "p1", Code: "005827", Side: domain.TradeSideBuy, TradeDate: "2026-07-01", Amount: 1000, Shares: shares(100), CreatedAt: at},
		{ID: "t2", PortfolioID: "p2", Code: "005827", Side: domain.TradeSideBuy, TradeDate: "2026-07-02", Amount: 2000, Shares: shares(100), CreatedAt: at.Add(time.Second)},
		{ID: "t3", PortfolioID: "p1", Code: "005827", Side: domain.TradeSideSell, TradeDate: "2026-07-03", Amount: 600, Shares: shares(50), CreatedAt: at.Add(2 * time.Second)},
	})
	return NewTradeService(store, booksNamed("p1", "p2"))
}

func pnlByBook(t *testing.T, svc *TradeService) map[string]PortfolioRealized {
	t.Helper()
	got, err := svc.RealizedByPortfolio(context.Background(), "u1")
	if err != nil {
		t.Fatalf("RealizedByPortfolio: %v", err)
	}
	byID := map[string]PortfolioRealized{}
	for _, item := range got {
		byID[item.PortfolioID] = item
	}
	return byID
}

// Each book amortizes against its own cost. Pooling by code across portfolios
// would price p1's sale off p2's more expensive buy — here −150 instead of +100 —
// and the cards would then disagree with the ledger tab that is meant to explain them.
func TestRealizedByPortfolioKeepsBooksApart(t *testing.T) {
	byID := pnlByBook(t, realizedFixture())
	if len(byID) != 2 {
		t.Fatalf("expected both books, got %d: %+v", len(byID), byID)
	}
	if byID["p1"].RealizedPnL == nil || *byID["p1"].RealizedPnL != 100 {
		t.Fatalf("p1 realized = %v, want 100 (600 sale less the 500 of cost it carried away)", byID["p1"].RealizedPnL)
	}
	if byID["p1"].TradeCount != 2 {
		t.Fatalf("p1 trade count = %d, want 2", byID["p1"].TradeCount)
	}
	if byID["p2"].RealizedPnL == nil || *byID["p2"].RealizedPnL != 0 {
		t.Fatalf("p2 realized = %v, want 0 — it has only ever bought", byID["p2"].RealizedPnL)
	}
}

// A book with no ledger has an unknown banked P&L, not a zero one. It still
// appears, because its paper gain is knowable and is half the answer.
func TestRealizedByPortfolioLeavesTheBankedFigureUnknownWithoutTrades(t *testing.T) {
	store := newFakeTradeStore()
	svc := NewTradeService(store, &fakeTradePortfolios{owned: map[string]domain.Portfolio{
		"p1": {ID: "p1", Name: "组合", Holdings: []domain.Holding{
			{Code: "005827", Amount: 1200, CostAmount: 1000, HoldingGain: 200},
		}},
	}})

	byID := pnlByBook(t, svc)
	if len(byID) != 1 {
		t.Fatalf("期望这本账仍然出现: %+v", byID)
	}
	book := byID["p1"]
	if book.RealizedPnL != nil {
		t.Fatalf("realized = %v; nobody recorded a trade", *book.RealizedPnL)
	}
	if book.UnrealizedPnL == nil || *book.UnrealizedPnL != 200 {
		t.Fatalf("unrealized = %v, want 200", book.UnrealizedPnL)
	}
	// Half of the sum is unknown, so there is no sum.
	if book.TotalPnL != nil {
		t.Fatalf("total = %v; the banked half is unknown", *book.TotalPnL)
	}
}

// The two halves together are what a card wants to show, and each book's paper
// gain comes from its own holdings rather than the account's.
func TestRealizedByPortfolioAddsThePaperGainOfThatBookOnly(t *testing.T) {
	store := newFakeTradeStore()
	at := time.Unix(1700000000, 0).UTC()
	store.seed([]domain.Trade{
		{ID: "t1", PortfolioID: "p1", Code: "005827", Side: domain.TradeSideBuy, TradeDate: "2026-07-01", Amount: 1000, Shares: shares(100), CreatedAt: at},
		{ID: "t2", PortfolioID: "p1", Code: "005827", Side: domain.TradeSideSell, TradeDate: "2026-07-03", Amount: 600, Shares: shares(50), CreatedAt: at.Add(time.Second)},
	})
	svc := NewTradeService(store, &fakeTradePortfolios{owned: map[string]domain.Portfolio{
		"p1": {ID: "p1", Holdings: []domain.Holding{{Code: "110022", Amount: 5000, CostAmount: 4000, HoldingGain: 1000}}},
		"p2": {ID: "p2", Holdings: []domain.Holding{{Code: "110022", Amount: 9000, CostAmount: 9900, HoldingGain: -900}}},
	}})

	byID := pnlByBook(t, svc)
	if byID["p1"].TotalPnL == nil || *byID["p1"].TotalPnL != 1100 {
		t.Fatalf("p1 total = %v, want 1100 (100 banked + 1000 on paper)", byID["p1"].TotalPnL)
	}
	if byID["p2"].UnrealizedPnL == nil || *byID["p2"].UnrealizedPnL != -900 {
		t.Fatalf("p2 unrealized = %v, want -900 — p1's gain must not leak in", byID["p2"].UnrealizedPnL)
	}
}

// A book that sold out of everything holds nothing, so 0 on paper is the true
// answer and the total is simply what was banked.
func TestRealizedByPortfolioTreatsAClosedBookAsZeroOnPaper(t *testing.T) {
	store := newFakeTradeStore()
	at := time.Unix(1700000000, 0).UTC()
	store.seed([]domain.Trade{
		{ID: "t1", PortfolioID: "p1", Code: "005827", Side: domain.TradeSideBuy, TradeDate: "2026-07-01", Amount: 1000, Shares: shares(100), CreatedAt: at},
		{ID: "t2", PortfolioID: "p1", Code: "005827", Side: domain.TradeSideSell, TradeDate: "2026-07-03", Amount: 1200, Shares: shares(100), CreatedAt: at.Add(time.Second)},
	})
	svc := NewTradeService(store, booksNamed("p1"))

	book := pnlByBook(t, svc)["p1"]
	if book.UnrealizedPnL == nil || *book.UnrealizedPnL != 0 {
		t.Fatalf("unrealized = %v, want 0 for a book holding nothing", book.UnrealizedPnL)
	}
	if book.TotalPnL == nil || *book.TotalPnL != 200 {
		t.Fatalf("total = %v, want 200", book.TotalPnL)
	}
}

// Positions with no cost recorded are not break-even positions, and the money
// they represent has to be stated next to the total.
func TestRealizedByPortfolioNamesTheHoldingsWithNoCost(t *testing.T) {
	store := newFakeTradeStore()
	svc := NewTradeService(store, &fakeTradePortfolios{owned: map[string]domain.Portfolio{
		"p1": {ID: "p1", Holdings: []domain.Holding{{Code: "159915", Amount: 30000}}},
	}})

	book := pnlByBook(t, svc)["p1"]
	if book.UnrealizedPnL != nil {
		t.Fatalf("unrealized = %v; nothing held has a cost", *book.UnrealizedPnL)
	}
	if book.UncostedAmount != 30000 || len(book.UncostedCodes) != 1 {
		t.Fatalf("未记成本的持仓未列出: %+v", book)
	}
}

// A code sold without a share count cannot be amortized, so it sits outside the
// total. The card has to be able to say so rather than present a partial sum as
// the whole story.
func TestRealizedByPortfolioNamesTheCodesLeftOut(t *testing.T) {
	store := newFakeTradeStore()
	at := time.Unix(1700000000, 0).UTC()
	store.seed([]domain.Trade{
		{ID: "t1", PortfolioID: "p1", Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-07-01", Amount: 1000, CreatedAt: at},
		{ID: "t2", PortfolioID: "p1", Code: "110022", Side: domain.TradeSideSell, TradeDate: "2026-07-03", Amount: 600, CreatedAt: at.Add(time.Second)},
	})
	svc := NewTradeService(store, booksNamed("p1"))

	book := pnlByBook(t, svc)["p1"]
	if len(book.SkippedCodes) != 1 || book.SkippedCodes[0] != "110022" {
		t.Fatalf("expected 110022 named as skipped, got %+v", book)
	}
}

// Trades outlive a deleted book in some databases. Dropping them would make the
// money disappear from every view at once.
func TestRealizedByPortfolioKeepsTradesOfABookThatIsGone(t *testing.T) {
	store := newFakeTradeStore()
	store.seed([]domain.Trade{
		{ID: "t1", PortfolioID: "gone", Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-07-01", Amount: 1000, Shares: shares(100), CreatedAt: time.Unix(1700000000, 0).UTC()},
	})
	svc := NewTradeService(store, booksNamed("p1"))

	byID := pnlByBook(t, svc)
	if _, ok := byID["gone"]; !ok {
		t.Fatalf("已删除组合的流水应仍然出现: %+v", byID)
	}
}
