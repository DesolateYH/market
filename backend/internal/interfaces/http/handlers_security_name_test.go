package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeNameResolver struct {
	name string
	err  error
}

func (f fakeNameResolver) ResolveName(_ context.Context, _ string) (string, error) {
	return f.name, f.err
}

func newSecurityNameRouter(resolver fakeNameResolver) http.Handler {
	return newTestRouter(RouterArgs{
		SecurityNameHandler: NewSecurityNameHandler(resolver),
		AllowedOrigins:      []string{"http://localhost:5173"},
	})
}

func TestSecurityNameResolveOK(t *testing.T) {
	router := newSecurityNameRouter(fakeNameResolver{name: "贵州茅台"})
	req := httptest.NewRequest(http.MethodGet, "/api/securities/resolve-name?code=600519", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "贵州茅台") {
		t.Fatalf("resolve: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestSecurityNameResolveMissingCode(t *testing.T) {
	router := newSecurityNameRouter(fakeNameResolver{})
	req := httptest.NewRequest(http.MethodGet, "/api/securities/resolve-name", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestSecurityNameResolveUpstreamError(t *testing.T) {
	router := newSecurityNameRouter(fakeNameResolver{err: errors.New("boom")})
	req := httptest.NewRequest(http.MethodGet, "/api/securities/resolve-name?code=600519", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", rec.Code)
	}
}
