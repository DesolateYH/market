package application

import (
	"context"
	"encoding/json"
	"fmt"

	"market-backend/internal/domain"
)

const (
	settingKeySourceConfig   = "source_config"
	settingKeySMTPConfig     = "smtp_config"
	settingKeyOCRConfig      = "ocr_config"
	settingKeyDigestAIConfig = "digest_ai_config"
)

type SettingsRepository interface {
	Get(ctx context.Context, key string) (json.RawMessage, bool, error)
	Set(ctx context.Context, key string, value json.RawMessage) error
	GetAll(ctx context.Context) (map[string]json.RawMessage, error)
}

// UserAIConfigRepository stores each user's AI config as opaque JSON.
type UserAIConfigRepository interface {
	Get(ctx context.Context, userID string) (json.RawMessage, bool, error)
	Set(ctx context.Context, userID string, value json.RawMessage) error
}

type SettingsService struct {
	repo   SettingsRepository
	userAI UserAIConfigRepository
}

func NewSettingsService(repo SettingsRepository, userAI UserAIConfigRepository) *SettingsService {
	return &SettingsService{repo: repo, userAI: userAI}
}

// AIConfigUpdate is a partial update.
//   - Nil pointer = leave the existing value untouched.
//   - For secrets (APIKey, TushareToken): an empty string also means "leave existing
//     value untouched" — this lets the UI keep an empty input box without overwriting
//     a stored secret. To actually clear a secret, persist a fresh full AIConfig via
//     a non-Update path (or extend this API later).
//   - For non-secrets (BaseURL, ModelName): an empty string is applied literally.
type AIConfigUpdate struct {
	Provider     *string          `json:"provider,omitempty"`
	BaseURL      *string          `json:"base_url,omitempty"`
	APIKey       *string          `json:"api_key,omitempty"`
	ModelName    *string          `json:"model_name,omitempty"`
	TushareToken *string          `json:"tushare_token,omitempty"`
	ACPConfig    *ACPConfigUpdate `json:"acp_config,omitempty"`
}

type ACPConfigUpdate struct {
	Agent          *string   `json:"agent,omitempty"`
	Command        *string   `json:"command,omitempty"`
	Args           *[]string `json:"args,omitempty"`
	Cwd            *string   `json:"cwd,omitempty"`
	TimeoutSeconds *int      `json:"timeout_seconds,omitempty"`
	AutoApprove    *bool     `json:"auto_approve,omitempty"`
	Model          *string   `json:"model,omitempty"`
	ThoughtLevel   *string   `json:"thought_level,omitempty"`
}

// AIConfigView is the read-side projection with secrets masked.
type AIConfigView struct {
	Provider        string        `json:"provider"`
	BaseURL         string        `json:"base_url"`
	APIKey          string        `json:"api_key"` // always ""
	APIKeySet       bool          `json:"api_key_set"`
	ModelName       string        `json:"model_name"`
	TushareToken    string        `json:"tushare_token"` // always ""
	TushareTokenSet bool          `json:"tushare_token_set"`
	ACPConfig       ACPConfigView `json:"acp_config"`
}

type ACPConfigView struct {
	Agent          string   `json:"agent"`
	Command        string   `json:"command"`
	Args           []string `json:"args"`
	Cwd            string   `json:"cwd"`
	TimeoutSeconds int      `json:"timeout_seconds"`
	AutoApprove    bool     `json:"auto_approve"`
	Model          string   `json:"model"`
	ThoughtLevel   string   `json:"thought_level"`
}

type OCRConfigUpdate struct {
	Provider  *string `json:"provider,omitempty"`
	SecretID  *string `json:"secret_id,omitempty"`
	SecretKey *string `json:"secret_key,omitempty"`
	Region    *string `json:"region,omitempty"`
	// A pointer like the rest: false is a meaningful value here (it is the
	// default, and turning the fallback back off has to be possible), so an
	// absent field and an explicit false cannot be the same thing.
	AllowFallback *bool `json:"allow_fallback,omitempty"`
}

type OCRConfigView struct {
	Provider      string `json:"provider"`
	SecretID      string `json:"secret_id"`
	SecretIDSet   bool   `json:"secret_id_set"`
	SecretKey     string `json:"secret_key"`
	SecretKeySet  bool   `json:"secret_key_set"`
	Region        string `json:"region"`
	AllowFallback bool   `json:"allow_fallback"`
}

type SettingsView struct {
	SourceConfig   domain.SourceConfig `json:"source_config"`
	SMTPConfig     SMTPConfigView      `json:"smtp_config"`
	OCRConfig      OCRConfigView       `json:"ocr_config"`
	DigestAIConfig AIConfigView        `json:"digest_ai_config"`
}

func defaultAIConfig() domain.AIConfig {
	return domain.AIConfig{
		Provider:  domain.AIProviderOpenAICompatible,
		BaseURL:   "https://api.openai.com/v1",
		ModelName: "gpt-4o-mini",
	}
}

func (s *SettingsService) GetAIConfig(ctx context.Context, userID string) (domain.AIConfig, error) {
	raw, ok, err := s.userAI.Get(ctx, userID)
	if err != nil {
		return domain.AIConfig{}, err
	}
	if !ok {
		return defaultAIConfig(), nil
	}
	var cfg domain.AIConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return domain.AIConfig{}, fmt.Errorf("settings: unmarshal ai_config: %w", err)
	}
	return cfg, nil
}

func (s *SettingsService) UpdateAIConfig(ctx context.Context, userID string, patch AIConfigUpdate) error {
	current, err := s.GetAIConfig(ctx, userID)
	if err != nil {
		return err
	}
	if patch.Provider != nil {
		current.Provider = domain.AIProvider(*patch.Provider)
	}
	if patch.BaseURL != nil {
		current.BaseURL = *patch.BaseURL
	}
	if patch.APIKey != nil && *patch.APIKey != "" {
		current.APIKey = *patch.APIKey
	}
	if patch.ModelName != nil {
		current.ModelName = *patch.ModelName
	}
	if patch.TushareToken != nil && *patch.TushareToken != "" {
		current.TushareToken = *patch.TushareToken
	}
	if patch.ACPConfig != nil {
		current.ACPConfig = applyACPConfigPatch(current.ACPConfig, *patch.ACPConfig)
	}
	raw, err := json.Marshal(current)
	if err != nil {
		return fmt.Errorf("settings: marshal ai_config: %w", err)
	}
	return s.userAI.Set(ctx, userID, raw)
}

// AIConfigViewFor returns the masked AI config view for a single user.
func (s *SettingsService) AIConfigViewFor(ctx context.Context, userID string) (AIConfigView, error) {
	ai, err := s.GetAIConfig(ctx, userID)
	if err != nil {
		return AIConfigView{}, err
	}
	return aiConfigView(ai), nil
}

func applyACPConfigPatch(current domain.ACPConfig, patch ACPConfigUpdate) domain.ACPConfig {
	if patch.Agent != nil {
		current.Agent = domain.AIACPAgent(*patch.Agent)
	}
	if patch.Command != nil {
		current.Command = *patch.Command
	}
	if patch.Args != nil {
		current.Args = append([]string(nil), (*patch.Args)...)
	}
	if patch.Cwd != nil {
		current.Cwd = *patch.Cwd
	}
	if patch.TimeoutSeconds != nil {
		current.TimeoutSeconds = *patch.TimeoutSeconds
	}
	if patch.AutoApprove != nil {
		current.AutoApprove = *patch.AutoApprove
	}
	if patch.Model != nil {
		current.Model = *patch.Model
	}
	if patch.ThoughtLevel != nil {
		current.ThoughtLevel = *patch.ThoughtLevel
	}
	return current
}

// GetDigestAIConfig returns the global AI config used for news-digest structuring
// (admin-configured, shared by all users).
func (s *SettingsService) GetDigestAIConfig(ctx context.Context) (domain.AIConfig, error) {
	raw, ok, err := s.repo.Get(ctx, settingKeyDigestAIConfig)
	if err != nil {
		return domain.AIConfig{}, err
	}
	if !ok {
		return defaultAIConfig(), nil
	}
	var cfg domain.AIConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return domain.AIConfig{}, fmt.Errorf("settings: unmarshal digest_ai_config: %w", err)
	}
	return cfg, nil
}

// UpdateDigestAIConfig partially updates the global digest AI config (secrets left
// empty are preserved, same rule as the per-user AIConfig update).
func (s *SettingsService) UpdateDigestAIConfig(ctx context.Context, patch AIConfigUpdate) error {
	current, err := s.GetDigestAIConfig(ctx)
	if err != nil {
		return err
	}
	if patch.Provider != nil {
		current.Provider = domain.AIProvider(*patch.Provider)
	}
	if patch.BaseURL != nil {
		current.BaseURL = *patch.BaseURL
	}
	if patch.APIKey != nil && *patch.APIKey != "" {
		current.APIKey = *patch.APIKey
	}
	if patch.ModelName != nil {
		current.ModelName = *patch.ModelName
	}
	if patch.TushareToken != nil && *patch.TushareToken != "" {
		current.TushareToken = *patch.TushareToken
	}
	if patch.ACPConfig != nil {
		current.ACPConfig = applyACPConfigPatch(current.ACPConfig, *patch.ACPConfig)
	}
	raw, err := json.Marshal(current)
	if err != nil {
		return fmt.Errorf("settings: marshal digest_ai_config: %w", err)
	}
	return s.repo.Set(ctx, settingKeyDigestAIConfig, raw)
}

func (s *SettingsService) GetSourceConfig(ctx context.Context) (domain.SourceConfig, error) {
	raw, ok, err := s.repo.Get(ctx, settingKeySourceConfig)
	if err != nil {
		return domain.SourceConfig{}, err
	}
	if !ok {
		return domain.DefaultSourceConfig(), nil
	}
	var cfg domain.SourceConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return domain.SourceConfig{}, fmt.Errorf("settings: unmarshal source_config: %w", err)
	}
	return cfg, nil
}

func (s *SettingsService) UpdateSourceConfig(ctx context.Context, cfg domain.SourceConfig) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("settings: marshal source_config: %w", err)
	}
	return s.repo.Set(ctx, settingKeySourceConfig, raw)
}

func defaultOCRConfig() domain.OCRConfig {
	return domain.OCRConfig{
		Provider: domain.OCRProviderTencentCloud,
		Region:   "ap-guangzhou",
	}
}

func (s *SettingsService) GetOCRConfig(ctx context.Context) (domain.OCRConfig, error) {
	raw, ok, err := s.repo.Get(ctx, settingKeyOCRConfig)
	if err != nil {
		return domain.OCRConfig{}, err
	}
	if !ok {
		return defaultOCRConfig(), nil
	}
	var cfg domain.OCRConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return domain.OCRConfig{}, fmt.Errorf("settings: unmarshal ocr_config: %w", err)
	}
	if cfg.Provider == "" {
		cfg.Provider = domain.OCRProviderTencentCloud
	}
	if cfg.Region == "" {
		cfg.Region = "ap-guangzhou"
	}
	return cfg, nil
}

func (s *SettingsService) UpdateOCRConfig(ctx context.Context, patch OCRConfigUpdate) error {
	current, err := s.GetOCRConfig(ctx)
	if err != nil {
		return err
	}
	if patch.Provider != nil {
		current.Provider = domain.OCRProvider(*patch.Provider)
	}
	if patch.SecretID != nil && *patch.SecretID != "" {
		current.SecretID = *patch.SecretID
	}
	if patch.SecretKey != nil && *patch.SecretKey != "" {
		current.SecretKey = *patch.SecretKey
	}
	if patch.Region != nil {
		current.Region = *patch.Region
	}
	if patch.AllowFallback != nil {
		current.AllowFallback = *patch.AllowFallback
	}
	raw, err := json.Marshal(current)
	if err != nil {
		return fmt.Errorf("settings: marshal ocr_config: %w", err)
	}
	return s.repo.Set(ctx, settingKeyOCRConfig, raw)
}

// SMTPConfigUpdate is a partial update; nil = leave field untouched, and an empty
// Password is treated as "leave existing" (same secret-preserve rule as AIConfig).
type SMTPConfigUpdate struct {
	Host     *string `json:"host,omitempty"`
	Port     *int    `json:"port,omitempty"`
	Username *string `json:"username,omitempty"`
	Password *string `json:"password,omitempty"`
	From     *string `json:"from,omitempty"`
	To       *string `json:"to,omitempty"`
	Enabled  *bool   `json:"enabled,omitempty"`
}

// SMTPConfigView masks the password on read.
type SMTPConfigView struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	Password    string `json:"password"` // always ""
	PasswordSet bool   `json:"password_set"`
	From        string `json:"from"`
	To          string `json:"to"`
	Enabled     bool   `json:"enabled"`
}

func (s *SettingsService) GetSMTPConfig(ctx context.Context) (domain.SMTPConfig, error) {
	raw, ok, err := s.repo.Get(ctx, settingKeySMTPConfig)
	if err != nil {
		return domain.SMTPConfig{}, err
	}
	if !ok {
		return domain.SMTPConfig{Port: 587}, nil
	}
	var cfg domain.SMTPConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return domain.SMTPConfig{}, fmt.Errorf("settings: unmarshal smtp_config: %w", err)
	}
	return cfg, nil
}

func (s *SettingsService) UpdateSMTPConfig(ctx context.Context, patch SMTPConfigUpdate) error {
	current, err := s.GetSMTPConfig(ctx)
	if err != nil {
		return err
	}
	if patch.Host != nil {
		current.Host = *patch.Host
	}
	if patch.Port != nil {
		current.Port = *patch.Port
	}
	if patch.Username != nil {
		current.Username = *patch.Username
	}
	if patch.Password != nil && *patch.Password != "" {
		current.Password = *patch.Password
	}
	if patch.From != nil {
		current.From = *patch.From
	}
	if patch.To != nil {
		current.To = *patch.To
	}
	if patch.Enabled != nil {
		current.Enabled = *patch.Enabled
	}
	raw, err := json.Marshal(current)
	if err != nil {
		return fmt.Errorf("settings: marshal smtp_config: %w", err)
	}
	return s.repo.Set(ctx, settingKeySMTPConfig, raw)
}

func (s *SettingsService) smtpView(ctx context.Context) (SMTPConfigView, error) {
	cfg, err := s.GetSMTPConfig(ctx)
	if err != nil {
		return SMTPConfigView{}, err
	}
	return SMTPConfigView{
		Host: cfg.Host, Port: cfg.Port, Username: cfg.Username,
		Password: "", PasswordSet: cfg.Password != "",
		From: cfg.From, To: cfg.To, Enabled: cfg.Enabled,
	}, nil
}

func (s *SettingsService) ocrView(ctx context.Context) (OCRConfigView, error) {
	cfg, err := s.GetOCRConfig(ctx)
	if err != nil {
		return OCRConfigView{}, err
	}
	return OCRConfigView{
		Provider:      string(cfg.NormalizedProvider()),
		SecretID:      "",
		SecretIDSet:   cfg.SecretID != "",
		SecretKey:     "",
		SecretKeySet:  cfg.SecretKey != "",
		Region:        cfg.NormalizedRegion(),
		AllowFallback: cfg.AllowFallback,
	}, nil
}

// aiConfigView builds the masked read-side projection of an AI config.
func aiConfigView(ai domain.AIConfig) AIConfigView {
	return AIConfigView{
		Provider:        string(ai.NormalizedProvider()),
		BaseURL:         ai.BaseURL,
		ModelName:       ai.ModelName,
		APIKey:          "",
		APIKeySet:       ai.APIKey != "",
		TushareToken:    "",
		TushareTokenSet: ai.TushareToken != "",
		ACPConfig: ACPConfigView{
			Agent:          string(ai.ACPConfig.Agent),
			Command:        ai.ACPConfig.Command,
			Args:           append([]string(nil), ai.ACPConfig.Args...),
			Cwd:            ai.ACPConfig.Cwd,
			TimeoutSeconds: ai.ACPConfig.TimeoutSeconds,
			AutoApprove:    ai.ACPConfig.AutoApprove,
			Model:          ai.ACPConfig.Model,
			ThoughtLevel:   ai.ACPConfig.ThoughtLevel,
		},
	}
}

func (s *SettingsService) View(ctx context.Context) (SettingsView, error) {
	src, err := s.GetSourceConfig(ctx)
	if err != nil {
		return SettingsView{}, err
	}
	smtp, err := s.smtpView(ctx)
	if err != nil {
		return SettingsView{}, err
	}
	ocr, err := s.ocrView(ctx)
	if err != nil {
		return SettingsView{}, err
	}
	digest, err := s.GetDigestAIConfig(ctx)
	if err != nil {
		return SettingsView{}, err
	}
	return SettingsView{
		SourceConfig:   src,
		SMTPConfig:     smtp,
		OCRConfig:      ocr,
		DigestAIConfig: aiConfigView(digest),
	}, nil
}
