package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeChangeSnapshots struct {
	snaps []repository.PortfolioSnapshot
	err   error
	since int64
}

func (f *fakeChangeSnapshots) ListSince(_ context.Context, _, _ string, sinceUnix int64) ([]repository.PortfolioSnapshot, error) {
	f.since = sinceUnix
	return f.snaps, f.err
}

func snapOn(date string, holdings ...domain.AnalyzedHolding) repository.PortfolioSnapshot {
	return repository.PortfolioSnapshot{TradeDate: date, Holdings: holdings}
}

func snapHolding(code string, amount, price float64) domain.AnalyzedHolding {
	return domain.AnalyzedHolding{Code: code, Amount: amount, Quote: domain.AssetQuote{Code: code, Price: price}}
}

func changeService(snaps *fakeChangeSnapshots) *PositionChangeService {
	svc := NewPositionChangeService(snaps)
	svc.now = func() time.Time { return time.Unix(1700000000, 0).UTC() }
	return svc
}

func TestPositionChangesComparesTheEndsOfTheWindow(t *testing.T) {
	svc := changeService(&fakeChangeSnapshots{snaps: []repository.PortfolioSnapshot{
		snapOn("2026-07-01", snapHolding("110022", 10000, 2)),
		snapOn("2026-07-15", snapHolding("110022", 10000, 2)),
		snapOn("2026-08-01", snapHolding("110022", 12000, 2), snapHolding("005827", 3000, 1)),
	}})

	got, err := svc.Changes(context.Background(), "u1", "p1", "30d")
	if err != nil {
		t.Fatalf("Changes: %v", err)
	}
	if got.FromDate != "2026-07-01" || got.ToDate != "2026-08-01" {
		t.Fatalf("compared %q..%q, want the oldest and newest in the window", got.FromDate, got.ToDate)
	}
	if got.SnapshotCount != 3 {
		t.Fatalf("snapshot count = %d, want 3", got.SnapshotCount)
	}
	if len(got.Changes) != 2 {
		t.Fatalf("expected the buy and the new position: %+v", got.Changes)
	}
}

// "Nothing moved" and "there is not enough history to tell" produce the same empty
// list and mean opposite things, so one of them has to say which it is.
func TestPositionChangesSaysWhenThereIsNothingToCompare(t *testing.T) {
	for _, tc := range []struct {
		name  string
		snaps []repository.PortfolioSnapshot
	}{
		{"never snapshotted", nil},
		{"one observation", []repository.PortfolioSnapshot{snapOn("2026-08-01", snapHolding("110022", 10000, 2))}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := changeService(&fakeChangeSnapshots{snaps: tc.snaps}).Changes(context.Background(), "u1", "p1", "30d")
			if err != nil {
				t.Fatalf("Changes: %v", err)
			}
			if got.Note == "" {
				t.Fatal("an uncomparable window has to say so rather than read as 'no changes'")
			}
			if len(got.Changes) != 0 {
				t.Fatalf("changes = %+v", got.Changes)
			}
		})
	}
}

// A book with four days of history asked about ninety compares those four days.
// Returning the window's own bounds would date the answer to observations that do
// not exist.
func TestPositionChangesDatesTheAnswerToRealObservations(t *testing.T) {
	svc := changeService(&fakeChangeSnapshots{snaps: []repository.PortfolioSnapshot{
		snapOn("2026-07-28", snapHolding("110022", 10000, 2)),
		snapOn("2026-07-31", snapHolding("110022", 10000, 2)),
	}})

	got, _ := svc.Changes(context.Background(), "u1", "p1", "90d")
	if got.FromDate != "2026-07-28" || got.ToDate != "2026-07-31" {
		t.Fatalf("dates = %q..%q", got.FromDate, got.ToDate)
	}
}

func TestPositionChangesPassesTheWindowDown(t *testing.T) {
	snaps := &fakeChangeSnapshots{}
	svc := changeService(snaps)
	if _, err := svc.Changes(context.Background(), "u1", "p1", "7d"); err != nil {
		t.Fatalf("Changes: %v", err)
	}
	want := time.Unix(1700000000, 0).UTC().Add(-7 * 24 * time.Hour).Unix()
	if snaps.since != want {
		t.Fatalf("since = %d, want %d", snaps.since, want)
	}
}

// The whole window unbounded is a real request: "when did this position first
// appear" has no useful default.
func TestPositionChangesSupportsTheWholeHistory(t *testing.T) {
	snaps := &fakeChangeSnapshots{}
	if _, err := changeService(snaps).Changes(context.Background(), "u1", "p1", "all"); err != nil {
		t.Fatalf("Changes: %v", err)
	}
	if snaps.since != 0 {
		t.Fatalf("since = %d, want 0 for the whole history", snaps.since)
	}
}

func TestPositionChangesPropagatesAReadFailure(t *testing.T) {
	_, err := changeService(&fakeChangeSnapshots{err: errors.New("db down")}).Changes(context.Background(), "u1", "p1", "30d")
	if err == nil {
		t.Fatal("a failed snapshot read must not read as 'no changes'")
	}
}
