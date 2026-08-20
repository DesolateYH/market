package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Passphrases are bcrypt-hashed, so each guess costs the server real time — but the
// global 60-a-minute allowance still permits thousands of attempts an hour against a
// weak one, and a fresh deployment ships with a known default.
func TestLoginIsRateLimitedHarderThanEverythingElse(t *testing.T) {
	r := NewRouter(RouterArgs{
		Auth:           newTestAuth("u1", "user"),
		AuthHandler:    NewAuthHandler(newTestAuth("u1", "user")),
		AllowedOrigins: []string{"*"},
	})

	attempt := func() int {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"passphrase":"guess"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "203.0.113.9:1234"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}

	limited := false
	for i := 0; i < loginAttemptsPerMinute+2; i++ {
		if attempt() == http.StatusTooManyRequests {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatalf("%d guesses from one address went through unthrottled", loginAttemptsPerMinute+2)
	}
	if loginAttemptsPerMinute > 20 {
		t.Fatalf("a %d-a-minute allowance is not a meaningful bound on guessing", loginAttemptsPerMinute)
	}
}

// A mistyping human must not be locked out, so the limit has to leave room for a few
// honest attempts in a row.
func TestAFewLoginAttemptsAreAllowed(t *testing.T) {
	r := NewRouter(RouterArgs{
		Auth:           newTestAuth("u1", "user"),
		AuthHandler:    NewAuthHandler(newTestAuth("u1", "user")),
		AllowedOrigins: []string{"*"},
	})

	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"passphrase":"x"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "203.0.113.10:1234"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			t.Fatalf("attempt %d was throttled; a mistyping human would be locked out", i+1)
		}
	}
	if loginAttemptsPerMinute < 5 {
		t.Fatalf("allowance of %d is too tight for someone mistyping", loginAttemptsPerMinute)
	}
}

// The tight limit is for this route only: a dashboard fires a dozen requests per load
// and must not compete with it.
func TestTheLoginLimitDoesNotBindOtherRoutes(t *testing.T) {
	r := NewRouter(RouterArgs{
		Auth:           newTestAuth("u1", "user"),
		AuthHandler:    NewAuthHandler(newTestAuth("u1", "user")),
		AllowedOrigins: []string{"*"},
	})

	for i := 0; i < loginAttemptsPerMinute+5; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
		req.RemoteAddr = "203.0.113.11:1234"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			t.Fatalf("request %d to a normal route was throttled by the login limit", i+1)
		}
	}
}
