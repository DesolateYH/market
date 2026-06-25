package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type fakeSettings struct {
	view             application.SettingsView
	lastAIUpdate     *application.AIConfigUpdate
	lastSourceUpdate *domain.SourceConfig
	lastOCRUpdate    *application.OCRConfigUpdate
}

func (f *fakeSettings) View(_ context.Context) (application.SettingsView, error) {
	return f.view, nil
}
func (f *fakeSettings) UpdateAIConfig(_ context.Context, patch application.AIConfigUpdate) error {
	f.lastAIUpdate = &patch
	return nil
}
func (f *fakeSettings) UpdateSourceConfig(_ context.Context, cfg domain.SourceConfig) error {
	f.lastSourceUpdate = &cfg
	return nil
}
func (f *fakeSettings) UpdateOCRConfig(_ context.Context, patch application.OCRConfigUpdate) error {
	f.lastOCRUpdate = &patch
	return nil
}
func (f *fakeSettings) GetAIConfig(_ context.Context) (domain.AIConfig, error) {
	return domain.AIConfig{}, nil
}

func newRouterWithSettings(t *testing.T, fake *fakeSettings) http.Handler {
	t.Helper()
	return newTestRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  fake,
		AllowedOrigins:   []string{"*"},
	})
}

type settingsTestPortfolioUseCase struct{}

func (settingsTestPortfolioUseCase) GetQuote(context.Context, string, string) (domain.AssetQuote, error) {
	return domain.AssetQuote{}, nil
}
func (settingsTestPortfolioUseCase) AnalyzePortfolio(context.Context, application.AnalyzePortfolioCommand) (domain.PortfolioAnalysis, error) {
	return domain.PortfolioAnalysis{}, nil
}

func TestGetSettingsReturnsView(t *testing.T) {
	fake := &fakeSettings{view: application.SettingsView{
		AIConfig:     application.AIConfigView{BaseURL: "https://api.openai.com/v1", ModelName: "gpt-4o-mini", APIKeySet: true},
		SourceConfig: domain.SourceConfig{MarketQuotesEnabled: true},
	}}
	r := newRouterWithSettings(t, fake)

	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body application.SettingsView
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v body=%s", err, rec.Body.String())
	}
	if body.AIConfig.BaseURL != "https://api.openai.com/v1" {
		t.Fatalf("unexpected body: %+v", body)
	}
	if body.AIConfig.APIKey != "" {
		t.Fatalf("expected masked api_key, got %q", body.AIConfig.APIKey)
	}
	if !body.AIConfig.APIKeySet {
		t.Fatal("expected api_key_set=true")
	}
}

func TestPutSettingsUpdatesAIAndSource(t *testing.T) {
	fake := &fakeSettings{}
	r := newRouterWithSettings(t, fake)

	payload := map[string]any{
		"ai_config": map[string]any{
			"base_url":   "https://api.example.com/v1",
			"api_key":    "new-secret",
			"model_name": "gpt-4o-mini",
		},
		"source_config": map[string]any{
			"market_quotes_enabled": false,
			"information_sources":   []any{},
		},
		"ocr_config": map[string]any{
			"provider":   "tencent_cloud",
			"secret_id":  "sid",
			"secret_key": "skey",
			"region":     "ap-guangzhou",
		},
	}
	raw, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPut, "/api/settings", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if fake.lastAIUpdate == nil || fake.lastAIUpdate.APIKey == nil || *fake.lastAIUpdate.APIKey != "new-secret" {
		t.Fatalf("unexpected AI update: %+v", fake.lastAIUpdate)
	}
	if fake.lastSourceUpdate == nil || fake.lastSourceUpdate.MarketQuotesEnabled {
		t.Fatalf("unexpected source update: %+v", fake.lastSourceUpdate)
	}
	if fake.lastOCRUpdate == nil || fake.lastOCRUpdate.SecretID == nil || *fake.lastOCRUpdate.SecretID != "sid" {
		t.Fatalf("unexpected OCR update: %+v", fake.lastOCRUpdate)
	}
}

func TestPutSettingsUpdatesACPConfig(t *testing.T) {
	fake := &fakeSettings{}
	r := newRouterWithSettings(t, fake)

	payload := map[string]any{
		"ai_config": map[string]any{
			"provider": "acp",
			"acp_config": map[string]any{
				"agent":           "claude_code_cli",
				"timeout_seconds": 75,
				"auto_approve":    false,
			},
		},
	}
	raw, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPut, "/api/settings", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if fake.lastAIUpdate == nil || fake.lastAIUpdate.Provider == nil || *fake.lastAIUpdate.Provider != "acp" {
		t.Fatalf("unexpected AI update: %+v", fake.lastAIUpdate)
	}
	if fake.lastAIUpdate.ACPConfig == nil || fake.lastAIUpdate.ACPConfig.Agent == nil || *fake.lastAIUpdate.ACPConfig.Agent != "claude_code_cli" {
		t.Fatalf("unexpected ACP update: %+v", fake.lastAIUpdate.ACPConfig)
	}
}

type erroringSettings struct {
	fakeSettings
	err error
}

func (e *erroringSettings) UpdateAIConfig(_ context.Context, _ application.AIConfigUpdate) error {
	return e.err
}

func TestPutSettingsMapsStorageErrorTo500(t *testing.T) {
	fake := &erroringSettings{err: errors.New("disk full")}
	r := newTestRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  fake,
		AllowedOrigins:   []string{"*"},
	})

	raw, _ := json.Marshal(map[string]any{"ai_config": map[string]any{"base_url": "https://x"}})
	req := httptest.NewRequest(http.MethodPut, "/api/settings", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 for storage error, got %d body=%s", rec.Code, rec.Body.String())
	}
}

type stubProber struct {
	opts []domain.ACPProbedOption
	err  error
}

func (s stubProber) ProbeOptions(ctx context.Context, config domain.AIConfig) ([]domain.ACPProbedOption, error) {
	return s.opts, s.err
}

func TestProbeACPReturnsFilteredOptions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := SettingsHandler{prober: stubProber{opts: []domain.ACPProbedOption{
		{ID: "model", Category: "model", Name: "Model", CurrentValue: "gpt-5", Values: []domain.ACPProbedValue{{ID: "gpt-5", Name: "GPT-5"}}},
		{ID: "reasoning", Category: "thought_level", Name: "Reasoning"},
		{ID: "approval", Category: "mode", Name: "Approval"},
	}}}
	r := gin.New()
	r.POST("/settings/acp/probe", h.ProbeACP)

	req := httptest.NewRequest(http.MethodPost, "/settings/acp/probe", strings.NewReader(`{"agent":"codex_cli"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	var resp struct {
		Options []domain.ACPProbedOption `json:"options"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Options) != 2 {
		t.Fatalf("expected 2 filtered options (model+thought_level), got %d", len(resp.Options))
	}
}

func TestProbeACPMapsProberErrorTo502(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := SettingsHandler{prober: stubProber{err: errors.New("npx not found")}}
	r := gin.New()
	r.POST("/settings/acp/probe", h.ProbeACP)

	req := httptest.NewRequest(http.MethodPost, "/settings/acp/probe", strings.NewReader(`{"agent":"codex_cli"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", w.Code)
	}
}
