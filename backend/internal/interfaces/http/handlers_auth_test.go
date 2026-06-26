package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

// 内存假 AuthUseCase：口令 -> 账号。
type fakeAuth struct {
	byPassphrase map[string]domain.User
	tokens       map[string]domain.User
	lastMeta     application.LoginContext
}

func newFakeAuth() *fakeAuth {
	f := &fakeAuth{byPassphrase: map[string]domain.User{}, tokens: map[string]domain.User{}}
	f.byPassphrase["admin12345"] = domain.User{ID: "a1", Name: "管理员", Role: domain.RoleAdmin}
	return f
}
func (f *fakeAuth) Login(_ context.Context, passphrase string, meta application.LoginContext) (domain.User, string, error) {
	f.lastMeta = meta
	u, ok := f.byPassphrase[passphrase]
	if !ok {
		return domain.User{}, "", domain.ErrInvalidCredentials
	}
	token := "tok-" + u.ID
	f.tokens[token] = u
	return u, token, nil
}
func (f *fakeAuth) Authenticate(_ context.Context, token string) (domain.User, error) {
	u, ok := f.tokens[token]
	if !ok {
		return domain.User{}, domain.ErrSessionNotFound
	}
	return u, nil
}
func (f *fakeAuth) Logout(_ context.Context, token string, meta application.LoginContext) error {
	f.lastMeta = meta
	delete(f.tokens, token)
	return nil
}
func (f *fakeAuth) ChangePassphrase(_ context.Context, _, _, _ string) error { return nil }

func newRouterWithAuth(t *testing.T, auth AuthUseCase) http.Handler {
	t.Helper()
	return NewRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		Auth:             auth,
		AuthHandler:      NewAuthHandler(auth),
		AllowedOrigins:   []string{"*"},
	})
}

func postJSON(t *testing.T, r http.Handler, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestAuthLoginByPassphrase(t *testing.T) {
	r := newRouterWithAuth(t, newFakeAuth())
	rec := postJSON(t, r, "/api/auth/login", "", map[string]string{"passphrase": "admin12345"})
	if rec.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Token   string `json:"token"`
		Account struct {
			Name string `json:"name"`
			Role string `json:"role"`
		} `json:"account"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Token == "" || resp.Account.Name != "管理员" || resp.Account.Role != "admin" {
		t.Fatalf("unexpected login response: %s", rec.Body.String())
	}
}

func TestAuthLoginCapturesForwardedIP(t *testing.T) {
	auth := newFakeAuth()
	r := newRouterWithAuth(t, auth)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"passphrase":"admin12345"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", "9.9.9.9, 10.0.0.1")
	req.Header.Set("User-Agent", "test-agent")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", rec.Code, rec.Body.String())
	}
	if auth.lastMeta.IP != "9.9.9.9" {
		t.Fatalf("captured IP = %q, want 9.9.9.9", auth.lastMeta.IP)
	}
	if auth.lastMeta.UserAgent != "test-agent" {
		t.Fatalf("captured UA = %q, want test-agent", auth.lastMeta.UserAgent)
	}
}

func TestAuthLoginBadPassphraseReturns401(t *testing.T) {
	r := newRouterWithAuth(t, newFakeAuth())
	rec := postJSON(t, r, "/api/auth/login", "", map[string]string{"passphrase": "wrong-one"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestProtectedRouteRequiresToken(t *testing.T) {
	r := newRouterWithAuth(t, newFakeAuth())

	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	login := postJSON(t, r, "/api/auth/login", "", map[string]string{"passphrase": "admin12345"})
	var resp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(login.Body.Bytes(), &resp)

	req = httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+resp.Token)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with token, got %d body=%s", rec.Code, rec.Body.String())
	}
}
