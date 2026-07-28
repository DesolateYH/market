package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type fakeAccounts struct {
	created []application.CreateAccountInput
	deleted []string
	// absent marks ids that do NOT exist; the zero value means every id does.
	absent map[string]bool
}

func (f *fakeAccounts) Exists(_ context.Context, id string) (bool, error) {
	return !f.absent[id], nil
}

func (f *fakeAccounts) List(_ context.Context) ([]domain.User, error) {
	return []domain.User{{ID: "a1", Name: "管理员", Role: domain.RoleAdmin}}, nil
}
func (f *fakeAccounts) Create(_ context.Context, in application.CreateAccountInput) (domain.User, error) {
	f.created = append(f.created, in)
	return domain.User{ID: "new1", Name: in.Name, Role: in.Role.Normalized()}, nil
}
func (f *fakeAccounts) Update(_ context.Context, _ string, _ application.UpdateAccountInput) error {
	return nil
}
func (f *fakeAccounts) Delete(_ context.Context, id string) error {
	f.deleted = append(f.deleted, id)
	return nil
}

// admin 身份的 router（testAuth role=admin 默认放行 RequireAdmin）。
func newAccountRouter(t *testing.T, acc AccountUseCase) http.Handler {
	t.Helper()
	auth := newTestAuth("u-admin", "admin")
	return authInject(NewRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		Auth:             auth,
		AuthHandler:      NewAuthHandler(auth),
		Accounts:         acc,
		AccountHandler:   NewAccountHandler(acc),
		AllowedOrigins:   []string{"*"},
	}))
}

func TestAccountsCreateAndList(t *testing.T) {
	fa := &fakeAccounts{}
	r := newAccountRouter(t, fa)

	rec := postJSON(t, r, "/api/accounts", "", map[string]string{"name": "老王", "role": "user", "passphrase": "secret-1"})
	if rec.Code != http.StatusOK {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	if len(fa.created) != 1 || fa.created[0].Name != "老王" || fa.created[0].Role != domain.RoleUser {
		t.Fatalf("create not forwarded: %+v", fa.created)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/accounts", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status=%d", rec.Code)
	}
	var resp struct {
		Accounts []struct {
			Name string `json:"name"`
		} `json:"accounts"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if len(resp.Accounts) != 1 || resp.Accounts[0].Name != "管理员" {
		t.Fatalf("unexpected list: %s", rec.Body.String())
	}
}

func TestAccountsRequireAdmin(t *testing.T) {
	// 普通 user 身份访问 /api/accounts → 403
	auth := newTestAuth("u-user", "user")
	r := authInject(NewRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		Auth:             auth,
		AuthHandler:      NewAuthHandler(auth),
		Accounts:         &fakeAccounts{},
		AccountHandler:   NewAccountHandler(&fakeAccounts{}),
		AllowedOrigins:   []string{"*"},
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/accounts", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin, got %d", rec.Code)
	}
}
