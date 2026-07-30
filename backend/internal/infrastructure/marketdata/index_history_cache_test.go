package marketdata

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type countingIndexSource struct {
	mu      sync.Mutex
	calls   int
	symbols []string
	closes  []domain.IndexClose
	err     error
}

func (c *countingIndexSource) DailyCloses(_ context.Context, symbol string, _ int) ([]domain.IndexClose, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	c.symbols = append(c.symbols, symbol)
	return c.closes, c.err
}

func fixedClose(day int) []domain.IndexClose {
	return []domain.IndexClose{{Date: time.Date(2026, 3, day, 0, 0, 0, 0, time.UTC), Close: 4000}}
}

// Every performance page load asked the exchange for the same index history, and
// the portfolio detail tab started asking too — so opening a portfolio cost two
// upstream fetches of data that only changes once a day.
func TestCachingIndexHistoryFetchesOncePerWindow(t *testing.T) {
	inner := &countingIndexSource{closes: fixedClose(2)}
	now := time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC)
	c := NewCachingIndexHistory(inner, 30*time.Minute)
	c.now = func() time.Time { return now }

	for i := 0; i < 5; i++ {
		got, err := c.DailyCloses(context.Background(), "sh000300", 60)
		if err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
		if len(got) != 1 || got[0].Close != 4000 {
			t.Fatalf("call %d returned %+v", i, got)
		}
	}
	if inner.calls != 1 {
		t.Fatalf("hit upstream %d times, want 1", inner.calls)
	}
}

func TestCachingIndexHistoryRefetchesAfterTheTTL(t *testing.T) {
	inner := &countingIndexSource{closes: fixedClose(2)}
	now := time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC)
	c := NewCachingIndexHistory(inner, 30*time.Minute)
	c.now = func() time.Time { return now }

	if _, err := c.DailyCloses(context.Background(), "sh000300", 60); err != nil {
		t.Fatalf("first: %v", err)
	}
	now = now.Add(31 * time.Minute)
	if _, err := c.DailyCloses(context.Background(), "sh000300", 60); err != nil {
		t.Fatalf("second: %v", err)
	}
	if inner.calls != 2 {
		t.Fatalf("calls = %d, want 2 (the window expired)", inner.calls)
	}
}

func TestCachingIndexHistoryKeepsSymbolsApart(t *testing.T) {
	inner := &countingIndexSource{closes: fixedClose(2)}
	c := NewCachingIndexHistory(inner, 30*time.Minute)
	c.now = func() time.Time { return time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC) }

	for _, symbol := range []string{"sh000300", "sh000001", "sh000300"} {
		if _, err := c.DailyCloses(context.Background(), symbol, 60); err != nil {
			t.Fatalf("%s: %v", symbol, err)
		}
	}
	// One fetch each; the repeat is served from the cache — a shared entry would
	// have shown 上证 data under 沪深300.
	if inner.calls != 2 {
		t.Fatalf("calls = %d, want 2", inner.calls)
	}
}

// A larger window than the cached one needs a real fetch: the cached slice does
// not reach far enough back, and serving it would silently shorten the comparison.
func TestCachingIndexHistoryRefetchesForAWiderWindow(t *testing.T) {
	inner := &countingIndexSource{closes: fixedClose(2)}
	c := NewCachingIndexHistory(inner, 30*time.Minute)
	c.now = func() time.Time { return time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC) }

	if _, err := c.DailyCloses(context.Background(), "sh000300", 60); err != nil {
		t.Fatalf("first: %v", err)
	}
	if _, err := c.DailyCloses(context.Background(), "sh000300", 600); err != nil {
		t.Fatalf("wider: %v", err)
	}
	if inner.calls != 2 {
		t.Fatalf("calls = %d, want 2 (the wider window is not covered)", inner.calls)
	}
	// A narrower one is covered by what is already held.
	if _, err := c.DailyCloses(context.Background(), "sh000300", 30); err != nil {
		t.Fatalf("narrower: %v", err)
	}
	if inner.calls != 2 {
		t.Fatalf("calls = %d; a narrower window should be served from the cache", inner.calls)
	}
}

func TestCachingIndexHistoryDoesNotCacheAFailure(t *testing.T) {
	inner := &countingIndexSource{err: errors.New("upstream 502")}
	c := NewCachingIndexHistory(inner, 30*time.Minute)
	c.now = func() time.Time { return time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC) }

	for i := 0; i < 3; i++ {
		if _, err := c.DailyCloses(context.Background(), "sh000300", 60); err == nil {
			t.Fatalf("call %d: expected the error to surface", i)
		}
	}
	// Caching a failure would keep the comparison broken for the whole window.
	if inner.calls != 3 {
		t.Fatalf("calls = %d, want 3", inner.calls)
	}
}

func TestCachingIndexHistoryIsSafeUnderConcurrentReads(t *testing.T) {
	inner := &countingIndexSource{closes: fixedClose(2)}
	c := NewCachingIndexHistory(inner, 30*time.Minute)
	c.now = func() time.Time { return time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC) }

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = c.DailyCloses(context.Background(), "sh000300", 60)
		}()
	}
	wg.Wait()
	if inner.calls == 0 {
		t.Fatal("nothing reached upstream at all")
	}
}

// The cached slice must not be the same backing array the caller can sort in
// place — alignBenchmark sorts what it is given.
func TestCachingIndexHistoryHandsOutACopy(t *testing.T) {
	inner := &countingIndexSource{closes: []domain.IndexClose{
		{Date: time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC), Close: 4000},
		{Date: time.Date(2026, 3, 3, 0, 0, 0, 0, time.UTC), Close: 4100},
	}}
	c := NewCachingIndexHistory(inner, 30*time.Minute)
	c.now = func() time.Time { return time.Date(2026, 3, 3, 10, 0, 0, 0, time.UTC) }

	first, err := c.DailyCloses(context.Background(), "sh000300", 60)
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	first[0].Close = 1
	second, err := c.DailyCloses(context.Background(), "sh000300", 60)
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if second[0].Close != 4000 {
		t.Fatalf("the cache handed out its own slice: %v", second[0].Close)
	}
}
