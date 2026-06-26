package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/application"
)

type fakeAccountAI struct {
	view       map[string]application.AIConfigView
	lastUserID string
	lastPatch  *application.AIConfigUpdate
}

func (f *fakeAccountAI) AIConfigViewFor(_ context.Context, userID string) (application.AIConfigView, error) {
	return f.view[userID], nil
}
func (f *fakeAccountAI) UpdateAIConfig(_ context.Context, userID string, patch application.AIConfigUpdate) error {
	f.lastUserID = userID
	f.lastPatch = &patch
	return nil
}

func newAccountAIRouter(t *testing.T, role string, ai AccountAIUseCase) http.Handler {
	t.Helper()
	auth := newTestAuth("u-"+role, role)
	return authInject(NewRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		Auth:             auth,
		AuthHandler:      NewAuthHandler(auth),
		Accounts:         &fakeAccounts{},
		AccountHandler:   NewAccountHandler(&fakeAccounts{}),
		AccountAIHandler: NewAccountAIHandler(ai),
		AllowedOrigins:   []string{"*"},
	}))
}

func TestAccountAIConfigRoundTrip(t *testing.T) {
	ai := &fakeAccountAI{view: map[string]application.AIConfigView{
		"u2": {Provider: "openai_compatible", ModelName: "gpt-4o", APIKeySet: true},
	}}
	r := newAccountAIRouter(t, "admin", ai)

	// PUT
	body, _ := json.Marshal(map[string]any{"provider": "openai_compatible", "api_key": "sk", "model_name": "gpt-4o"})
	req := httptest.NewRequest(http.MethodPut, "/api/accounts/u2/ai-config", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("PUT status=%d body=%s", rec.Code, rec.Body.String())
	}
	if ai.lastUserID != "u2" || ai.lastPatch == nil || ai.lastPatch.APIKey == nil || *ai.lastPatch.APIKey != "sk" {
		t.Fatalf("update not forwarded: userID=%q patch=%+v", ai.lastUserID, ai.lastPatch)
	}

	// GET (masked)
	req = httptest.NewRequest(http.MethodGet, "/api/accounts/u2/ai-config", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status=%d body=%s", rec.Code, rec.Body.String())
	}
	var view application.AIConfigView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.APIKey != "" || !view.APIKeySet || view.ModelName != "gpt-4o" {
		t.Fatalf("unexpected view: %+v", view)
	}
}

func TestAccountAIConfigRequiresAdmin(t *testing.T) {
	r := newAccountAIRouter(t, "user", &fakeAccountAI{})
	req := httptest.NewRequest(http.MethodGet, "/api/accounts/u2/ai-config", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin, got %d", rec.Code)
	}
}
