package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func retiredBook(id string, holdings ...domain.Holding) domain.Portfolio {
	at := time.Unix(1700000000, 0).UTC()
	return domain.Portfolio{ID: id, Name: id, Holdings: holdings, ArchivedAt: &at}
}

// The defect: 总资产 counted every book ever created, while the 全部持仓 card on the
// same page counts only the live ones. Two numbers on one screen, disagreeing about
// what the account holds, with nothing to say which is right.
func TestOverviewLeavesArchivedBooksOutOfWhatIsHeld(t *testing.T) {
	live := costedBook("live", held("110022", 6000, 5000))
	live.CashAmount = 1000
	retired := retiredBook("done", held("005827", 4000, 3000))
	retired.CashAmount = 500

	ov, err := dashboardWith([]domain.Portfolio{live, retired}, &fakeDashTrades{}).
		GetOverview(context.Background(), "u1")
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}

	if ov.TotalInvested != 6000 {
		t.Fatalf("invested = %.2f, want 6000 — the retired book's 4000 is not held any more", ov.TotalInvested)
	}
	if ov.TotalCash != 1000 {
		t.Fatalf("cash = %.2f, want 1000", ov.TotalCash)
	}
	if ov.TotalCost != 5000 || ov.TotalGain != 1000 {
		t.Fatalf("cost = %.2f gain = %.2f, want 5000/1000", ov.TotalCost, ov.TotalGain)
	}
}

// A total that quietly shrinks is worse than one that is too big. The count is
// what lets the page say "不含已归档的 1 本" instead of leaving the reader to
// wonder where the money went.
func TestOverviewSaysHowManyBooksItLeftOut(t *testing.T) {
	ov, _ := dashboardWith(
		[]domain.Portfolio{costedBook("live"), retiredBook("done1"), retiredBook("done2")},
		&fakeDashTrades{},
	).GetOverview(context.Background(), "u1")

	if ov.ArchivedCount != 2 {
		t.Fatalf("archived count = %d, want 2", ov.ArchivedCount)
	}
	// The count beside it is the live books, so it matches the list the user is
	// looking at rather than a total including things that list hides.
	if ov.PortfolioCount != 1 {
		t.Fatalf("portfolio count = %d, want the 1 live book", ov.PortfolioCount)
	}
}

// The asymmetry this feature turns on: money banked in a book you later retired is
// still money you banked. Dropping it would make a lifetime realized figure fall
// the day someone tidies up, which is simply false.
func TestOverviewStillCountsWhatARetiredBookBanked(t *testing.T) {
	ov, err := dashboardWith(
		[]domain.Portfolio{retiredBook("done")},
		&fakeDashTrades{trades: []domain.Trade{
			dashTrade("done", "005827", domain.TradeSideBuy, "2025-01-01", 1000, shares(1000)),
			dashTrade("done", "005827", domain.TradeSideSell, "2025-06-01", 1500, shares(1000)),
		}},
	).GetOverview(context.Background(), "u1")
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}

	if ov.RealizedPnL != 500 {
		t.Fatalf("realized = %.2f, want 500 — archiving a book does not unbank its profit", ov.RealizedPnL)
	}
	// And the combined total is still published: the book has no live holdings, but
	// it has a banked result, and that is a real answer to "how much have I made".
	if ov.TotalPnL == nil || *ov.TotalPnL != 500 {
		t.Fatalf("total = %v, want 500", ov.TotalPnL)
	}
}

// With every book retired there is nothing held, and 0 是真的 0 — not the "unknown"
// the repo's other zeroes stand for. What matters is that the page can tell the
// difference, which the count is for.
func TestOverviewWithEveryBookRetired(t *testing.T) {
	ov, _ := dashboardWith(
		[]domain.Portfolio{retiredBook("done", held("110022", 4000, 3000))},
		&fakeDashTrades{},
	).GetOverview(context.Background(), "u1")

	if ov.TotalInvested != 0 || ov.PortfolioCount != 0 {
		t.Fatalf("invested = %.2f count = %d", ov.TotalInvested, ov.PortfolioCount)
	}
	if ov.ArchivedCount != 1 {
		t.Fatalf("archived count = %d; without it the empty page cannot explain itself", ov.ArchivedCount)
	}
}

func TestOverviewReportsNoArchivedCountWhenEveryBookIsLive(t *testing.T) {
	ov, _ := dashboardWith([]domain.Portfolio{costedBook("live", held("110022", 100, 90))}, &fakeDashTrades{}).
		GetOverview(context.Background(), "u1")
	if ov.ArchivedCount != 0 {
		t.Fatalf("archived count = %d with no archived books", ov.ArchivedCount)
	}
}
