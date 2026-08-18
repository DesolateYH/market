package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

// countingRuns records how often a run was read, which is the work the aggregate
// repeats: one Get plus a net value history per pick, per run in the window.
type countingRuns struct {
	inner *fakeBacktestRunsByID
	gets  int
}

func (c *countingRuns) Get(ctx context.Context, userID, id string) (domain.IndustryFundRun, error) {
	c.gets++
	return c.inner.Get(ctx, userID, id)
}

func cachedOverviewFixture(now func() time.Time) (*RecommendationBacktestService, *countingRuns, *fakeBacktestRunLister) {
	entry := 1.0
	runs := &countingRuns{inner: &fakeBacktestRunsByID{runs: map[string]domain.IndustryFundRun{
		"r1": {
			ID: "r1", IndustryKey: "semi", IndustryLabel: "半导体",
			Picks: []domain.IndustryFundPick{{Code: "A", Name: "甲", EntryNav: &entry, EntryNavDate: "2026-01-05"}},
		},
	}}}
	lister := &fakeBacktestRunLister{runs: []repository.IndustryRunSummary{
		{ID: "r1", IndustryKey: "semi", IndustryLabel: "半导体", Status: domain.IndustryRunCompleted, CreatedAt: time.Unix(1700000000, 0).UTC()},
	}}
	svc := NewRecommendationBacktestService(RecommendationBacktestServiceArgs{
		Runs:    runs,
		RunList: lister,
		Nav: &fakeNavHistory{byCode: map[string][]domain.FundNetValuePoint{
			"A": navSeries("2026-01-05", 40, 1.01),
		}},
		Outcomes: &fakeOutcomeStore{},
		Now:      now,
	})
	return svc, runs, lister
}

// Clicking between horizons re-ran the whole aggregate: one run read plus one net
// value history per pick, every time. Twenty runs of five picks is a hundred
// fetches for a number that has not changed.
func TestBacktestOverviewIsCachedAcrossRepeatedRequests(t *testing.T) {
	at := time.Unix(1700000200, 0).UTC()
	svc, runs, _ := cachedOverviewFixture(func() time.Time { return at })
	ctx := context.Background()

	first, err := svc.BacktestRecent(ctx, testUserID, 30, 20)
	if err != nil {
		t.Fatalf("BacktestRecent: %v", err)
	}
	after := runs.gets
	second, err := svc.BacktestRecent(ctx, testUserID, 30, 20)
	if err != nil {
		t.Fatalf("BacktestRecent: %v", err)
	}
	if runs.gets != after {
		t.Fatalf("the second identical request re-read %d run(s)", runs.gets-after)
	}
	if second.Summary.EvaluatedCount != first.Summary.EvaluatedCount {
		t.Fatalf("cached answer differs: %+v vs %+v", second.Summary, first.Summary)
	}
}

// A different horizon is a different question, and answering it from the 30-day
// cache would be worse than slow.
func TestBacktestOverviewCacheIsPerHorizonAndWindow(t *testing.T) {
	at := time.Unix(1700000200, 0).UTC()
	svc, runs, _ := cachedOverviewFixture(func() time.Time { return at })
	ctx := context.Background()

	if _, err := svc.BacktestRecent(ctx, testUserID, 30, 20); err != nil {
		t.Fatalf("BacktestRecent: %v", err)
	}
	before := runs.gets
	if _, err := svc.BacktestRecent(ctx, testUserID, 10, 20); err != nil {
		t.Fatalf("BacktestRecent: %v", err)
	}
	if runs.gets == before {
		t.Fatal("a different horizon was answered from the cache")
	}
	before = runs.gets
	if _, err := svc.BacktestRecent(ctx, testUserID, 10, 5); err != nil {
		t.Fatalf("BacktestRecent: %v", err)
	}
	if runs.gets == before {
		t.Fatal("a different run window was answered from the cache")
	}
}

// A run that finished after the answer was cached has to appear. The newest run's
// id and the run count are part of the key, so a new run misses without waiting
// for the clock.
func TestBacktestOverviewCacheMissesOnceANewRunLands(t *testing.T) {
	at := time.Unix(1700000200, 0).UTC()
	svc, runs, lister := cachedOverviewFixture(func() time.Time { return at })
	ctx := context.Background()

	if _, err := svc.BacktestRecent(ctx, testUserID, 30, 20); err != nil {
		t.Fatalf("BacktestRecent: %v", err)
	}
	before := runs.gets
	lister.runs = append([]repository.IndustryRunSummary{
		{ID: "r2", IndustryKey: "medical", IndustryLabel: "医药", Status: domain.IndustryRunCompleted, CreatedAt: time.Unix(1700000150, 0).UTC()},
	}, lister.runs...)

	if _, err := svc.BacktestRecent(ctx, testUserID, 30, 20); err != nil {
		t.Fatalf("BacktestRecent: %v", err)
	}
	if runs.gets == before {
		t.Fatal("a new run was hidden behind the cache")
	}
}

// Yesterday's answer is not today's: a pick that had not reached its horizon
// becomes measurable as bars accumulate, so the entry expires on the clock too.
func TestBacktestOverviewCacheExpires(t *testing.T) {
	at := time.Unix(1700000200, 0).UTC()
	clock := at
	svc, runs, _ := cachedOverviewFixture(func() time.Time { return clock })
	ctx := context.Background()

	if _, err := svc.BacktestRecent(ctx, testUserID, 30, 20); err != nil {
		t.Fatalf("BacktestRecent: %v", err)
	}
	before := runs.gets
	clock = at.Add(backtestOverviewTTL + time.Second)
	if _, err := svc.BacktestRecent(ctx, testUserID, 30, 20); err != nil {
		t.Fatalf("BacktestRecent: %v", err)
	}
	if runs.gets == before {
		t.Fatal("a stale entry was served past its TTL")
	}
}

// One account's aggregate must never answer another's, whatever the horizon.
func TestBacktestOverviewCacheIsPerAccount(t *testing.T) {
	at := time.Unix(1700000200, 0).UTC()
	svc, runs, _ := cachedOverviewFixture(func() time.Time { return at })
	ctx := context.Background()

	if _, err := svc.BacktestRecent(ctx, testUserID, 30, 20); err != nil {
		t.Fatalf("BacktestRecent: %v", err)
	}
	before := runs.gets
	if _, err := svc.BacktestRecent(ctx, "someone-else", 30, 20); err != nil {
		t.Fatalf("BacktestRecent: %v", err)
	}
	if runs.gets == before {
		t.Fatal("another account was served this account's aggregate")
	}
}
