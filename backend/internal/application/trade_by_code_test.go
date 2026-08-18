package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func byCodeFixture() *TradeService {
	store := newFakeTradeStore()
	at := time.Unix(1700000000, 0).UTC()
	store.seed([]domain.Trade{
		// 005827 in two books: cheap in p1, expensive in p2. Each amortizes alone.
		{ID: "t1", PortfolioID: "p1", Code: "005827", Name: "易方达蓝筹", Side: domain.TradeSideBuy, TradeDate: "2026-01-01", Amount: 1000, Shares: shares(1000), CreatedAt: at},
		{ID: "t2", PortfolioID: "p1", Code: "005827", Side: domain.TradeSideSell, TradeDate: "2026-06-01", Amount: 1500, Shares: shares(1000), CreatedAt: at.Add(time.Second)},
		{ID: "t3", PortfolioID: "p2", Code: "005827", Side: domain.TradeSideBuy, TradeDate: "2026-02-01", Amount: 9000, Shares: shares(3000), CreatedAt: at.Add(2 * time.Second)},
		{ID: "t4", PortfolioID: "p2", Code: "005827", Side: domain.TradeSideSell, TradeDate: "2026-07-01", Amount: 2400, Shares: shares(1000), CreatedAt: at.Add(3 * time.Second)},
		// 110022 lost money.
		{ID: "t5", PortfolioID: "p1", Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-03-01", Amount: 2000, Shares: shares(500), CreatedAt: at.Add(4 * time.Second)},
		{ID: "t6", PortfolioID: "p1", Code: "110022", Side: domain.TradeSideSell, TradeDate: "2026-08-01", Amount: 1400, Shares: shares(500), CreatedAt: at.Add(5 * time.Second)},
	})
	return NewTradeService(store, booksNamed("p1", "p2"))
}

func byCode(t *testing.T, svc *TradeService) map[string]CodeRealized {
	t.Helper()
	rows, err := svc.RealizedByCode(context.Background(), testUserID)
	if err != nil {
		t.Fatalf("RealizedByCode: %v", err)
	}
	out := map[string]CodeRealized{}
	for _, row := range rows {
		out[row.Code] = row
	}
	return out
}

// "Which fund actually made me money" was answerable only one book at a time, in
// a tab, one code per row — with no way to see the same code across books.
func TestRealizedByCodeSumsEachBookSeparately(t *testing.T) {
	rows := byCode(t, byCodeFixture())

	// p1 banked 500. p2 sold a third of a 9000 position for 2400: −600.
	if rows["005827"].RealizedPnL != -100 {
		t.Fatalf("005827 realized = %.2f, want -100", rows["005827"].RealizedPnL)
	}
	// Pooled across books the sale would price off a blended cost and give a
	// different number — the same reason every other total here is per book.
	if rows["005827"].BookCount != 2 {
		t.Fatalf("book count = %d, want 2", rows["005827"].BookCount)
	}
	if rows["005827"].Name != "易方达蓝筹" {
		t.Fatalf("name = %q; whichever row carries one should win", rows["005827"].Name)
	}
}

// Ordered worst-first is the wrong default: the question is which holding earned
// its place, so the biggest contributor leads and the reader scrolls to the
// losers. Either end is one glance away.
func TestRealizedByCodeOrdersBiggestFirst(t *testing.T) {
	rows, err := byCodeFixture().RealizedByCode(context.Background(), testUserID)
	if err != nil {
		t.Fatalf("RealizedByCode: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 codes, got %d", len(rows))
	}
	if rows[0].Code != "005827" || rows[1].Code != "110022" {
		t.Fatalf("order = %+v", rows)
	}
}

// A code sold in one book without a share count cannot be amortized there. The
// row still shows what the other books banked, and says how many it left out.
func TestRealizedByCodeNamesTheBooksItCouldNotAmortize(t *testing.T) {
	store := newFakeTradeStore()
	at := time.Unix(1700000000, 0).UTC()
	store.seed([]domain.Trade{
		{ID: "t1", PortfolioID: "p1", Code: "005827", Side: domain.TradeSideBuy, TradeDate: "2026-01-01", Amount: 1000, Shares: shares(1000), CreatedAt: at},
		{ID: "t2", PortfolioID: "p1", Code: "005827", Side: domain.TradeSideSell, TradeDate: "2026-06-01", Amount: 1500, CreatedAt: at.Add(time.Second)},
		{ID: "t3", PortfolioID: "p2", Code: "005827", Side: domain.TradeSideBuy, TradeDate: "2026-02-01", Amount: 900, Shares: shares(300), CreatedAt: at.Add(2 * time.Second)},
		{ID: "t4", PortfolioID: "p2", Code: "005827", Side: domain.TradeSideSell, TradeDate: "2026-07-01", Amount: 400, Shares: shares(100), CreatedAt: at.Add(3 * time.Second)},
	})
	svc := NewTradeService(store, booksNamed("p1", "p2"))

	row := byCode(t, svc)["005827"]
	if row.UnamortizedBooks != 1 {
		t.Fatalf("unamortized books = %d, want 1", row.UnamortizedBooks)
	}
	// p2 sold 100 of 300 shares costing 900: 400 − 300 = +100.
	if row.RealizedPnL != 100 {
		t.Fatalf("realized = %.2f, want 100 from the book that could be amortized", row.RealizedPnL)
	}
}

// A code that was only ever bought has banked nothing, which is a real 0 — the
// buy total is what makes the row worth showing at all.
func TestRealizedByCodeKeepsACodeNeverSold(t *testing.T) {
	store := newFakeTradeStore()
	store.seed([]domain.Trade{
		{ID: "t1", PortfolioID: "p1", Code: "005827", Side: domain.TradeSideBuy, TradeDate: "2026-01-01", Amount: 1000, Shares: shares(1000), CreatedAt: time.Unix(1700000000, 0).UTC()},
	})
	svc := NewTradeService(store, booksNamed("p1"))

	row := byCode(t, svc)["005827"]
	if row.BuyAmount != 1000 || row.RealizedPnL != 0 || row.TradeCount != 1 {
		t.Fatalf("row = %+v", row)
	}
}

func TestRealizedByCodeAnswersEmptyWithoutALedger(t *testing.T) {
	svc := NewTradeService(newFakeTradeStore(), booksNamed("p1"))
	rows, err := svc.RealizedByCode(context.Background(), testUserID)
	if err != nil {
		t.Fatalf("RealizedByCode: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("expected no rows, got %+v", rows)
	}
}
