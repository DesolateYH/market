package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func archiveFixture(t *testing.T) (*PortfolioRepository, string, string) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	repo := NewPortfolioRepository(conn)
	ctx := context.Background()
	live, err := repo.Create(ctx, "u1", domain.Portfolio{Name: "在用", Holdings: []domain.Holding{{Code: "110022", Amount: 1000}}})
	if err != nil {
		t.Fatalf("create live: %v", err)
	}
	done, err := repo.Create(ctx, "u1", domain.Portfolio{Name: "已结束", Holdings: []domain.Holding{{Code: "005827", Amount: 500}}})
	if err != nil {
		t.Fatalf("create done: %v", err)
	}
	return repo, live, done
}

// A freshly created book is live: the column is nullable with no default, so
// every book that predates the feature comes back live too.
func TestPortfolioStartsLive(t *testing.T) {
	repo, live, _ := archiveFixture(t)
	got, err := repo.Get(context.Background(), "u1", live)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Archived() {
		t.Fatalf("a new portfolio must not be archived: %+v", got.ArchivedAt)
	}
}

func TestArchiveAndRestoreARoundTrip(t *testing.T) {
	repo, _, done := archiveFixture(t)
	ctx := context.Background()

	if err := repo.SetArchived(ctx, "u1", done, true); err != nil {
		t.Fatalf("archive: %v", err)
	}
	got, _ := repo.Get(ctx, "u1", done)
	if !got.Archived() {
		t.Fatal("expected the book to be archived")
	}
	// The timestamp is the point: the list can say when it was retired.
	if got.ArchivedAt.IsZero() {
		t.Fatal("archived_at must carry a real time")
	}

	if err := repo.SetArchived(ctx, "u1", done, false); err != nil {
		t.Fatalf("restore: %v", err)
	}
	got, _ = repo.Get(ctx, "u1", done)
	if got.Archived() {
		t.Fatalf("expected the book back live, got %v", got.ArchivedAt)
	}
}

// Archiving is not deleting, and this is the whole reason to have it: the ledger,
// the snapshots and the analysis history are exactly what makes a finished book
// worth keeping.
func TestArchivingKeepsTheHoldings(t *testing.T) {
	repo, _, done := archiveFixture(t)
	ctx := context.Background()
	if err := repo.SetArchived(ctx, "u1", done, true); err != nil {
		t.Fatalf("archive: %v", err)
	}

	got, _ := repo.Get(ctx, "u1", done)
	if len(got.Holdings) != 1 || got.Holdings[0].Code != "005827" {
		t.Fatalf("archiving lost the holdings: %+v", got.Holdings)
	}
}

// The list still carries archived books — hiding them is the caller's decision,
// and the account-wide P&L has to keep counting what they banked.
func TestListStillReturnsArchivedBooks(t *testing.T) {
	repo, _, done := archiveFixture(t)
	ctx := context.Background()
	if err := repo.SetArchived(ctx, "u1", done, true); err != nil {
		t.Fatalf("archive: %v", err)
	}

	all, err := repo.List(ctx, "u1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected both books, got %d", len(all))
	}
}

// The background sweeps are the reason archiving is more than a filter: a daily
// value snapshot and an alert evaluation for a book nobody holds is upstream quota
// spent on nothing, every hour, forever.
func TestArchivedBooksLeaveTheBackgroundSweep(t *testing.T) {
	repo, live, done := archiveFixture(t)
	ctx := context.Background()
	if err := repo.SetArchived(ctx, "u1", done, true); err != nil {
		t.Fatalf("archive: %v", err)
	}

	owned, err := repo.ListAllOwned(ctx)
	if err != nil {
		t.Fatalf("ListAllOwned: %v", err)
	}
	if len(owned) != 1 || owned[0].Portfolio.ID != live {
		t.Fatalf("the sweep must see only the live book, got %+v", owned)
	}
}

// Another account's book is not archivable from here, same as every other write.
func TestArchiveIsScopedToTheOwner(t *testing.T) {
	repo, _, done := archiveFixture(t)
	if err := repo.SetArchived(context.Background(), "someone-else", done, true); err == nil {
		t.Fatal("expected archiving another account's portfolio to fail")
	}
}
