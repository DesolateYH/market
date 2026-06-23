package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/domain"
)

// 内存假 AuthUseCase
type fakeAuth struct {
	registered map[string]string // username -> token
	tokens     map[string]domain.User
}

func newFakeAuth() *fakeAuth {
	return &fakeAuth{registered: map[string]string{}, tokens: map[string]domain.User{}}
}
func (f *fakeAuth) Register(_ context.Context, username, password string) (domain.User, string, error) {
	if err := domain.ValidateUsername(username); err != nil {
		return domain.User{}, "", err
	}
	if err := domain.ValidatePassword(password); err != nil {
		return domain.User{}, "", err
	}
	if _, ok := f.registered[username]; ok {
		return domain.User{}, "", domain.ErrUsernameTaken
	}
	u := domain.User{ID: "id-" + username, Username: username, Role: domain.RoleUser}
	token := "tok-" + username
	f.registered[username] = token
	f.tokens[token] = u
	return u, token, nil
}
func (f *fakeAuth) Login(_ context.Context, username, password string) (domain.User, string, error) {
	tok, ok := f.registered[username]
	if !ok {
		return domain.User{}, "", domain.ErrInvalidCredentials
	}
	return f.tokens[tok], tok, nil
}
func (f *fakeAuth) Authenticate(_ context.Context, token string) (domain.User, error) {
	u, ok := f.tokens[token]
	if !ok {
		return domain.User{}, domain.ErrSessionNotFound
	}
	return u, nil
}
func (f *fakeAuth) Logout(_ context.Context, token string) error {
	delete(f.tokens, token)
	return nil
}
func (f *fakeAuth) ChangePassword(_ context.Context, _, _, _ string) error { return nil }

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

func TestAuthRegisterAndLogin(t *testing.T) {
	r := newRouterWithAuth(t, newFakeAuth())

	rec := postJSON(t, r, "/api/auth/register", "", map[string]string{"username": "alice", "password": "password123"})
	if rec.Code != http.StatusOK {
		t.Fatalf("register status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Token string `json:"token"`
		User  struct {
			Username string `json:"username"`
			Role     string `json:"role"`
		} `json:"user"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Token == "" || resp.User.Username != "alice" || resp.User.Role != "user" {
		t.Fatalf("unexpected register response: %s", rec.Body.String())
	}

	rec = postJSON(t, r, "/api/auth/login", "", map[string]string{"username": "alice", "password": "password123"})
	if rec.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAuthRegisterDuplicateReturns409(t *testing.T) {
	r := newRouterWithAuth(t, newFakeAuth())
	_ = postJSON(t, r, "/api/auth/register", "", map[string]string{"username": "alice", "password": "password123"})
	rec := postJSON(t, r, "/api/auth/register", "", map[string]string{"username": "alice", "password": "password123"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate, got %d", rec.Code)
	}
}

func TestAuthLoginBadCredentialsReturns401(t *testing.T) {
	r := newRouterWithAuth(t, newFakeAuth())
	rec := postJSON(t, r, "/api/auth/login", "", map[string]string{"username": "ghost", "password": "password123"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestProtectedRouteRequiresToken(t *testing.T) {
	r := newRouterWithAuth(t, newFakeAuth())

	// 无 token -> 401
	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// 注册拿 token，再访问 /me -> 200
	reg := postJSON(t, r, "/api/auth/register", "", map[string]string{"username": "alice", "password": "password123"})
	var resp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(reg.Body.Bytes(), &resp)

	req = httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+resp.Token)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with token, got %d body=%s", rec.Code, rec.Body.String())
	}
}
