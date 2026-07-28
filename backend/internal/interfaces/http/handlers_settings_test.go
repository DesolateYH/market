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
	view               application.SettingsView
	aiConfig           domain.AIConfig
	lastSourceUpdate   *domain.SourceConfig
	lastOCRUpdate      *application.OCRConfigUpdate
	lastDigestAIUpdate *application.AIConfigUpdate
	lastSMTPUpdate     *application.SMTPConfigUpdate
	digestAIConfig     domain.AIConfig
}

func (f *fakeSettings) UpdateSMTPConfig(_ context.Context, patch application.SMTPConfigUpdate) error {
	f.lastSMTPUpdate = &patch
	return nil
}

func (f *fakeSettings) View(_ context.Context) (application.SettingsView, error) {
	return f.view, nil
}
func (f *fakeSettings) UpdateSourceConfig(_ context.Context, cfg domain.SourceConfig) error {
	f.lastSourceUpdate = &cfg
	return nil
}
func (f *fakeSettings) UpdateOCRConfig(_ context.Context, patch application.OCRConfigUpdate) error {
	f.lastOCRUpdate = &patch
	return nil
}
func (f *fakeSettings) UpdateDigestAIConfig(_ context.Context, patch application.AIConfigUpdate) error {
	f.lastDigestAIUpdate = &patch
	return nil
}
func (f *fakeSettings) GetDigestAIConfig(_ context.Context) (domain.AIConfig, error) {
	return f.digestAIConfig, nil
}
func (f *fakeSettings) GetAIConfig(_ context.Context, _ string) (domain.AIConfig, error) {
	return f.aiConfig, nil
}
func (f *fakeSettings) GetSourceConfig(_ context.Context) (domain.SourceConfig, error) {
	return f.view.SourceConfig, nil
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
		SourceConfig: domain.SourceConfig{MarketQuotesEnabled: true},
		OCRConfig:    application.OCRConfigView{Provider: "tencent_cloud", Region: "ap-guangzhou"},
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
	if !body.SourceConfig.MarketQuotesEnabled {
		t.Fatalf("unexpected body: %+v", body)
	}
	if body.OCRConfig.Region != "ap-guangzhou" {
		t.Fatalf("unexpected OCR view: %+v", body.OCRConfig)
	}
}

func TestPutSettingsUpdatesSourceAndOCR(t *testing.T) {
	fake := &fakeSettings{}
	r := newRouterWithSettings(t, fake)

	payload := map[string]any{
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
	if fake.lastSourceUpdate == nil || fake.lastSourceUpdate.MarketQuotesEnabled {
		t.Fatalf("unexpected source update: %+v", fake.lastSourceUpdate)
	}
	if fake.lastOCRUpdate == nil || fake.lastOCRUpdate.SecretID == nil || *fake.lastOCRUpdate.SecretID != "sid" {
		t.Fatalf("unexpected OCR update: %+v", fake.lastOCRUpdate)
	}
}

type erroringSettings struct {
	fakeSettings
	err error
}

func (e *erroringSettings) UpdateOCRConfig(_ context.Context, _ application.OCRConfigUpdate) error {
	return e.err
}

func TestPutSettingsMapsStorageErrorTo500(t *testing.T) {
	fake := &erroringSettings{err: errors.New("disk full")}
	r := newTestRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  fake,
		AllowedOrigins:   []string{"*"},
	})

	raw, _ := json.Marshal(map[string]any{"ocr_config": map[string]any{"region": "ap-shanghai"}})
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

type stubSMTPTester struct {
	err  error
	sent domain.Notification
}

func (s *stubSMTPTester) Send(_ context.Context, n domain.Notification) error {
	s.sent = n
	return s.err
}

func TestSendTestEmailUsesTheConfiguredChannel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tester := &stubSMTPTester{}
	h := SettingsHandler{smtp: tester}
	r := gin.New()
	r.POST("/settings/smtp/test", h.SendTestEmail)

	req := httptest.NewRequest(http.MethodPost, "/settings/smtp/test", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if tester.sent.Title == "" || tester.sent.BodyMD == "" {
		t.Fatalf("expected a test notification to be sent, got %+v", tester.sent)
	}
}

func TestSendTestEmailMapsFailureTo502(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := SettingsHandler{smtp: &stubSMTPTester{err: errors.New("535 authentication failed")}}
	r := gin.New()
	r.POST("/settings/smtp/test", h.SendTestEmail)

	req := httptest.NewRequest(http.MethodPost, "/settings/smtp/test", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", w.Code)
	}
	// The admin needs the upstream reason to fix the config.
	if !strings.Contains(w.Body.String(), "535") {
		t.Fatalf("expected the upstream error in the body, got %s", w.Body.String())
	}
}

func TestSendTestEmailWithoutAChannelIs503(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := SettingsHandler{}
	r := gin.New()
	r.POST("/settings/smtp/test", h.SendTestEmail)

	req := httptest.NewRequest(http.MethodPost, "/settings/smtp/test", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}
}

func TestTestDigestAIProbesTheGlobalConfig(t *testing.T) {
	gin.SetMode(gin.TestMode)
	gen := &stubGenerator{reply: "pong"}
	fake := &fakeSettings{digestAIConfig: domain.AIConfig{
		Provider: domain.AIProviderOpenAICompatible, BaseURL: "https://api.x", APIKey: "sk-secret", ModelName: "gpt-4o-mini",
	}}
	h := SettingsHandler{useCase: fake, aiTester: gen}
	r := gin.New()
	r.POST("/settings/digest-ai/test", h.TestDigestAI)

	req := httptest.NewRequest(http.MethodPost, "/settings/digest-ai/test", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if gen.config.ModelName != "gpt-4o-mini" {
		t.Fatalf("probed the wrong config: %+v", gen.config)
	}
	if strings.Contains(w.Body.String(), "sk-secret") {
		t.Fatalf("api key leaked: %s", w.Body.String())
	}
}

func TestTestDigestAIRejectsAnUnconfiguredGlobalAI(t *testing.T) {
	gin.SetMode(gin.TestMode)
	gen := &stubGenerator{reply: "pong"}
	h := SettingsHandler{useCase: &fakeSettings{}, aiTester: gen}
	r := gin.New()
	r.POST("/settings/digest-ai/test", h.TestDigestAI)

	req := httptest.NewRequest(http.MethodPost, "/settings/digest-ai/test", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", w.Code, w.Body.String())
	}
	if gen.calls != 0 {
		t.Fatal("expected no upstream call for an unconfigured global AI")
	}
}

func TestMyAIModelReturnsLabelForRegularUser(t *testing.T) {
	fake := &fakeSettings{aiConfig: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, ModelName: "gpt-4o-mini"}}
	auth := newTestAuth("u-user", "user")
	r := authInject(NewRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  fake,
		Auth:             auth,
		AuthHandler:      NewAuthHandler(auth),
		AllowedOrigins:   []string{"*"},
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/me/ai-model", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp myAIModelResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Provider != "openai_compatible" || resp.ModelLabel != "gpt-4o-mini" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

// The SMTP card posts smtp_config to PUT /api/settings and the handler's
// request struct had no such field, so the config was decoded away and the UI
// reported 已保存 over nothing. Everything that mails — alert rules with the
// 邮件 channel, scheduled reports — could therefore never be configured.
func TestPutSettingsStoresTheSMTPConfig(t *testing.T) {
	fake := &fakeSettings{}
	r := newRouterWithSettings(t, fake)

	body, _ := json.Marshal(map[string]any{
		"smtp_config": map[string]any{
			"enabled":  true,
			"host":     "smtp.example.com",
			"port":     465,
			"username": "me@example.com",
			"password": "secret",
			"from":     "me@example.com",
			"to":       "me@example.com",
		},
	})
	req := httptest.NewRequest(http.MethodPut, "/api/settings", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if fake.lastSMTPUpdate == nil {
		t.Fatal("the SMTP config never reached the use case")
	}
	got := *fake.lastSMTPUpdate
	if got.Host == nil || *got.Host != "smtp.example.com" {
		t.Fatalf("host = %v", got.Host)
	}
	if got.Port == nil || *got.Port != 465 {
		t.Fatalf("port = %v", got.Port)
	}
	if got.Enabled == nil || !*got.Enabled {
		t.Fatalf("enabled = %v", got.Enabled)
	}
	if got.To == nil || *got.To != "me@example.com" {
		t.Fatalf("to = %v", got.To)
	}
}

// A patch must stay a patch: sending only the source config must not blank the
// SMTP settings.
func TestPutSettingsLeavesSMTPAloneWhenNotSent(t *testing.T) {
	fake := &fakeSettings{}
	r := newRouterWithSettings(t, fake)

	body, _ := json.Marshal(map[string]any{"source_config": map[string]any{"sources": []any{}}})
	req := httptest.NewRequest(http.MethodPut, "/api/settings", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if fake.lastSMTPUpdate != nil {
		t.Fatalf("SMTP was touched by a request that did not mention it: %+v", fake.lastSMTPUpdate)
	}
}
