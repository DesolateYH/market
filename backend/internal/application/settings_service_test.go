package application

import (
	"context"
	"encoding/json"
	"testing"

	"market-backend/internal/domain"
)

type fakeSettingsRepo struct {
	store map[string]json.RawMessage
}

func newFakeRepo() *fakeSettingsRepo { return &fakeSettingsRepo{store: map[string]json.RawMessage{}} }

func (f *fakeSettingsRepo) Get(_ context.Context, key string) (json.RawMessage, bool, error) {
	v, ok := f.store[key]
	return v, ok, nil
}
func (f *fakeSettingsRepo) Set(_ context.Context, key string, v json.RawMessage) error {
	f.store[key] = v
	return nil
}
func (f *fakeSettingsRepo) GetAll(_ context.Context) (map[string]json.RawMessage, error) {
	out := make(map[string]json.RawMessage, len(f.store))
	for k, v := range f.store {
		out[k] = v
	}
	return out, nil
}

func TestSettingsService_ViewReturnsDefaultsWhenEmpty(t *testing.T) {
	svc := NewSettingsService(newFakeRepo())
	view, err := svc.View(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if view.AIConfig.BaseURL == "" {
		t.Fatal("expected default base_url")
	}
	if view.AIConfig.APIKeySet {
		t.Fatal("expected api_key not set when unconfigured")
	}
	if !view.SourceConfig.MarketQuotesEnabled {
		t.Fatal("expected market_quotes_enabled=true by default")
	}
	if view.OCRConfig.Provider != string(domain.OCRProviderTencentCloud) {
		t.Fatalf("expected default OCR provider tencent_cloud, got %+v", view.OCRConfig)
	}
	if view.OCRConfig.Region != "ap-guangzhou" {
		t.Fatalf("expected default OCR region ap-guangzhou, got %+v", view.OCRConfig)
	}
	if view.OCRConfig.SecretIDSet || view.OCRConfig.SecretKeySet {
		t.Fatalf("expected OCR secrets unset by default, got %+v", view.OCRConfig)
	}
}

func TestSettingsService_UpdateAIConfigPersistsAndMasksOnRead(t *testing.T) {
	repo := newFakeRepo()
	svc := NewSettingsService(repo)
	ctx := context.Background()

	err := svc.UpdateAIConfig(ctx, AIConfigUpdate{
		BaseURL:      strPtr("https://api.example.com/v1"),
		APIKey:       strPtr("secret-key"),
		ModelName:    strPtr("gpt-4o-mini"),
		TushareToken: strPtr("ts-token"),
	})
	if err != nil {
		t.Fatalf("UpdateAIConfig: %v", err)
	}

	cfg, err := svc.GetAIConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.APIKey != "secret-key" || cfg.TushareToken != "ts-token" {
		t.Fatalf("expected raw secrets in GetAIConfig, got %+v", cfg)
	}

	view, _ := svc.View(ctx)
	if view.AIConfig.APIKey != "" || view.AIConfig.TushareToken != "" {
		t.Fatalf("expected masked secrets in View, got %+v", view.AIConfig)
	}
	if !view.AIConfig.APIKeySet || !view.AIConfig.TushareTokenSet {
		t.Fatalf("expected *Set flags true, got %+v", view.AIConfig)
	}
	if view.AIConfig.BaseURL != "https://api.example.com/v1" {
		t.Fatalf("non-secret should be visible, got %q", view.AIConfig.BaseURL)
	}
}

func TestSettingsService_UpdateOCRConfigPersistsAndMasksSecrets(t *testing.T) {
	svc := NewSettingsService(newFakeRepo())
	ctx := context.Background()

	if err := svc.UpdateOCRConfig(ctx, OCRConfigUpdate{
		Provider:  strPtr(string(domain.OCRProviderTencentCloud)),
		SecretID:  strPtr("secret-id"),
		SecretKey: strPtr("secret-key"),
		Region:    strPtr("ap-shanghai"),
	}); err != nil {
		t.Fatalf("UpdateOCRConfig: %v", err)
	}

	cfg, err := svc.GetOCRConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SecretID != "secret-id" || cfg.SecretKey != "secret-key" || cfg.Region != "ap-shanghai" {
		t.Fatalf("raw OCR config not stored: %+v", cfg)
	}

	if err := svc.UpdateOCRConfig(ctx, OCRConfigUpdate{SecretID: strPtr(""), SecretKey: strPtr("")}); err != nil {
		t.Fatal(err)
	}
	cfg, _ = svc.GetOCRConfig(ctx)
	if cfg.SecretID != "secret-id" || cfg.SecretKey != "secret-key" {
		t.Fatalf("expected empty secret update to preserve values, got %+v", cfg)
	}

	view, err := svc.View(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if view.OCRConfig.SecretID != "" || view.OCRConfig.SecretKey != "" {
		t.Fatalf("expected masked OCR secrets, got %+v", view.OCRConfig)
	}
	if !view.OCRConfig.SecretIDSet || !view.OCRConfig.SecretKeySet {
		t.Fatalf("expected OCR secret flags true, got %+v", view.OCRConfig)
	}
	if view.OCRConfig.Region != "ap-shanghai" {
		t.Fatalf("expected region visible, got %+v", view.OCRConfig)
	}
}

func TestSettingsService_PartialUpdatePreservesUnsetSecrets(t *testing.T) {
	repo := newFakeRepo()
	svc := NewSettingsService(repo)
	ctx := context.Background()

	_ = svc.UpdateAIConfig(ctx, AIConfigUpdate{
		BaseURL: strPtr("https://api.example.com/v1"),
		APIKey:  strPtr("original-key"),
	})

	err := svc.UpdateAIConfig(ctx, AIConfigUpdate{
		ModelName: strPtr("gpt-4o-mini"),
	})
	if err != nil {
		t.Fatalf("partial update: %v", err)
	}

	cfg, _ := svc.GetAIConfig(ctx)
	if cfg.APIKey != "original-key" {
		t.Fatalf("expected api_key preserved, got %q", cfg.APIKey)
	}
	if cfg.ModelName != "gpt-4o-mini" {
		t.Fatalf("expected model_name updated, got %q", cfg.ModelName)
	}
}

func TestSettingsService_UpdateSourceConfigReplaces(t *testing.T) {
	repo := newFakeRepo()
	svc := NewSettingsService(repo)
	ctx := context.Background()

	err := svc.UpdateSourceConfig(ctx, domain.SourceConfig{
		MarketQuotesEnabled: false,
		InformationSources: []domain.InformationSource{
			{ID: "x", Name: "x", Type: domain.InformationSourceTypeWebURL, Enabled: true, URL: "https://example.com", Priority: 1, MaxItems: 1, TimeoutSeconds: 5},
		},
	})
	if err != nil {
		t.Fatalf("UpdateSourceConfig: %v", err)
	}
	cfg, err := svc.GetSourceConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MarketQuotesEnabled {
		t.Fatal("expected market_quotes_enabled=false")
	}
	if len(cfg.InformationSources) != 1 || cfg.InformationSources[0].ID != "x" {
		t.Fatalf("expected single source ID=x, got %+v", cfg.InformationSources)
	}
}

func strPtr(s string) *string { return &s }

func TestSettingsService_SMTPConfigPartialUpdateAndMask(t *testing.T) {
	svc := NewSettingsService(newFakeRepo())
	ctx := context.Background()

	if err := svc.UpdateSMTPConfig(ctx, SMTPConfigUpdate{
		Host: strPtr("smtp.example.com"), Port: intPtr(465),
		Username: strPtr("u"), Password: strPtr("secret"),
		From: strPtr("a@x.com"), To: strPtr("me@x.com"), Enabled: boolPtr(true),
	}); err != nil {
		t.Fatalf("UpdateSMTPConfig: %v", err)
	}

	cfg, _ := svc.GetSMTPConfig(ctx)
	if cfg.Password != "secret" || cfg.Host != "smtp.example.com" || cfg.Port != 465 {
		t.Fatalf("raw smtp not stored: %+v", cfg)
	}

	// partial update keeps password when empty
	if err := svc.UpdateSMTPConfig(ctx, SMTPConfigUpdate{Password: strPtr("")}); err != nil {
		t.Fatal(err)
	}
	cfg, _ = svc.GetSMTPConfig(ctx)
	if cfg.Password != "secret" {
		t.Fatalf("expected password preserved, got %q", cfg.Password)
	}

	view, _ := svc.View(ctx)
	if view.SMTPConfig.Password != "" || !view.SMTPConfig.PasswordSet {
		t.Fatalf("expected masked password with PasswordSet=true, got %+v", view.SMTPConfig)
	}
	if view.SMTPConfig.Host != "smtp.example.com" || view.SMTPConfig.To != "me@x.com" {
		t.Fatalf("expected non-secret smtp fields visible, got %+v", view.SMTPConfig)
	}
}

func intPtr(i int) *int    { return &i }
func boolPtr(b bool) *bool { return &b }

func TestSettingsService_UpdateAIConfigPersistsACPConfigAndMasksSecrets(t *testing.T) {
	svc := NewSettingsService(newFakeRepo())
	ctx := context.Background()

	err := svc.UpdateAIConfig(ctx, AIConfigUpdate{
		Provider: strPtr(string(domain.AIProviderACP)),
		ACPConfig: &ACPConfigUpdate{
			Agent:          strPtr(string(domain.AIACPAgentCodex)),
			TimeoutSeconds: intPtr(90),
			AutoApprove:    boolPtr(false),
		},
	})
	if err != nil {
		t.Fatalf("UpdateAIConfig: %v", err)
	}

	cfg, err := svc.GetAIConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Provider != domain.AIProviderACP || cfg.ACPConfig.Agent != domain.AIACPAgentCodex {
		t.Fatalf("unexpected raw config: %+v", cfg)
	}
	if cfg.ACPConfig.TimeoutSeconds != 90 {
		t.Fatalf("expected timeout 90, got %d", cfg.ACPConfig.TimeoutSeconds)
	}

	view, err := svc.View(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if view.AIConfig.Provider != string(domain.AIProviderACP) {
		t.Fatalf("unexpected view provider: %+v", view.AIConfig)
	}
	if view.AIConfig.ACPConfig.Agent != string(domain.AIACPAgentCodex) {
		t.Fatalf("unexpected view acp config: %+v", view.AIConfig.ACPConfig)
	}
}

func TestSettingsService_ACPConfigPersistsModelAndThoughtLevel(t *testing.T) {
	svc := NewSettingsService(newFakeRepo())
	ctx := context.Background()

	agent := string(domain.AIACPAgentCodex)
	model := "gpt-5-codex"
	thought := "high"
	if err := svc.UpdateAIConfig(ctx, AIConfigUpdate{
		Provider: strPtr(string(domain.AIProviderACP)),
		ACPConfig: &ACPConfigUpdate{
			Agent:        &agent,
			Model:        &model,
			ThoughtLevel: &thought,
		},
	}); err != nil {
		t.Fatalf("update: %v", err)
	}

	view, err := svc.View(ctx)
	if err != nil {
		t.Fatalf("view: %v", err)
	}
	if view.AIConfig.ACPConfig.Model != "gpt-5-codex" {
		t.Fatalf("model not persisted: %q", view.AIConfig.ACPConfig.Model)
	}
	if view.AIConfig.ACPConfig.ThoughtLevel != "high" {
		t.Fatalf("thought_level not persisted: %q", view.AIConfig.ACPConfig.ThoughtLevel)
	}
}

func TestSettingsService_ACPPartialUpdatePreservesCustomArgs(t *testing.T) {
	svc := NewSettingsService(newFakeRepo())
	ctx := context.Background()

	err := svc.UpdateAIConfig(ctx, AIConfigUpdate{
		Provider: strPtr(string(domain.AIProviderACP)),
		ACPConfig: &ACPConfigUpdate{
			Agent:   strPtr(string(domain.AIACPAgentCustom)),
			Command: strPtr("my-acp-agent"),
			Args:    &[]string{"--model", "x"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	err = svc.UpdateAIConfig(ctx, AIConfigUpdate{
		ACPConfig: &ACPConfigUpdate{TimeoutSeconds: intPtr(30)},
	})
	if err != nil {
		t.Fatal(err)
	}

	cfg, _ := svc.GetAIConfig(ctx)
	if cfg.ACPConfig.Command != "my-acp-agent" {
		t.Fatalf("expected command preserved, got %+v", cfg.ACPConfig)
	}
	if len(cfg.ACPConfig.Args) != 2 || cfg.ACPConfig.Args[1] != "x" {
		t.Fatalf("expected args preserved, got %+v", cfg.ACPConfig.Args)
	}
	if cfg.ACPConfig.TimeoutSeconds != 30 {
		t.Fatalf("expected timeout updated, got %d", cfg.ACPConfig.TimeoutSeconds)
	}
}
