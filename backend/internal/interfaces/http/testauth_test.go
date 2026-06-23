package httpapi

import (
	"context"
	"net/http"

	"market-backend/internal/domain"
)

// newTestRouter builds a router with a default admin auth (if none supplied) and
// wraps it so every request without an Authorization header gets a valid token.
// This keeps existing handler tests working now that all business routes require auth.
func newTestRouter(args RouterArgs) http.Handler {
	if args.Auth == nil {
		auth := newTestAuth("u-test", "admin")
		args.Auth = auth
		args.AuthHandler = NewAuthHandler(auth)
	}
	return authInject(NewRouter(args))
}

func authInject(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			r.Header.Set("Authorization", "Bearer "+testToken)
		}
		h.ServeHTTP(w, r)
	})
}

// testAuth 是 handler 测试用的最小 AuthUseCase：固定 token "test-token" 映射到给定用户。
type testAuth struct {
	user domain.User
}

func newTestAuth(userID, role string) *testAuth {
	return &testAuth{user: domain.User{ID: userID, Username: userID, Role: domain.Role(role)}}
}

const testToken = "test-token"

func (a *testAuth) Register(_ context.Context, _, _ string) (domain.User, string, error) {
	return a.user, testToken, nil
}
func (a *testAuth) Login(_ context.Context, _, _ string) (domain.User, string, error) {
	return a.user, testToken, nil
}
func (a *testAuth) Authenticate(_ context.Context, token string) (domain.User, error) {
	if token != testToken {
		return domain.User{}, domain.ErrSessionNotFound
	}
	return a.user, nil
}
func (a *testAuth) Logout(_ context.Context, _ string) error               { return nil }
func (a *testAuth) ChangePassword(_ context.Context, _, _, _ string) error { return nil }
