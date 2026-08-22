package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestRateLimiterAllowsUpToTheLimitThenBlocks(t *testing.T) {
	base := time.Date(2026, 7, 27, 9, 0, 0, 0, time.UTC)
	now := base
	limiter := newRateLimiter(3, time.Minute, func() time.Time { return now })

	for i := 1; i <= 3; i++ {
		if !limiter.allow("1.1.1.1") {
			t.Fatalf("request %d should be allowed", i)
		}
	}
	if limiter.allow("1.1.1.1") {
		t.Fatal("the 4th request in the window should be blocked")
	}
	// A different client keeps its own budget.
	if !limiter.allow("2.2.2.2") {
		t.Fatal("a different client should not inherit the block")
	}
	// The window rolls over.
	now = base.Add(time.Minute + time.Second)
	if !limiter.allow("1.1.1.1") {
		t.Fatal("a new window should reset the count")
	}
}

func TestRateLimiterEvictsIdleClients(t *testing.T) {
	base := time.Date(2026, 7, 27, 9, 0, 0, 0, time.UTC)
	now := base
	limiter := newRateLimiter(60, time.Minute, func() time.Time { return now })

	// A port scanner (or a NAT'd crowd) hits the API from many addresses once.
	for i := 0; i < 5000; i++ {
		limiter.allow(fmt.Sprintf("10.0.%d.%d", i/256, i%256))
	}

	// Long after their windows expired, one more request arrives.
	now = base.Add(10 * time.Minute)
	limiter.allow("1.1.1.1")

	if got := limiter.size(); got > 1 {
		t.Fatalf("stale buckets should be evicted, still holding %d", got)
	}
}

func TestTrustedProxyCIDRsParse(t *testing.T) {
	if err := gin.New().SetTrustedProxies(trustedProxyCIDRs); err != nil {
		t.Fatalf("trustedProxyCIDRs must stay parseable: %v", err)
	}
}

// One signed-in person clicking around passes 60 requests a minute without
// trying. The dashboard alone opens ten (overview, portfolios, batched quotes,
// the digest, holding news, the unread count, the model badge, /auth/me, the
// task list and its stream); the report list polls, quotes refresh every
// minute, and the bell every thirty seconds. Six pages in a minute and the
// whole API answered 429 — with "too many requests", in English, until the
// commit before this one.
//
// Worse on the deployment this runs on: the limit was keyed by IP, so several
// accounts behind one office address shared a single budget of 60.
func TestBrowsingASessionIsNotRateLimited(t *testing.T) {
	router := newTestRouter(RouterArgs{AllowedOrigins: []string{"*"}})

	for i := 1; i <= 200; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
		req.RemoteAddr = "203.0.113.7:1234"
		router.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			t.Fatalf("request %d of a normal session was rate limited", i)
		}
	}
}

// The budget exists for this: an unauthenticated caller guessing passphrases.
// It shared the browsing budget, so a brute-forcer got sixty tries a minute
// while a legitimate user got locked out of the whole API at the same number.
func TestLoginAttemptsAreLimitedLongBeforeBrowsingIs(t *testing.T) {
	router := newTestRouter(RouterArgs{AllowedOrigins: []string{"*"}})

	attempts := 0
	for i := 1; i <= 200; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"passphrase":"guess"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "203.0.113.9:1234"
		router.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			break
		}
		attempts++
	}
	if attempts >= 60 {
		t.Fatalf("a passphrase guesser got %d attempts in one window; the login budget is not tighter than the browsing one", attempts)
	}
	if attempts == 0 {
		t.Fatal("the first login attempt must be allowed")
	}
}

// Locking someone out of the API is one thing; locking them out of the login
// page while their session has already expired leaves them with no way back in.
func TestExhaustingTheLoginBudgetLeavesTheRestOfTheAPIAlone(t *testing.T) {
	router := newTestRouter(RouterArgs{AllowedOrigins: []string{"*"}})

	for i := 0; i < 100; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"passphrase":"guess"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "203.0.113.11:1234"
		router.ServeHTTP(rec, req)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req.RemoteAddr = "203.0.113.11:1234"
	router.ServeHTTP(rec, req)
	if rec.Code == http.StatusTooManyRequests {
		t.Fatal("guessed passphrases must not spend the browsing budget")
	}
}

// A 429 with no Retry-After leaves the client guessing, so it either retries
// immediately (and is refused again) or gives up. The window is fixed, so the
// server knows exactly how long is left.
func TestRateLimitedResponseSaysHowLongToWait(t *testing.T) {
	router := newTestRouter(RouterArgs{AllowedOrigins: []string{"*"}})

	var limited *httptest.ResponseRecorder
	for i := 0; i < 400; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"passphrase":"guess"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "203.0.113.13:1234"
		router.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			limited = rec
			break
		}
	}
	if limited == nil {
		t.Fatal("expected the login budget to run out")
	}
	after := limited.Header().Get("Retry-After")
	if after == "" {
		t.Fatal("a 429 must say when to come back")
	}
	seconds, err := strconv.Atoi(after)
	if err != nil || seconds <= 0 || seconds > 60 {
		t.Fatalf("Retry-After should be the seconds left in the window, got %q", after)
	}
}
