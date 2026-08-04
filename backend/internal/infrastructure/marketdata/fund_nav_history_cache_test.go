package marketdata

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type countingNavSource struct {
	calls  int
	series []domain.FundNetValuePoint
	err    error
}

func (c *countingNavSource) FundNavHistory(_ context.Context, _ string) ([]domain.FundNetValuePoint, error) {
	c.calls++
	if c.err != nil {
		return nil, c.err
	}
	return c.series, nil
}

func navSeries() []domain.FundNetValuePoint {
	return []domain.FundNetValuePoint{
		{Date: "2026-01-05", NetValue: 1.0},
		{Date: "2026-01-06", NetValue: 1.1},
	}
}

func TestCachingFundNavHistorySkipsTheSecondFetch(t *testing.T) {
	inner := &countingNavSource{series: navSeries()}
	cache := NewCachingFundNavHistory(inner, 30*time.Minute)
	ctx := context.Background()

	first, err := cache.FundNavHistory(ctx, "161725")
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, err := cache.FundNavHistory(ctx, "161725")
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	// A backtest walks every pick of a run, and overlapping runs recommend the
	// same funds; the feed is ~400KB per fund.
	if inner.calls != 1 {
		t.Fatalf("inner called %d times, want 1", inner.calls)
	}
	if len(first) != 2 || len(second) != 2 || second[1].NetValue != 1.1 {
		t.Fatalf("cached series differs: %+v vs %+v", first, second)
	}
	if _, err := cache.FundNavHistory(ctx, "110011"); err != nil {
		t.Fatalf("other code: %v", err)
	}
	if inner.calls != 2 {
		t.Fatalf("a different code must be its own entry: inner called %d times", inner.calls)
	}
}

func TestCachingFundNavHistoryHandsOutACopy(t *testing.T) {
	inner := &countingNavSource{series: navSeries()}
	cache := NewCachingFundNavHistory(inner, 30*time.Minute)
	ctx := context.Background()

	first, _ := cache.FundNavHistory(ctx, "161725")
	first[0].NetValue = 999

	second, _ := cache.FundNavHistory(ctx, "161725")
	if second[0].NetValue != 1.0 {
		t.Fatalf("a caller's edit reached the cached slice: %+v", second)
	}
}

func TestCachingFundNavHistoryDoesNotCacheAFailure(t *testing.T) {
	inner := &countingNavSource{err: errors.New("upstream down")}
	cache := NewCachingFundNavHistory(inner, 30*time.Minute)
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		if _, err := cache.FundNavHistory(ctx, "161725"); err == nil {
			t.Fatal("expected the failure to be reported")
		}
	}
	// Caching it would leave the backtest broken for the whole TTL instead of
	// just this attempt.
	if inner.calls != 2 {
		t.Fatalf("inner called %d times, want 2 — a failure must not be cached", inner.calls)
	}
}

func TestCachingFundNavHistoryRefetchesWhenStale(t *testing.T) {
	inner := &countingNavSource{series: navSeries()}
	cache := NewCachingFundNavHistory(inner, time.Minute)
	clock := time.Date(2026, 8, 4, 9, 0, 0, 0, time.UTC)
	cache.now = func() time.Time { return clock }
	ctx := context.Background()

	if _, err := cache.FundNavHistory(ctx, "161725"); err != nil {
		t.Fatalf("first: %v", err)
	}
	clock = clock.Add(2 * time.Minute)
	if _, err := cache.FundNavHistory(ctx, "161725"); err != nil {
		t.Fatalf("second: %v", err)
	}
	if inner.calls != 2 {
		t.Fatalf("inner called %d times, want 2 — a new NAV is published daily", inner.calls)
	}
}
