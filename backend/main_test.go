package main

import (
	"context"
	"errors"
	"market-backend/internal/application"
	"market-backend/internal/infrastructure/repository"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestAllowedOriginsFromEnvDefaultsToLocalhostAndLoopback(t *testing.T) {
	got := allowedOriginsFromEnv("")
	want := []string{"http://localhost:5173", "http://127.0.0.1:5173"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("allowedOriginsFromEnv default = %+v, want %+v", got, want)
	}
}

func TestAllowedOriginsFromEnvTrimsEntries(t *testing.T) {
	got := allowedOriginsFromEnv(" http://localhost:5173, http://127.0.0.1:5173 ,,")
	want := []string{"http://localhost:5173", "http://127.0.0.1:5173"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("allowedOriginsFromEnv trim = %+v, want %+v", got, want)
	}
}

// --- housekeeping ---

type stubPruner struct {
	before int64
	calls  int
	err    error
}

func (s *stubPruner) Prune(_ context.Context, before int64) (int64, error) {
	s.calls++
	s.before = before
	return 2, s.err
}

type stubSessions struct {
	now   time.Time
	calls int
	err   error
}

func (s *stubSessions) DeleteExpired(_ context.Context, now time.Time) (int64, error) {
	s.calls++
	s.now = now
	return 1, s.err
}

type stubEventPruner struct {
	before time.Time
	calls  int
	err    error
}

func (s *stubEventPruner) Prune(_ context.Context, before time.Time) (int64, error) {
	s.calls++
	s.before = before
	return 3, s.err
}

func TestHousekeepingExpiresEachTableByItsOwnWindow(t *testing.T) {
	cache, sessions, events := &stubPruner{}, &stubSessions{}, &stubEventPruner{}
	now := time.Date(2026, 7, 28, 3, 0, 0, 0, time.UTC)

	runHousekeeping(context.Background(), housekeepingDeps{
		marketCache: cache, sessions: sessions, loginEvents: events,
	}, now)

	if cache.calls != 1 || sessions.calls != 1 || events.calls != 1 {
		t.Fatalf("calls: cache=%d sessions=%d events=%d, want 1 each", cache.calls, sessions.calls, events.calls)
	}
	if want := now.Add(-marketCacheRetention).Unix(); cache.before != want {
		t.Fatalf("market cache cutoff = %d, want %d", cache.before, want)
	}
	if !sessions.now.Equal(now) {
		t.Fatalf("sessions expired against %v, want %v", sessions.now, now)
	}
	if want := now.Add(-loginEventRetention); !events.before.Equal(want) {
		t.Fatalf("login event cutoff = %v, want %v", events.before, want)
	}
}

func TestHousekeepingKeepsGoingWhenOneTableFails(t *testing.T) {
	cache := &stubPruner{err: errors.New("locked")}
	sessions, events := &stubSessions{}, &stubEventPruner{}

	runHousekeeping(context.Background(), housekeepingDeps{
		marketCache: cache, sessions: sessions, loginEvents: events,
	}, time.Now())

	if sessions.calls != 1 || events.calls != 1 {
		t.Fatalf("a failing table stopped the sweep: sessions=%d events=%d", sessions.calls, events.calls)
	}
}

func TestHousekeepingSurvivesAPanickingDependency(t *testing.T) {
	// The sweep runs on a bare goroutine: a panic here would take the backend
	// down with it.
	runHousekeeping(context.Background(), housekeepingDeps{marketCache: panickyPruner{}}, time.Now())
}

type panickyPruner struct{}

func (panickyPruner) Prune(context.Context, int64) (int64, error) { panic("boom") }

func TestHousekeepingSkipsUnconfiguredTables(t *testing.T) {
	runHousekeeping(context.Background(), housekeepingDeps{}, time.Now()) // must not panic
}

func TestAsJobTargetGoneOnlyWrapsAMissingTarget(t *testing.T) {
	// A schedule whose portfolio was deleted must retire itself; a transient
	// failure must not.
	gone := asJobTargetGone(repository.ErrNotFound, "组合", "p1")
	if !errors.Is(gone, application.ErrJobTargetGone) {
		t.Fatalf("a not-found should map to ErrJobTargetGone, got %v", gone)
	}
	if !strings.Contains(gone.Error(), "p1") {
		t.Fatalf("the message should name the target: %v", gone)
	}

	transient := errors.New("upstream timeout")
	if errors.Is(asJobTargetGone(transient, "组合", "p1"), application.ErrJobTargetGone) {
		t.Fatal("a transient error must not retire the job")
	}
}
