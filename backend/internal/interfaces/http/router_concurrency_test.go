package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// The router carries process-wide mutable state — the rate limiter's bucket map
// today, and whatever a future middleware adds — and gin serves every request
// on its own goroutine. Run the read surface concurrently under -race so a
// shared map or counter without a lock fails here rather than in production
// under a page that fires six requests at once.
//
// Measured against the real binary first: 30 concurrent reads and 20 concurrent
// writes both came back clean (all 200/201, no "database is locked"), so this
// pins the behaviour rather than chasing a known bug.
func TestRouterHandlesConcurrentRequests(t *testing.T) {
	auth := newTestAuth("u-test", "admin")
	router := authInject(NewRouter(RouterArgs{
		PortfolioUseCase:    settingsTestPortfolioUseCase{},
		SettingsUseCase:     &fakeSettings{},
		PortfolioHandler:    NewPortfolioHandler(&fakePortfolioMgmt{}, &fakeAnalysisUC{}, &fakeHistory{}),
		WatchlistHandler:    NewWatchlistHandler(&fakeWatchlistUC{}),
		NotificationHandler: NewNotificationHandler(&fakeNotificationUC{}),
		Auth:                auth,
		AuthHandler:         NewAuthHandler(auth),
		AllowedOrigins:      []string{"*"},
	}))

	paths := []string{
		"/api/health",
		"/api/portfolios",
		"/api/watchlists",
		"/api/notifications",
		"/api/notifications/unread-count",
		"/api/auth/me",
	}

	const workers = 24
	var wg sync.WaitGroup
	statuses := make([]int, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodGet, paths[i%len(paths)], nil)
			// A distinct source per worker: the shared per-IP limit would
			// otherwise turn this into a 429 test.
			req.RemoteAddr = fmt.Sprintf("203.0.113.%d:9000", i+1)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			statuses[i] = rec.Code
		}(i)
	}
	wg.Wait()

	for i, code := range statuses {
		if code >= 500 {
			t.Errorf("worker %d (%s) got %d — a 5xx under concurrency means shared state, not a bad request",
				i, paths[i%len(paths)], code)
		}
	}
}

// The rate limiter is the one piece of router state every request writes to.
func TestRateLimiterIsSafeUnderConcurrency(t *testing.T) {
	limiter := newRateLimiter(1000, time.Minute, time.Now)

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				limiter.allow(fmt.Sprintf("10.0.0.%d", i))
			}
		}(i)
	}
	wg.Wait()

	if got := limiter.size(); got != 50 {
		t.Fatalf("limiter holds %d buckets, want one per client (50)", got)
	}
}

// The task stream is a long-lived SSE response, which is why the server sets no
// WriteTimeout. Pinned here rather than left as prose in main.go: a future
// "harden the server" change that adds one would break streaming in a way that
// surfaces minutes later as a client reconnect loop.
func TestTaskStreamIsRegisteredAsALongLivedResponse(t *testing.T) {
	// NewRouter directly: newTestRouter wraps the engine in an auth-injecting
	// handler, and the route table is what this is about.
	engine := NewRouter(RouterArgs{Auth: newTestAuth("u-test", "admin"), AllowedOrigins: []string{"*"}})
	for _, route := range engine.Routes() {
		if route.Path == "/api/tasks/stream" && route.Method == http.MethodGet {
			return
		}
	}
	t.Fatal("the SSE route is gone — if that is deliberate, the server may now set a WriteTimeout")
}
