package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func bookEditedAt(id string, editedAt time.Time, holdings ...domain.Holding) domain.Portfolio {
	return domain.Portfolio{
		ID: id, Name: id, Holdings: holdings,
		CreatedAt: editedAt, UpdatedAt: editedAt,
	}
}

// The premise, which nothing on the dashboard said out loud: a holding's 金额 is a
// market value the user typed in. No quote ever rewrites it, so 总资产 is exactly as
// fresh as the last time someone edited a book — and it is presented as if it were
// today's number.
func TestOverviewReportsHowStaleTheAmountsAre(t *testing.T) {
	now := time.Date(2026, 8, 19, 6, 0, 0, 0, time.UTC)
	svc := dashboardWith(
		[]domain.Portfolio{
			bookEditedAt("fresh", now.AddDate(0, 0, -2), held("110022", 6000, 5000)),
			bookEditedAt("stale", now.AddDate(0, 0, -40), held("005827", 4000, 3000)),
		},
		&fakeDashTrades{},
	).WithClock(func() time.Time { return now })

	ov, err := svc.GetOverview(context.Background(), "u1")
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if ov.HoldingsAgeDays == nil {
		t.Fatal("no age reported; the whole point is that the total's freshness is knowable")
	}
	// The oldest book, not the newest: the total is a sum, so it is only as fresh as
	// its stalest part. Reporting the freshest would be flattering and wrong.
	if *ov.HoldingsAgeDays != 40 {
		t.Fatalf("age = %d days, want 40 — the total is only as fresh as its oldest input", *ov.HoldingsAgeDays)
	}
}

// A book with no positions has no amounts that could go stale, so it must not drag
// the figure: someone's empty scratch book from March is not evidence about the
// account they actually maintain.
func TestOverviewIgnoresBooksWithNoHoldings(t *testing.T) {
	now := time.Date(2026, 8, 19, 6, 0, 0, 0, time.UTC)
	svc := dashboardWith(
		[]domain.Portfolio{
			bookEditedAt("live", now.AddDate(0, 0, -1), held("110022", 6000, 5000)),
			bookEditedAt("empty", now.AddDate(0, 0, -200)),
		},
		&fakeDashTrades{},
	).WithClock(func() time.Time { return now })

	ov, _ := svc.GetOverview(context.Background(), "u1")
	if ov.HoldingsAgeDays == nil || *ov.HoldingsAgeDays != 1 {
		t.Fatalf("age = %v, want 1", ov.HoldingsAgeDays)
	}
}

// Archived books are out of every other holdings figure; they must be out of this
// one too, or retiring a book would permanently pin the account as stale.
func TestOverviewIgnoresArchivedBooksWhenAgeingTheAmounts(t *testing.T) {
	now := time.Date(2026, 8, 19, 6, 0, 0, 0, time.UTC)
	retired := retiredBook("done", held("005827", 4000, 3000))
	retired.UpdatedAt = now.AddDate(0, 0, -300)
	live := bookEditedAt("live", now.AddDate(0, 0, -3), held("110022", 6000, 5000))

	svc := dashboardWith([]domain.Portfolio{live, retired}, &fakeDashTrades{}).
		WithClock(func() time.Time { return now })

	ov, _ := svc.GetOverview(context.Background(), "u1")
	if ov.HoldingsAgeDays == nil || *ov.HoldingsAgeDays != 3 {
		t.Fatalf("age = %v, want 3", ov.HoldingsAgeDays)
	}
}

// Nothing held at all means there is no total whose freshness could matter, and a 0
// would read as "updated today".
func TestOverviewReportsNoAgeWithoutHoldings(t *testing.T) {
	now := time.Date(2026, 8, 19, 6, 0, 0, 0, time.UTC)
	svc := dashboardWith([]domain.Portfolio{bookEditedAt("empty", now)}, &fakeDashTrades{}).
		WithClock(func() time.Time { return now })

	ov, _ := svc.GetOverview(context.Background(), "u1")
	if ov.HoldingsAgeDays != nil {
		t.Fatalf("age = %d with nothing held", *ov.HoldingsAgeDays)
	}
}

// Edited today is 0 days, which is a real answer and distinct from "unknown".
func TestOverviewReportsZeroForAmountsEditedToday(t *testing.T) {
	now := time.Date(2026, 8, 19, 6, 0, 0, 0, time.UTC)
	svc := dashboardWith(
		[]domain.Portfolio{bookEditedAt("live", now.Add(-2*time.Hour), held("110022", 6000, 5000))},
		&fakeDashTrades{},
	).WithClock(func() time.Time { return now })

	ov, _ := svc.GetOverview(context.Background(), "u1")
	if ov.HoldingsAgeDays == nil || *ov.HoldingsAgeDays != 0 {
		t.Fatalf("age = %v, want 0", ov.HoldingsAgeDays)
	}
}

// A clock that was never wired must not produce an age measured from the zero time,
// which would report every account as ~740,000 days stale.
func TestOverviewAgeUsesARealClockByDefault(t *testing.T) {
	svc := dashboardWith(
		[]domain.Portfolio{bookEditedAt("live", time.Now().AddDate(0, 0, -5), held("110022", 6000, 5000))},
		&fakeDashTrades{},
	)

	ov, _ := svc.GetOverview(context.Background(), "u1")
	if ov.HoldingsAgeDays == nil || *ov.HoldingsAgeDays != 5 {
		t.Fatalf("age = %v, want 5 against the wall clock", ov.HoldingsAgeDays)
	}
}
