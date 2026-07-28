package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// publicRoutes are the only endpoints allowed to answer without a session.
// Everything else in this app is one person's financial data.
var publicRoutes = map[string]bool{
	"GET /api/health":      true,
	"POST /api/auth/login": true,
}

// TestEveryRouteRequiresASession walks the real route table and calls each
// endpoint without a token. It exists so that adding a handler above the
// api.Use(RequireAuth(...)) line — an easy mistake, the file is 200 lines of
// registrations — fails here instead of shipping an open endpoint.
func TestEveryRouteRequiresASession(t *testing.T) {
	auth := newTestAuth("u-test", "admin")
	router := NewRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		Auth:             auth,
		AuthHandler:      NewAuthHandler(auth),
		AllowedOrigins:   []string{"*"},
	})

	for i, route := range router.Routes() {
		key := route.Method + " " + route.Path
		if publicRoutes[key] {
			continue
		}
		// Fill path params with something harmless; the request must be
		// rejected before any handler looks at them.
		path := route.Path
		for _, param := range []string{":id", ":runId", ":userId"} {
			path = strings.ReplaceAll(path, param, "x")
		}
		if strings.Contains(path, ":") || strings.Contains(path, "*") {
			t.Fatalf("unhandled path parameter in %q — extend the substitution list", route.Path)
		}

		req := httptest.NewRequest(route.Method, path, nil)
		// A distinct source per route: the whole table is more requests than
		// the per-IP rate limit allows, and a 429 would mask the 401.
		req.RemoteAddr = fmt.Sprintf("203.0.113.%d:1234", i%250+1)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s answered %d without a session, want 401", key, rec.Code)
		}
	}
}

func TestThePublicRoutesStayPublic(t *testing.T) {
	auth := newTestAuth("u-test", "admin")
	router := NewRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		Auth:             auth,
		AuthHandler:      NewAuthHandler(auth),
		AllowedOrigins:   []string{"*"},
	})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("health = %d, want 200 — it is what the container probe calls", rec.Code)
	}

	// Login must stay reachable, and must not 401 (that is how you get a token).
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"passphrase":"nope"}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	if rec.Code == http.StatusUnauthorized && strings.Contains(rec.Body.String(), "missing bearer token") {
		t.Fatal("login itself must not require a token")
	}
}
