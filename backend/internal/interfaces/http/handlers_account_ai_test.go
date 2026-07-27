package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"errors"
	"strings"

	"market-backend/internal/application"
	"market-backend/internal/domain"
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

type stubGenerator struct {
	reply  string
	err    error
	config domain.AIConfig
	calls  int
}

func (s *stubGenerator) GenerateText(_ context.Context, _, _ string, cfg domain.AIConfig) (string, error) {
	s.calls++
	s.config = cfg
	return s.reply, s.err
}

func newAccountAITestRouter(t *testing.T, ai AccountAIUseCase, settings SettingsUseCase, gen AIConfigTester) http.Handler {
	t.Helper()
	auth := newTestAuth("u-admin", "admin")
	return authInject(NewRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  settings,
		Auth:             auth,
		AuthHandler:      NewAuthHandler(auth),
		Accounts:         &fakeAccounts{},
		AccountHandler:   NewAccountHandler(&fakeAccounts{}),
		AccountAIHandler: NewAccountAIHandler(ai),
		AIConfigTester:   gen,
		AllowedOrigins:   []string{"*"},
	}))
}

func TestTestAccountAIConfigCallsTheModelWithTheStoredConfig(t *testing.T) {
	gen := &stubGenerator{reply: "pong"}
	settings := &fakeSettings{aiConfig: domain.AIConfig{
		Provider: domain.AIProviderOpenAICompatible, BaseURL: "https://api.x", APIKey: "sk-secret", ModelName: "gpt-4o-mini",
	}}
	r := newAccountAITestRouter(t, &fakeAccountAI{}, settings, gen)

	req := httptest.NewRequest(http.MethodPost, "/api/accounts/u2/ai-config/test", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if gen.calls != 1 || gen.config.ModelName != "gpt-4o-mini" {
		t.Fatalf("model not called with the stored config: calls=%d cfg=%+v", gen.calls, gen.config)
	}
	// The reply proves the round trip; the API key must never come back out.
	if body := rec.Body.String(); !strings.Contains(body, "pong") || strings.Contains(body, "sk-secret") {
		t.Fatalf("unexpected body: %s", body)
	}
}

func TestTestAccountAIConfigMapsUpstreamFailureTo502(t *testing.T) {
	gen := &stubGenerator{err: errors.New("401 invalid api key")}
	settings := &fakeSettings{aiConfig: domain.AIConfig{
		Provider: domain.AIProviderOpenAICompatible, BaseURL: "https://api.x", APIKey: "sk-secret", ModelName: "m",
	}}
	r := newAccountAITestRouter(t, &fakeAccountAI{}, settings, gen)

	req := httptest.NewRequest(http.MethodPost, "/api/accounts/u2/ai-config/test", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "401") {
		t.Fatalf("expected the upstream reason, got %s", rec.Body.String())
	}
}

func TestTestAccountAIConfigRejectsAnUnconfiguredAccount(t *testing.T) {
	gen := &stubGenerator{reply: "pong"}
	settings := &fakeSettings{aiConfig: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}}
	r := newAccountAITestRouter(t, &fakeAccountAI{}, settings, gen)

	req := httptest.NewRequest(http.MethodPost, "/api/accounts/u2/ai-config/test", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for an incomplete config, got %d body=%s", rec.Code, rec.Body.String())
	}
	if gen.calls != 0 {
		t.Fatal("expected no upstream call for an incomplete config")
	}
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
