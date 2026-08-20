package application

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

func unlistedTrade(portfolioID, code string, side domain.TradeSide, date string, amount, shares float64) domain.Trade {
	s := shares
	return domain.Trade{
		PortfolioID: portfolioID, Code: code, Side: side, TradeDate: date,
		Amount: amount, Shares: &s,
	}
}

// Recording a trade does not touch the holdings, so a buy logged and never added is a
// real position counting towards nothing: not the account total, not the industry mix,
// not a single alert. Nothing on any page the user visits routinely said so.
func TestOverviewCountsLedgerPositionsNoBookLists(t *testing.T) {
	book := costedBook("p1", held("110022", 6000, 5000))
	book.Name = "主组合"
	svc := dashboardWith([]domain.Portfolio{book}, &fakeDashTrades{trades: []domain.Trade{
		unlistedTrade("p1", "110022", domain.TradeSideBuy, "2026-01-05", 5000, 2500),
		// Bought and never listed:
		unlistedTrade("p1", "005827", domain.TradeSideBuy, "2026-02-05", 4000, 2000),
	}})

	ov, err := svc.GetOverview(context.Background(), "u1")
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if ov.UnlistedPositions != 1 {
		t.Fatalf("unlisted = %d, want 1", ov.UnlistedPositions)
	}
	// Named, so the warning can lead to the book that needs fixing rather than to a
	// list the reader then has to search.
	if ov.UnlistedBookID != "p1" || ov.UnlistedBookName != "主组合" {
		t.Fatalf("book = %q/%q", ov.UnlistedBookID, ov.UnlistedBookName)
	}
}

// A position the book lists is not unlisted, however stale its amount.
func TestOverviewDoesNotCountListedPositions(t *testing.T) {
	svc := dashboardWith(
		[]domain.Portfolio{costedBook("p1", held("110022", 6000, 5000))},
		&fakeDashTrades{trades: []domain.Trade{
			unlistedTrade("p1", "110022", domain.TradeSideBuy, "2026-01-05", 5000, 2500),
		}},
	)

	ov, _ := svc.GetOverview(context.Background(), "u1")
	if ov.UnlistedPositions != 0 {
		t.Fatalf("unlisted = %d", ov.UnlistedPositions)
	}
}

// Nothing is left of a closed position, so there is nothing missing from the book.
func TestOverviewDoesNotCountAClosedPosition(t *testing.T) {
	svc := dashboardWith(
		[]domain.Portfolio{costedBook("p1")},
		&fakeDashTrades{trades: []domain.Trade{
			unlistedTrade("p1", "110022", domain.TradeSideBuy, "2026-01-05", 5000, 2500),
			unlistedTrade("p1", "110022", domain.TradeSideSell, "2026-06-05", 6000, 2500),
		}},
	)

	ov, _ := svc.GetOverview(context.Background(), "u1")
	if ov.UnlistedPositions != 0 {
		t.Fatalf("unlisted = %d for a position that was closed", ov.UnlistedPositions)
	}
}

// A retired book is out of every other holdings figure, so its ledger must not raise a
// warning about a book nobody is maintaining any more.
func TestOverviewIgnoresArchivedBooksWhenCountingUnlisted(t *testing.T) {
	svc := dashboardWith(
		[]domain.Portfolio{retiredBook("done")},
		&fakeDashTrades{trades: []domain.Trade{
			unlistedTrade("done", "110022", domain.TradeSideBuy, "2026-01-05", 5000, 2500),
		}},
	)

	ov, _ := svc.GetOverview(context.Background(), "u1")
	if ov.UnlistedPositions != 0 {
		t.Fatalf("unlisted = %d for an archived book", ov.UnlistedPositions)
	}
}

// A ledger for a book that no longer exists says nothing about the books that do.
func TestOverviewIgnoresTradesForAMissingBook(t *testing.T) {
	svc := dashboardWith(
		[]domain.Portfolio{costedBook("p1", held("110022", 6000, 5000))},
		&fakeDashTrades{trades: []domain.Trade{
			unlistedTrade("gone", "005827", domain.TradeSideBuy, "2026-02-05", 4000, 2000),
		}},
	)

	ov, _ := svc.GetOverview(context.Background(), "u1")
	if ov.UnlistedPositions != 0 {
		t.Fatalf("unlisted = %d for a deleted book's ledger", ov.UnlistedPositions)
	}
}

// A ledger read that failed is not a ledger with nothing missing, and the count must
// not read as an all-clear.
func TestOverviewReportsNoUnlistedCountWhenTheLedgerCannotBeRead(t *testing.T) {
	svc := dashboardWith(
		[]domain.Portfolio{costedBook("p1", held("110022", 6000, 5000))},
		&fakeDashTrades{err: context.DeadlineExceeded},
	)

	ov, _ := svc.GetOverview(context.Background(), "u1")
	if ov.UnlistedPositions != 0 || ov.LedgerError == "" {
		t.Fatalf("unlisted=%d ledgerError=%q", ov.UnlistedPositions, ov.LedgerError)
	}
}

// Each book's ledger is compared against its own holdings: a code held in one book and
// traded in another is missing from the second, and pooling them would hide that.
func TestOverviewComparesEachBookAgainstItsOwnLedger(t *testing.T) {
	svc := dashboardWith(
		[]domain.Portfolio{
			costedBook("p1", held("110022", 6000, 5000)),
			costedBook("p2", held("005827", 4000, 3000)),
		},
		&fakeDashTrades{trades: []domain.Trade{
			// 110022 is held in p1 but traded in p2, where it is not listed.
			unlistedTrade("p2", "110022", domain.TradeSideBuy, "2026-01-05", 5000, 2500),
		}},
	)

	ov, _ := svc.GetOverview(context.Background(), "u1")
	if ov.UnlistedPositions != 1 || ov.UnlistedBookID != "p2" {
		t.Fatalf("unlisted=%d book=%q", ov.UnlistedPositions, ov.UnlistedBookID)
	}
}
