package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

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
	return NewTradeService(store, &fakeTradePortfolios{owned: map[string]domain.Portfolio{}})
}

// Each book amortizes against its own cost. Pooling by code across portfolios
// would price p1's sale off p2's more expensive buy — here −150 instead of +100 —
// and the cards would then disagree with the ledger tab that is meant to explain them.
func TestRealizedByPortfolioKeepsBooksApart(t *testing.T) {
	got, err := realizedFixture().RealizedByPortfolio(context.Background(), "u1")
	if err != nil {
		t.Fatalf("RealizedByPortfolio: %v", err)
	}
	byID := map[string]PortfolioRealized{}
	for _, item := range got {
		byID[item.PortfolioID] = item
	}
	if len(byID) != 2 {
		t.Fatalf("expected both books, got %d: %+v", len(byID), got)
	}
	if byID["p1"].RealizedPnL != 100 {
		t.Fatalf("p1 realized = %v, want 100 (600 sale less the 500 of cost it carried away)", byID["p1"].RealizedPnL)
	}
	if byID["p1"].TradeCount != 2 {
		t.Fatalf("p1 trade count = %d, want 2", byID["p1"].TradeCount)
	}
	if byID["p2"].RealizedPnL != 0 {
		t.Fatalf("p2 realized = %v, want 0 — it has only ever bought", byID["p2"].RealizedPnL)
	}
}

// A portfolio with no ledger is absent, not zero. "已实现 0.00" on a book nobody
// has recorded a trade for reads as "you broke even", which is a claim about
// data that does not exist.
func TestRealizedByPortfolioOmitsBooksWithoutTrades(t *testing.T) {
	store := newFakeTradeStore()
	store.seed([]domain.Trade{
		{ID: "t1", PortfolioID: "p1", Code: "005827", Side: domain.TradeSideBuy, TradeDate: "2026-07-01", Amount: 1000, CreatedAt: time.Unix(1700000000, 0).UTC()},
	})
	svc := NewTradeService(store, &fakeTradePortfolios{owned: map[string]domain.Portfolio{}})

	got, err := svc.RealizedByPortfolio(context.Background(), "u1")
	if err != nil {
		t.Fatalf("RealizedByPortfolio: %v", err)
	}
	if len(got) != 1 || got[0].PortfolioID != "p1" {
		t.Fatalf("expected only the book with a ledger, got %+v", got)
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
	svc := NewTradeService(store, &fakeTradePortfolios{owned: map[string]domain.Portfolio{}})

	got, err := svc.RealizedByPortfolio(context.Background(), "u1")
	if err != nil {
		t.Fatalf("RealizedByPortfolio: %v", err)
	}
	if len(got) != 1 || len(got[0].SkippedCodes) != 1 || got[0].SkippedCodes[0] != "110022" {
		t.Fatalf("expected 110022 named as skipped, got %+v", got)
	}
}
