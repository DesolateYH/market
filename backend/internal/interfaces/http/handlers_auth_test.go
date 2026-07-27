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
	changedFor   string
	changedOld   string
	changedNew   string
	changeErr    error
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
func (f *fakeAuth) ChangePassphrase(_ context.Context, userID, old, next string) error {
	f.changedFor, f.changedOld, f.changedNew = userID, old, next
	return f.changeErr
}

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
	req.RemoteAddr = "10.0.0.1:44000" // the reverse proxy, not the client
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

func TestLogoutInvalidatesTheToken(t *testing.T) {
	auth := newFakeAuth()
	r := newRouterWithAuth(t, auth)
	login := postJSON(t, r, "/api/auth/login", "", map[string]string{"passphrase": "admin12345"})
	var body authResponse
	if err := json.Unmarshal(login.Body.Bytes(), &body); err != nil {
		t.Fatalf("login body: %v", err)
	}

	rec := postJSON(t, r, "/api/auth/logout", body.Token, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout status=%d body=%s", rec.Code, rec.Body.String())
	}
	// The same token must no longer authenticate.
	me := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	me.Header.Set("Authorization", "Bearer "+body.Token)
	after := httptest.NewRecorder()
	r.ServeHTTP(after, me)
	if after.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", after.Code)
	}
}

func TestChangePassphraseForwardsTheCurrentUser(t *testing.T) {
	auth := newFakeAuth()
	r := newRouterWithAuth(t, auth)
	login := postJSON(t, r, "/api/auth/login", "", map[string]string{"passphrase": "admin12345"})
	var body authResponse
	_ = json.Unmarshal(login.Body.Bytes(), &body)

	rec := postJSON(t, r, "/api/auth/change-passphrase", body.Token, map[string]string{
		"old_passphrase": "admin12345", "new_passphrase": "new-secret-1",
	})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if auth.changedFor != "a1" || auth.changedOld != "admin12345" || auth.changedNew != "new-secret-1" {
		t.Fatalf("not forwarded: for=%q old=%q new=%q", auth.changedFor, auth.changedOld, auth.changedNew)
	}
}

func TestChangePassphraseWithAWrongOldOneIs401(t *testing.T) {
	auth := newFakeAuth()
	auth.changeErr = domain.ErrInvalidCredentials
	r := newRouterWithAuth(t, auth)
	login := postJSON(t, r, "/api/auth/login", "", map[string]string{"passphrase": "admin12345"})
	var body authResponse
	_ = json.Unmarshal(login.Body.Bytes(), &body)

	rec := postJSON(t, r, "/api/auth/change-passphrase", body.Token, map[string]string{
		"old_passphrase": "wrong", "new_passphrase": "new-secret-1",
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestChangePassphraseRejectsAWeakNewOne(t *testing.T) {
	auth := newFakeAuth()
	auth.changeErr = domain.ErrInvalidPassphrase
	r := newRouterWithAuth(t, auth)
	login := postJSON(t, r, "/api/auth/login", "", map[string]string{"passphrase": "admin12345"})
	var body authResponse
	_ = json.Unmarshal(login.Body.Bytes(), &body)

	rec := postJSON(t, r, "/api/auth/change-passphrase", body.Token, map[string]string{
		"old_passphrase": "admin12345", "new_passphrase": "123",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestChangePassphraseRequiresAuthentication(t *testing.T) {
	r := newRouterWithAuth(t, newFakeAuth())
	rec := postJSON(t, r, "/api/auth/change-passphrase", "", map[string]string{
		"old_passphrase": "x", "new_passphrase": "y",
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without a token, got %d", rec.Code)
	}
}

// nginx appends the peer address to whatever X-Forwarded-For the client sent,
// so the left of the list is attacker-controlled: only the right-most address
// outside the proxy network can be believed.
func TestAuthLoginIgnoresSpoofedForwardedPrefix(t *testing.T) {
	auth := newFakeAuth()
	r := newRouterWithAuth(t, auth)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"passphrase":"admin12345"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "172.18.0.5:44000" // the docker-network address of nginx
	req.Header.Set("X-Forwarded-For", "1.2.3.4, 203.0.113.9")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", rec.Code, rec.Body.String())
	}
	if auth.lastMeta.IP != "203.0.113.9" {
		t.Fatalf("captured IP = %q, want 203.0.113.9 (the spoofed prefix must be ignored)", auth.lastMeta.IP)
	}
}

func TestAuthLoginIgnoresForwardedHeaderFromAnUntrustedPeer(t *testing.T) {
	auth := newFakeAuth()
	r := newRouterWithAuth(t, auth)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"passphrase":"admin12345"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "203.0.113.77:44000" // straight to the API, no proxy in front
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", rec.Code, rec.Body.String())
	}
	if auth.lastMeta.IP != "203.0.113.77" {
		t.Fatalf("captured IP = %q, want 203.0.113.77 (the header must not be trusted)", auth.lastMeta.IP)
	}
}
