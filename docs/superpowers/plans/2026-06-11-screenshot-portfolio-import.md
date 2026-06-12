# Screenshot Portfolio Import Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add screenshot-based portfolio import using Tencent Cloud OCR, AI text structuring, fund-name matching, and a user confirmation UI in new/edit portfolio flows.

**Architecture:** The backend exposes a preview-only import endpoint that never writes portfolios directly. It composes settings-backed OCR configuration, a Tencent OCR adapter, an AI JSON structurer, and a fund matcher; the frontend applies confirmed rows to the existing portfolio form and saves through existing CRUD APIs.

**Tech Stack:** Go 1.25, Gin, SQLite settings repository, Tencent Cloud Go SDK, existing OpenAI-compatible/ACP AI analyzer stack, React 19, Vite, TanStack Query, Vitest, Testing Library.

---

## File Structure

Backend files:

- Create `backend/internal/domain/import.go`: OCR config, import preview, import validation errors.
- Modify `backend/internal/application/settings_service.go`: persist/read/mask OCR config.
- Modify `backend/internal/interfaces/http/handlers_settings.go`: accept `ocr_config` in settings updates.
- Create `backend/internal/application/portfolio_import_service.go`: orchestrate OCR, AI structuring, and fund matching.
- Create `backend/internal/application/portfolio_import_service_test.go`: service tests with fake ports.
- Create `backend/internal/infrastructure/ocr/tencent.go`: Tencent Cloud OCR adapter.
- Modify `backend/internal/infrastructure/ai/dispatcher.go`: add provider-neutral text generation.
- Modify `backend/internal/infrastructure/ai/openai_analyzer.go`: share OpenAI chat completion for portfolio analysis and import structuring.
- Modify `backend/internal/infrastructure/ai/acp_analyzer.go`: share ACP prompt execution for portfolio analysis and import structuring.
- Create `backend/internal/infrastructure/ai/import_structurer.go`: AI prompt and strict JSON parsing.
- Create `backend/internal/infrastructure/marketdata/fund_searcher.go`: EastMoney fund name search and confidence scoring.
- Create `backend/internal/interfaces/http/handlers_portfolio_import.go`: multipart screenshot upload handler.
- Modify `backend/internal/interfaces/http/router.go`: add import handler and 8MB request limit for upload route.
- Modify `backend/main.go`: wire OCR adapter, import structurer, fund searcher, import service, and handler.
- Modify `backend/go.mod` / `backend/go.sum`: add Tencent Cloud SDK dependency.

Frontend files:

- Modify `frontend/src/lib/settings-api.ts`: add OCR config view/update types.
- Create `frontend/src/lib/portfolio-import-api.ts`: screenshot upload client and response types.
- Create `frontend/src/components/PortfolioScreenshotImport.tsx`: upload and confirmation component.
- Modify `frontend/src/pages/SettingsPage.tsx`: add OCR configuration section.
- Modify `frontend/src/pages/PortfolioFormPage.tsx`: integrate upload component and append/replace behavior.
- Create `frontend/src/components/PortfolioScreenshotImport.test.tsx`: confirmation component behavior tests.
- Create or extend `frontend/src/pages/PortfolioFormPage.test.tsx`: integration tests for append/replace.
- Modify `README.md` and `.env.example`: document Tencent OCR configuration and credential storage.

---

### Task 1: Domain and OCR Settings

**Files:**
- Create: `backend/internal/domain/import.go`
- Modify: `backend/internal/application/settings_service.go`
- Modify: `backend/internal/application/settings_service_test.go`
- Modify: `backend/internal/interfaces/http/handlers_settings.go`
- Test: `backend/internal/application/settings_service_test.go`

- [ ] **Step 1: Write failing settings tests**

Add these tests to `backend/internal/application/settings_service_test.go`:

```go
func TestSettingsService_OCRConfigDefaultsAndMask(t *testing.T) {
	svc := NewSettingsService(newFakeRepo())
	ctx := context.Background()

	cfg, err := svc.GetOCRConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Provider != domain.OCRProviderTencentCloud {
		t.Fatalf("expected default provider tencent_cloud, got %q", cfg.Provider)
	}
	if cfg.Region != "ap-guangzhou" {
		t.Fatalf("expected default region ap-guangzhou, got %q", cfg.Region)
	}

	view, err := svc.View(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if view.OCRConfig.SecretIDSet || view.OCRConfig.SecretKeySet {
		t.Fatalf("expected OCR secrets unset by default, got %+v", view.OCRConfig)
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
```

- [ ] **Step 2: Run tests to verify failure**

Run:

```bash
cd backend
go test ./internal/application -run 'OCRConfig|SettingsService'
```

Expected: FAIL because `OCRConfig`, `GetOCRConfig`, `UpdateOCRConfig`, and `SettingsView.OCRConfig` do not exist.

- [ ] **Step 3: Add domain import models**

Create `backend/internal/domain/import.go`:

```go
package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrInvalidOCRConfig = errors.New("invalid ocr config")

type OCRProvider string

const OCRProviderTencentCloud OCRProvider = "tencent_cloud"

type OCRConfig struct {
	Provider  OCRProvider `json:"provider"`
	SecretID  string      `json:"secret_id"`
	SecretKey string      `json:"secret_key"`
	Region    string      `json:"region"`
}

func (c OCRConfig) NormalizedProvider() OCRProvider {
	if c.Provider == "" {
		return OCRProviderTencentCloud
	}
	return c.Provider
}

func (c OCRConfig) NormalizedRegion() string {
	region := strings.TrimSpace(c.Region)
	if region == "" {
		return "ap-guangzhou"
	}
	return region
}

func (c OCRConfig) Validate() error {
	switch c.NormalizedProvider() {
	case OCRProviderTencentCloud:
		if strings.TrimSpace(c.SecretID) == "" {
			return fmt.Errorf("%w: secret_id is required", ErrInvalidOCRConfig)
		}
		if strings.TrimSpace(c.SecretKey) == "" {
			return fmt.Errorf("%w: secret_key is required", ErrInvalidOCRConfig)
		}
	default:
		return fmt.Errorf("%w: unsupported provider %q", ErrInvalidOCRConfig, c.Provider)
	}
	return nil
}

type ImportedHoldingDraft struct {
	Name          string  `json:"name"`
	Amount        float64 `json:"amount"`
	YesterdayGain float64 `json:"yesterday_gain,omitempty"`
	HoldingGain   float64 `json:"holding_gain,omitempty"`
	RawText       string  `json:"raw_text,omitempty"`
}

type FundMatchCandidate struct {
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	Source     string  `json:"source"`
	Confidence float64 `json:"confidence"`
}

type ImportedHoldingPreview struct {
	Name            string               `json:"name"`
	Amount          float64              `json:"amount"`
	YesterdayGain   float64              `json:"yesterday_gain,omitempty"`
	HoldingGain     float64              `json:"holding_gain,omitempty"`
	RecommendedCode string               `json:"recommended_code,omitempty"`
	MatchConfidence float64              `json:"match_confidence,omitempty"`
	Candidates       []FundMatchCandidate `json:"candidates"`
	Warnings         []string             `json:"warnings"`
}

type PortfolioImportPreview struct {
	ID          string                   `json:"id"`
	Items       []ImportedHoldingPreview `json:"items"`
	Warnings    []string                 `json:"warnings"`
	OCRProvider string                   `json:"ocr_provider"`
	GeneratedAt time.Time                `json:"generated_at"`
}
```

- [ ] **Step 4: Implement OCR settings**

In `backend/internal/application/settings_service.go`:

Add the key:

```go
const (
	settingKeyAIConfig     = "ai_config"
	settingKeySourceConfig = "source_config"
	settingKeySMTPConfig   = "smtp_config"
	settingKeyOCRConfig    = "ocr_config"
)
```

Add update/view types:

```go
type OCRConfigUpdate struct {
	Provider  *string `json:"provider,omitempty"`
	SecretID  *string `json:"secret_id,omitempty"`
	SecretKey *string `json:"secret_key,omitempty"`
	Region    *string `json:"region,omitempty"`
}

type OCRConfigView struct {
	Provider     string `json:"provider"`
	SecretID     string `json:"secret_id"`
	SecretIDSet  bool   `json:"secret_id_set"`
	SecretKey    string `json:"secret_key"`
	SecretKeySet bool   `json:"secret_key_set"`
	Region       string `json:"region"`
}
```

Extend `SettingsView`:

```go
type SettingsView struct {
	AIConfig     AIConfigView        `json:"ai_config"`
	SourceConfig domain.SourceConfig `json:"source_config"`
	SMTPConfig   SMTPConfigView      `json:"smtp_config"`
	OCRConfig    OCRConfigView       `json:"ocr_config"`
}
```

Add methods:

```go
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
	raw, err := json.Marshal(current)
	if err != nil {
		return fmt.Errorf("settings: marshal ocr_config: %w", err)
	}
	return s.repo.Set(ctx, settingKeyOCRConfig, raw)
}

func (s *SettingsService) ocrView(ctx context.Context) (OCRConfigView, error) {
	cfg, err := s.GetOCRConfig(ctx)
	if err != nil {
		return OCRConfigView{}, err
	}
	return OCRConfigView{
		Provider:     string(cfg.NormalizedProvider()),
		SecretID:     "",
		SecretIDSet:  cfg.SecretID != "",
		SecretKey:    "",
		SecretKeySet: cfg.SecretKey != "",
		Region:       cfg.NormalizedRegion(),
	}, nil
}
```

Update `View` to call `ocrView` and include `OCRConfig: ocr`.

- [ ] **Step 5: Extend settings HTTP handler**

In `backend/internal/interfaces/http/handlers_settings.go`, extend `SettingsUseCase`:

```go
UpdateOCRConfig(ctx context.Context, patch application.OCRConfigUpdate) error
```

Extend `updateSettingsRequest`:

```go
OCRConfig *application.OCRConfigUpdate `json:"ocr_config,omitempty"`
```

In `Put`, after source config handling:

```go
if req.OCRConfig != nil {
	if err := h.useCase.UpdateOCRConfig(ctx, *req.OCRConfig); err != nil {
		writeSettingsError(c, err)
		return
	}
}
```

Update `writeSettingsError` validation condition:

```go
if errors.Is(err, domain.ErrInvalidAIConfig) ||
	errors.Is(err, domain.ErrInvalidSourceConfig) ||
	errors.Is(err, domain.ErrInvalidOCRConfig) {
	writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	return
}
```

Update the `fakeSettings` type in `backend/internal/interfaces/http/handlers_settings_test.go`:

```go
type fakeSettings struct {
	view             application.SettingsView
	lastAIUpdate     *application.AIConfigUpdate
	lastSourceUpdate *domain.SourceConfig
	lastOCRUpdate    *application.OCRConfigUpdate
}
```

Add this method:

```go
func (f *fakeSettings) UpdateOCRConfig(_ context.Context, patch application.OCRConfigUpdate) error {
	f.lastOCRUpdate = &patch
	return nil
}
```

Extend the `payload` in `TestPutSettingsUpdatesAIAndSource`:

```go
"ocr_config": map[string]any{
	"provider":   "tencent_cloud",
	"secret_id":  "sid",
	"secret_key": "skey",
	"region":     "ap-guangzhou",
},
```

Then assert:

```go
if fake.lastOCRUpdate == nil || fake.lastOCRUpdate.SecretID == nil || *fake.lastOCRUpdate.SecretID != "sid" {
	t.Fatalf("unexpected OCR update: %+v", fake.lastOCRUpdate)
}
```

- [ ] **Step 6: Run tests and commit**

Run:

```bash
cd backend
go test ./internal/application ./internal/interfaces/http
```

Expected: PASS.

Commit:

```bash
git add backend/internal/domain/import.go backend/internal/application/settings_service.go backend/internal/application/settings_service_test.go backend/internal/interfaces/http/handlers_settings.go
git commit -m "feat: add OCR settings"
```

---

### Task 2: Import Application Service

**Files:**
- Create: `backend/internal/application/portfolio_import_service.go`
- Create: `backend/internal/application/portfolio_import_service_test.go`
- Test: `backend/internal/application/portfolio_import_service_test.go`

- [ ] **Step 1: Write failing service tests**

Create `backend/internal/application/portfolio_import_service_test.go`:

```go
package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

type fakeOCRConfigSource struct {
	ocr domain.OCRConfig
	ai  domain.AIConfig
}

func (f fakeOCRConfigSource) GetOCRConfig(context.Context) (domain.OCRConfig, error) { return f.ocr, nil }
func (f fakeOCRConfigSource) GetAIConfig(context.Context) (domain.AIConfig, error)   { return f.ai, nil }

type fakeOCRRecognizer struct {
	lines []string
	err   error
}

func (f fakeOCRRecognizer) Recognize(_ context.Context, args RecognizeImageArgs) ([]string, error) {
	if args.Image.ContentType == "" {
		return nil, errors.New("missing content type")
	}
	return f.lines, f.err
}

type fakeImportStructurer struct {
	drafts []domain.ImportedHoldingDraft
	err    error
}

func (f fakeImportStructurer) Structure(context.Context, string, domain.AIConfig) ([]domain.ImportedHoldingDraft, error) {
	return f.drafts, f.err
}

type fakeFundMatcher struct {
	candidates []domain.FundMatchCandidate
	err        error
}

func (f fakeFundMatcher) Match(context.Context, string) ([]domain.FundMatchCandidate, error) {
	return f.candidates, f.err
}

func TestPortfolioImportServiceBuildsPreview(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config: fakeOCRConfigSource{
			ocr: domain.OCRConfig{Provider: domain.OCRProviderTencentCloud, SecretID: "sid", SecretKey: "skey", Region: "ap-guangzhou"},
			ai:  domain.AIConfig{Provider: domain.AIProviderACP, ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentCodex}},
		},
		OCR: fakeOCRRecognizer{lines: []string{"鹏华新能源汽车主题混合C", "金额", "1,503.04"}},
		Structurer: fakeImportStructurer{drafts: []domain.ImportedHoldingDraft{
			{Name: "鹏华新能源汽车主题混合C", Amount: 1503.04, YesterdayGain: -26.25, HoldingGain: -169.32},
			{Name: "", Amount: 10},
		}},
		Matcher: fakeFundMatcher{candidates: []domain.FundMatchCandidate{
			{Code: "016067", Name: "鹏华新能源汽车主题混合C", Source: "EastMoney", Confidence: 0.93},
		}},
	})

	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image: ImportImage{Filename: "holdings.png", ContentType: "image/png", Bytes: []byte("png")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if preview.ID == "" {
		t.Fatal("expected preview id")
	}
	if preview.OCRProvider != "tencent_cloud" {
		t.Fatalf("unexpected provider %q", preview.OCRProvider)
	}
	if len(preview.Items) != 1 {
		t.Fatalf("expected one valid item, got %+v", preview.Items)
	}
	item := preview.Items[0]
	if item.RecommendedCode != "016067" || item.MatchConfidence != 0.93 {
		t.Fatalf("unexpected match: %+v", item)
	}
	if item.YesterdayGain != -26.25 || item.HoldingGain != -169.32 {
		t.Fatalf("expected gains preserved for preview, got %+v", item)
	}
}

func TestPortfolioImportServiceReturnsWarningWhenNoHoldings(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:     fakeOCRConfigSource{ocr: domain.OCRConfig{Provider: domain.OCRProviderTencentCloud, SecretID: "sid", SecretKey: "skey"}},
		OCR:        fakeOCRRecognizer{lines: []string{"客服", "市场"}},
		Structurer: fakeImportStructurer{drafts: nil},
		Matcher:    fakeFundMatcher{},
	})

	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image: ImportImage{Filename: "holdings.jpg", ContentType: "image/jpeg", Bytes: []byte("jpg")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Items) != 0 {
		t.Fatalf("expected no items, got %+v", preview.Items)
	}
	if len(preview.Warnings) == 0 || !strings.Contains(preview.Warnings[0], "未识别") {
		t.Fatalf("expected no-holdings warning, got %+v", preview.Warnings)
	}
}

func TestPortfolioImportServiceValidatesImage(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{})
	_, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image: ImportImage{Filename: "x.gif", ContentType: "image/gif", Bytes: []byte("gif")},
	})
	if err == nil || !errors.Is(err, domain.ErrInvalidHolding) {
		t.Fatalf("expected validation error, got %v", err)
	}
}

func TestPortfolioImportServiceKeepsGoingWhenMatcherFails(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:     fakeOCRConfigSource{ocr: domain.OCRConfig{Provider: domain.OCRProviderTencentCloud, SecretID: "sid", SecretKey: "skey"}},
		OCR:        fakeOCRRecognizer{lines: []string{"中欧医疗创新股票C", "974.05"}},
		Structurer: fakeImportStructurer{drafts: []domain.ImportedHoldingDraft{{Name: "中欧医疗创新股票C", Amount: 974.05}}},
		Matcher:    fakeFundMatcher{err: errors.New("search unavailable")},
	})

	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image: ImportImage{Filename: "holdings.png", ContentType: "image/png", Bytes: []byte("png")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Items) != 1 || preview.Items[0].RecommendedCode != "" {
		t.Fatalf("expected item without recommendation, got %+v", preview.Items)
	}
	if len(preview.Items[0].Warnings) == 0 {
		t.Fatalf("expected item warning, got %+v", preview.Items[0])
	}
}
```

- [ ] **Step 2: Run tests to verify failure**

Run:

```bash
cd backend
go test ./internal/application -run PortfolioImport
```

Expected: FAIL because import service types do not exist.

- [ ] **Step 3: Implement service and ports**

Create `backend/internal/application/portfolio_import_service.go`:

```go
package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"market-backend/internal/domain"

	"github.com/google/uuid"
)

const maxImportImageBytes = 8 << 20

type ImportImage struct {
	Filename    string
	ContentType string
	Bytes       []byte
}

type RecognizeImageArgs struct {
	Image  ImportImage
	Config domain.OCRConfig
}

type OCRRecognizer interface {
	Recognize(ctx context.Context, args RecognizeImageArgs) ([]string, error)
}

type ImportStructurer interface {
	Structure(ctx context.Context, ocrText string, config domain.AIConfig) ([]domain.ImportedHoldingDraft, error)
}

type FundMatcher interface {
	Match(ctx context.Context, name string) ([]domain.FundMatchCandidate, error)
}

type PortfolioImportConfig interface {
	GetOCRConfig(ctx context.Context) (domain.OCRConfig, error)
	GetAIConfig(ctx context.Context) (domain.AIConfig, error)
}

type PortfolioImportServiceArgs struct {
	Config     PortfolioImportConfig
	OCR        OCRRecognizer
	Structurer ImportStructurer
	Matcher    FundMatcher
	Now        func() time.Time
}

type PortfolioImportService struct {
	config     PortfolioImportConfig
	ocr        OCRRecognizer
	structurer ImportStructurer
	matcher    FundMatcher
	now        func() time.Time
}

func NewPortfolioImportService(args PortfolioImportServiceArgs) PortfolioImportService {
	now := args.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return PortfolioImportService{
		config: args.Config, ocr: args.OCR, structurer: args.Structurer, matcher: args.Matcher, now: now,
	}
}

type ImportPortfolioScreenshotArgs struct {
	Image ImportImage
}

func (s PortfolioImportService) ImportScreenshot(ctx context.Context, args ImportPortfolioScreenshotArgs) (domain.PortfolioImportPreview, error) {
	if err := validateImportImage(args.Image); err != nil {
		return domain.PortfolioImportPreview{}, err
	}
	if s.config == nil || s.ocr == nil || s.structurer == nil || s.matcher == nil {
		return domain.PortfolioImportPreview{}, fmt.Errorf("portfolio import service is not configured")
	}

	ocrConfig, err := s.config.GetOCRConfig(ctx)
	if err != nil {
		return domain.PortfolioImportPreview{}, err
	}
	if err := ocrConfig.Validate(); err != nil {
		return domain.PortfolioImportPreview{}, err
	}
	aiConfig, err := s.config.GetAIConfig(ctx)
	if err != nil {
		return domain.PortfolioImportPreview{}, err
	}

	lines, err := s.ocr.Recognize(ctx, RecognizeImageArgs{Image: args.Image, Config: ocrConfig})
	if err != nil {
		return domain.PortfolioImportPreview{}, fmt.Errorf("ocr recognize: %w", err)
	}
	drafts, err := s.structurer.Structure(ctx, strings.Join(lines, "\n"), aiConfig)
	if err != nil {
		return domain.PortfolioImportPreview{}, fmt.Errorf("structure import text: %w", err)
	}

	preview := domain.PortfolioImportPreview{
		ID:          uuid.NewString(),
		Items:       []domain.ImportedHoldingPreview{},
		Warnings:    []string{},
		OCRProvider: string(ocrConfig.NormalizedProvider()),
		GeneratedAt: s.now(),
	}
	for _, draft := range drafts {
		name := strings.TrimSpace(draft.Name)
		if name == "" {
			continue
		}
		if draft.Amount <= 0 {
			preview.Warnings = append(preview.Warnings, fmt.Sprintf("%s 金额无效，已忽略", name))
			continue
		}
		item := domain.ImportedHoldingPreview{
			Name: name, Amount: draft.Amount, YesterdayGain: draft.YesterdayGain, HoldingGain: draft.HoldingGain,
			Candidates: []domain.FundMatchCandidate{}, Warnings: []string{},
		}
		candidates, err := s.matcher.Match(ctx, name)
		if err != nil {
			item.Warnings = append(item.Warnings, fmt.Sprintf("基金代码匹配失败: %v", err))
		} else {
			item.Candidates = candidates
			if len(candidates) > 0 {
				item.RecommendedCode = candidates[0].Code
				item.MatchConfidence = candidates[0].Confidence
			}
		}
		preview.Items = append(preview.Items, item)
	}
	if len(preview.Items) == 0 {
		preview.Warnings = append(preview.Warnings, "未识别到可导入的持仓")
	}
	return preview, nil
}

func validateImportImage(image ImportImage) error {
	if len(image.Bytes) == 0 {
		return fmt.Errorf("%w: image is required", domain.ErrInvalidHolding)
	}
	if len(image.Bytes) > maxImportImageBytes {
		return fmt.Errorf("%w: image must be <= 8MB", domain.ErrInvalidHolding)
	}
	if image.ContentType != "image/png" && image.ContentType != "image/jpeg" {
		return fmt.Errorf("%w: unsupported image content type", domain.ErrInvalidHolding)
	}
	return nil
}
```

- [ ] **Step 4: Run tests and commit**

Run:

```bash
cd backend
go test ./internal/application -run PortfolioImport
```

Expected: PASS.

Commit:

```bash
git add backend/internal/application/portfolio_import_service.go backend/internal/application/portfolio_import_service_test.go
git commit -m "feat: add portfolio import service"
```

---

### Task 3: AI Structurer

**Files:**
- Modify: `backend/internal/infrastructure/ai/dispatcher.go`
- Modify: `backend/internal/infrastructure/ai/openai_analyzer.go`
- Modify: `backend/internal/infrastructure/ai/acp_analyzer.go`
- Create: `backend/internal/infrastructure/ai/import_structurer.go`
- Create: `backend/internal/infrastructure/ai/import_structurer_test.go`
- Test: `backend/internal/infrastructure/ai/import_structurer_test.go`

- [ ] **Step 1: Write strict JSON parsing tests**

Create `backend/internal/infrastructure/ai/import_structurer_test.go`:

```go
package ai

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

type fakeImportAnalyzer struct {
	report string
	err    error
}

func (f fakeImportAnalyzer) GenerateText(context.Context, string, string, domain.AIConfig) (string, error) {
	return f.report, f.err
}

func TestImportStructurerParsesJSON(t *testing.T) {
	s := NewImportStructurerWithAnalyzer(fakeImportAnalyzer{report: `[
		{"name":"鹏华新能源汽车主题混合C","amount":1503.04,"yesterday_gain":-26.25,"holding_gain":-169.32},
		{"name":"中欧医疗创新股票C","amount":974.05}
	]`})
	got, err := s.Structure(context.Background(), "ocr text", domain.AIConfig{Provider: domain.AIProviderACP})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "鹏华新能源汽车主题混合C" || got[0].Amount != 1503.04 {
		t.Fatalf("unexpected drafts: %+v", got)
	}
	if got[0].YesterdayGain != -26.25 || got[0].HoldingGain != -169.32 {
		t.Fatalf("unexpected gains: %+v", got[0])
	}
}

func TestImportStructurerRejectsNonJSON(t *testing.T) {
	s := NewImportStructurerWithAnalyzer(fakeImportAnalyzer{report: `不是 JSON`})
	if _, err := s.Structure(context.Background(), "ocr text", domain.AIConfig{}); err == nil {
		t.Fatal("expected parse error")
	}
}
```

- [ ] **Step 2: Run tests to verify failure**

Run:

```bash
cd backend
go test ./internal/infrastructure/ai -run ImportStructurer
```

Expected: FAIL because `ImportStructurer` and the text generation port do not exist.

- [ ] **Step 3: Add provider-neutral text generation**

In `backend/internal/infrastructure/ai/dispatcher.go`, update interfaces and dispatcher:

```go
type ProviderAnalyzer interface {
	AnalyzePortfolio(ctx context.Context, analysis domain.PortfolioAnalysis, config domain.AIConfig) (string, error)
	GenerateText(ctx context.Context, systemPrompt string, userPrompt string, config domain.AIConfig) (string, error)
}
```

Add this method to `AnalyzerDispatcher`:

```go
func (d AnalyzerDispatcher) GenerateText(ctx context.Context, systemPrompt string, userPrompt string, config domain.AIConfig) (string, error) {
	switch config.NormalizedProvider() {
	case domain.AIProviderOpenAICompatible:
		return d.openAICompatible.GenerateText(ctx, systemPrompt, userPrompt, config)
	case domain.AIProviderACP:
		return d.acp.GenerateText(ctx, systemPrompt, userPrompt, config)
	default:
		return "", fmt.Errorf("%w: unsupported provider %q", domain.ErrInvalidAIConfig, config.Provider)
	}
}
```

In `backend/internal/infrastructure/ai/openai_analyzer.go`, change `AnalyzePortfolio` to build prompts and call a new shared method:

```go
func (a OpenAIAnalyzer) AnalyzePortfolio(ctx context.Context, analysis domain.PortfolioAnalysis, config domain.AIConfig) (string, error) {
	systemPrompt, userPrompt, err := BuildPortfolioAnalysisMessages(analysis)
	if err != nil {
		return "", err
	}
	return a.GenerateText(ctx, systemPrompt, userPrompt, config)
}

func (a OpenAIAnalyzer) GenerateText(ctx context.Context, systemPrompt string, userPrompt string, config domain.AIConfig) (string, error) {
	clientConfig := openai.DefaultConfig(config.APIKey)
	if config.BaseURL != "" {
		clientConfig.BaseURL = config.BaseURL
	}
	modelName := config.ModelName
	if modelName == "" {
		modelName = openai.GPT4o
	}
	client := openai.NewClientWithConfig(clientConfig)
	resp, err := client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model: modelName,
		Messages: []openai.ChatCompletionMessage{
			{Role: openai.ChatMessageRoleSystem, Content: systemPrompt},
			{Role: openai.ChatMessageRoleUser, Content: userPrompt},
		},
		Temperature: 0.1,
		MaxTokens:   1600,
	})
	if err != nil {
		return "", fmt.Errorf("AI text request failed: %w", err)
	}
	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("AI text request returned no choices")
	}
	return resp.Choices[0].Message.Content, nil
}
```

In `backend/internal/infrastructure/ai/acp_analyzer.go`, change `AnalyzePortfolio` to call `GenerateText`, then add:

```go
func (a ACPAnalyzer) GenerateText(ctx context.Context, systemPrompt string, userPrompt string, config domain.AIConfig) (string, error) {
	if err := config.Validate(); err != nil {
		return "", err
	}
	command, args := config.ACPConfig.CommandLine()
	runCtx, cancel := context.WithTimeout(ctx, config.ACPConfig.Timeout())
	defer cancel()

	cmd := exec.CommandContext(runCtx, command, args...)
	if config.ACPConfig.Cwd != "" {
		cmd.Dir = config.ACPConfig.Cwd
	}
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return "", fmt.Errorf("acp stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", fmt.Errorf("acp stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("start acp agent %q: %w", command, err)
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	client := &acpAnalysisClient{autoApprove: config.ACPConfig.AutoApprove}
	conn := acp.NewClientSideConnection(client, stdin, stdout)
	if _, err := conn.Initialize(runCtx, acp.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersionNumber,
		ClientCapabilities: acp.ClientCapabilities{
			Fs: acp.FileSystemCapabilities{ReadTextFile: true, WriteTextFile: true},
		},
	}); err != nil {
		return "", fmt.Errorf("acp initialize: %w", err)
	}
	session, err := conn.NewSession(runCtx, acp.NewSessionRequest{Cwd: config.ACPConfig.Cwd, McpServers: []acp.McpServer{}})
	if err != nil {
		return "", fmt.Errorf("acp new session: %w", err)
	}
	prompt := systemPrompt + "\n\n" + userPrompt
	if _, err := conn.Prompt(runCtx, acp.PromptRequest{
		SessionId: session.SessionId,
		Prompt:    []acp.ContentBlock{acp.TextBlock(prompt)},
	}); err != nil {
		return "", fmt.Errorf("acp prompt: %w", err)
	}
	report := strings.TrimSpace(client.Report())
	if report == "" {
		return "", fmt.Errorf("acp text request returned empty response")
	}
	return report, nil
}
```

Keep `AnalyzePortfolio` as:

```go
func (a ACPAnalyzer) AnalyzePortfolio(ctx context.Context, analysis domain.PortfolioAnalysis, config domain.AIConfig) (string, error) {
	systemPrompt, userPrompt, err := BuildPortfolioAnalysisMessages(analysis)
	if err != nil {
		return "", err
	}
	return a.GenerateText(ctx, systemPrompt, userPrompt, config)
}
```

- [ ] **Step 4: Implement AI structurer**

Create `backend/internal/infrastructure/ai/import_structurer.go`:

```go
package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"market-backend/internal/domain"
)

type TextGenerator interface {
	GenerateText(ctx context.Context, systemPrompt string, userPrompt string, config domain.AIConfig) (string, error)
}

type ImportStructurer struct {
	generator TextGenerator
}

func NewImportStructurer() ImportStructurer {
	return NewImportStructurerWithAnalyzer(NewAnalyzerDispatcher())
}

func NewImportStructurerWithAnalyzer(generator TextGenerator) ImportStructurer {
	return ImportStructurer{generator: generator}
}

func (s ImportStructurer) Structure(ctx context.Context, ocrText string, config domain.AIConfig) ([]domain.ImportedHoldingDraft, error) {
	if strings.TrimSpace(ocrText) == "" {
		return []domain.ImportedHoldingDraft{}, nil
	}
	systemPrompt := `你是一个严格的信息抽取器。只输出 JSON 数组，不输出 Markdown、解释或代码块。`
	userPrompt := `请从下面的 OCR 文本中提取基金持仓。
每个元素字段为 name, amount, yesterday_gain, holding_gain, raw_text。
amount 是“金额”，不是昨日收益或持有收益；无法确定的收益字段省略；无法确定名称或金额的行不要输出。
OCR 文本:
` + ocrText

	report, err := s.generator.GenerateText(ctx, systemPrompt, userPrompt, config)
	if err != nil {
		return nil, err
	}
	var drafts []domain.ImportedHoldingDraft
	if err := json.Unmarshal([]byte(strings.TrimSpace(report)), &drafts); err != nil {
		return nil, fmt.Errorf("parse import JSON: %w", err)
	}
	return drafts, nil
}
```

- [ ] **Step 5: Run tests and commit**

Run:

```bash
cd backend
go test ./internal/infrastructure/ai -run 'ImportStructurer|AnalyzerDispatcher'
```

Expected: PASS.

Commit:

```bash
git add backend/internal/infrastructure/ai/dispatcher.go backend/internal/infrastructure/ai/openai_analyzer.go backend/internal/infrastructure/ai/acp_analyzer.go backend/internal/infrastructure/ai/import_structurer.go backend/internal/infrastructure/ai/import_structurer_test.go
git commit -m "feat: structure OCR holdings with AI"
```

---

### Task 4: Tencent OCR Adapter

**Files:**
- Modify: `backend/go.mod`
- Create: `backend/internal/infrastructure/ocr/tencent.go`
- Create: `backend/internal/infrastructure/ocr/tencent_test.go`
- Test: `backend/internal/infrastructure/ocr/tencent_test.go`

- [ ] **Step 1: Add SDK dependency**

Run:

```bash
cd backend
go get github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/ocr/v20181119
```

Expected: `go.mod` and `go.sum` include Tencent Cloud SDK modules.

- [ ] **Step 2: Write adapter construction test**

Create `backend/internal/infrastructure/ocr/tencent_test.go`:

```go
package ocr

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type fakeTencentClient struct {
	lines []string
	err   error
}

func (f fakeTencentClient) GeneralBasicOCR(context.Context, string) ([]string, error) {
	return f.lines, f.err
}

func TestTencentRecognizerDelegatesToClient(t *testing.T) {
	r := NewTencentRecognizerWithClient(fakeTencentClient{lines: []string{"金额", "1,503.04"}})
	lines, err := r.Recognize(context.Background(), application.RecognizeImageArgs{
		Image:  application.ImportImage{ContentType: "image/png", Bytes: []byte("png")},
		Config: domain.OCRConfig{Provider: domain.OCRProviderTencentCloud, SecretID: "sid", SecretKey: "skey"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[1] != "1,503.04" {
		t.Fatalf("unexpected lines: %+v", lines)
	}
}

func TestTencentRecognizerWrapsClientError(t *testing.T) {
	r := NewTencentRecognizerWithClient(fakeTencentClient{err: errors.New("remote failed")})
	_, err := r.Recognize(context.Background(), application.RecognizeImageArgs{
		Image:  application.ImportImage{ContentType: "image/jpeg", Bytes: []byte("jpg")},
		Config: domain.OCRConfig{Provider: domain.OCRProviderTencentCloud, SecretID: "sid", SecretKey: "skey"},
	})
	if err == nil {
		t.Fatal("expected error")
	}
}
```

- [ ] **Step 3: Implement adapter**

Create `backend/internal/infrastructure/ocr/tencent.go`:

```go
package ocr

import (
	"context"
	"encoding/base64"
	"fmt"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	tencentocr "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/ocr/v20181119"
)

type TencentClient interface {
	GeneralBasicOCR(ctx context.Context, imageBase64 string) ([]string, error)
}

type TencentRecognizer struct {
	client TencentClient
}

func NewTencentRecognizer() TencentRecognizer {
	return TencentRecognizer{}
}

func NewTencentRecognizerWithClient(client TencentClient) TencentRecognizer {
	return TencentRecognizer{client: client}
}

func (r TencentRecognizer) Recognize(ctx context.Context, args application.RecognizeImageArgs) ([]string, error) {
	if err := args.Config.Validate(); err != nil {
		return nil, err
	}
	imageBase64 := base64.StdEncoding.EncodeToString(args.Image.Bytes)
	client := r.client
	if client == nil {
		client = liveTencentClient{config: args.Config}
	}
	lines, err := client.GeneralBasicOCR(ctx, imageBase64)
	if err != nil {
		return nil, fmt.Errorf("tencent ocr: %w", err)
	}
	return lines, nil
}

type liveTencentClient struct {
	config domain.OCRConfig
}

func (c liveTencentClient) GeneralBasicOCR(ctx context.Context, imageBase64 string) ([]string, error) {
	credential := common.NewCredential(c.config.SecretID, c.config.SecretKey)
	clientProfile := profile.NewClientProfile()
	clientProfile.HttpProfile.Endpoint = "ocr.tencentcloudapi.com"
	client, err := tencentocr.NewClient(credential, c.config.NormalizedRegion(), clientProfile)
	if err != nil {
		return nil, err
	}
	request := tencentocr.NewGeneralBasicOCRRequest()
	request.ImageBase64 = common.StringPtr(imageBase64)
	response, err := client.GeneralBasicOCRWithContext(ctx, request)
	if err != nil {
		return nil, err
	}
	lines := make([]string, 0, len(response.Response.TextDetections))
	for _, detection := range response.Response.TextDetections {
		if detection != nil && detection.DetectedText != nil && *detection.DetectedText != "" {
			lines = append(lines, *detection.DetectedText)
		}
	}
	return lines, nil
}
```

- [ ] **Step 4: Run tests and commit**

Run:

```bash
cd backend
go test ./internal/infrastructure/ocr
```

Expected: PASS.

Commit:

```bash
git add backend/go.mod backend/go.sum backend/internal/infrastructure/ocr/tencent.go backend/internal/infrastructure/ocr/tencent_test.go
git commit -m "feat: add Tencent OCR adapter"
```

---

### Task 5: Fund Matcher

**Files:**
- Create: `backend/internal/infrastructure/marketdata/fund_searcher.go`
- Create: `backend/internal/infrastructure/marketdata/fund_searcher_test.go`
- Test: `backend/internal/infrastructure/marketdata/fund_searcher_test.go`

- [ ] **Step 1: Write scoring tests**

Create `backend/internal/infrastructure/marketdata/fund_searcher_test.go`:

```go
package marketdata

import "testing"

func TestFundMatchConfidence(t *testing.T) {
	if got := fundMatchConfidence("鹏华新能源汽车主题混合C", "鹏华新能源汽车主题混合C"); got < 0.99 {
		t.Fatalf("expected exact match confidence near 1, got %f", got)
	}
	if got := fundMatchConfidence("易方达全球成长精选混合(QDII)A", "易方达全球成长精选混合(QDII)C"); got < 0.7 || got >= 0.95 {
		t.Fatalf("expected share-class difference medium confidence, got %f", got)
	}
	if got := fundMatchConfidence("中欧医疗创新股票C", "天弘恒生科技ETF联接(QDII)C"); got >= 0.5 {
		t.Fatalf("expected unrelated low confidence, got %f", got)
	}
}
```

- [ ] **Step 2: Run tests to verify failure**

Run:

```bash
cd backend
go test ./internal/infrastructure/marketdata -run FundMatch
```

Expected: FAIL because `fundMatchConfidence` does not exist.

- [ ] **Step 3: Implement searcher and confidence**

Create `backend/internal/infrastructure/marketdata/fund_searcher.go`:

```go
package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"market-backend/internal/domain"

	"github.com/go-resty/resty/v2"
)

type FundSearcher struct {
	client *resty.Client
}

func NewFundSearcher(timeout time.Duration) FundSearcher {
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	return FundSearcher{client: resty.New().SetTimeout(timeout)}
}

func (s FundSearcher) Match(ctx context.Context, name string) ([]domain.FundMatchCandidate, error) {
	query := strings.TrimSpace(name)
	if query == "" {
		return []domain.FundMatchCandidate{}, nil
	}
	endpoint := "https://fundsuggest.eastmoney.com/FundSearch/api/FundSearchAPI.ashx?m=1&key=" + url.QueryEscape(query)
	resp, err := s.client.R().SetContext(ctx).Get(endpoint)
	if err != nil {
		return nil, fmt.Errorf("EastMoney fund search failed: %w", err)
	}
	if resp.StatusCode() >= httpStatusBadRequest {
		return nil, fmt.Errorf("EastMoney fund search returned status %d", resp.StatusCode())
	}
	var data eastMoneyFundSearchResponse
	if err := json.Unmarshal(resp.Body(), &data); err != nil {
		return nil, fmt.Errorf("EastMoney fund search parse failed: %w", err)
	}
	out := make([]domain.FundMatchCandidate, 0, len(data.Datas))
	for _, item := range data.Datas {
		confidence := fundMatchConfidence(query, item.Name)
		if confidence <= 0 {
			continue
		}
		out = append(out, domain.FundMatchCandidate{
			Code: item.Code, Name: item.Name, Source: "EastMoney", Confidence: confidence,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Confidence > out[j].Confidence
	})
	if len(out) > 5 {
		out = out[:5]
	}
	return out, nil
}

type eastMoneyFundSearchResponse struct {
	Datas []struct {
		Code string `json:"CODE"`
		Name string `json:"NAME"`
	} `json:"Datas"`
}

func fundMatchConfidence(query string, candidate string) float64 {
	q := normalizeFundName(query)
	c := normalizeFundName(candidate)
	if q == "" || c == "" {
		return 0
	}
	if q == c {
		return 1
	}
	qBase := stripShareClass(q)
	cBase := stripShareClass(c)
	if qBase != "" && qBase == cBase {
		return 0.82
	}
	if strings.Contains(c, q) || strings.Contains(q, c) {
		return 0.7
	}
	common := commonRunePrefix(q, c)
	minLen := min(utf8.RuneCountInString(q), utf8.RuneCountInString(c))
	if minLen == 0 {
		return 0
	}
	score := float64(common) / float64(minLen)
	if score < 0.5 {
		return 0
	}
	return score * 0.65
}

func normalizeFundName(value string) string {
	replacer := strings.NewReplacer(" ", "", "　", "", "-", "", "_", "")
	return strings.ToUpper(replacer.Replace(strings.TrimSpace(value)))
}

func stripShareClass(value string) string {
	re := regexp.MustCompile(`(A|B|C|E|I|Y)$`)
	return re.ReplaceAllString(value, "")
}

func commonRunePrefix(a string, b string) int {
	ar := []rune(a)
	br := []rune(b)
	n := min(len(ar), len(br))
	for i := 0; i < n; i++ {
		if ar[i] != br[i] {
			return i
		}
	}
	return n
}
```

- [ ] **Step 4: Run tests and commit**

Run:

```bash
cd backend
go test ./internal/infrastructure/marketdata -run FundMatch
```

Expected: PASS.

Commit:

```bash
git add backend/internal/infrastructure/marketdata/fund_searcher.go backend/internal/infrastructure/marketdata/fund_searcher_test.go
git commit -m "feat: match imported fund names"
```

---

### Task 6: Upload HTTP Endpoint and Wiring

**Files:**
- Create: `backend/internal/interfaces/http/handlers_portfolio_import.go`
- Create: `backend/internal/interfaces/http/handlers_portfolio_import_test.go`
- Modify: `backend/internal/interfaces/http/router.go`
- Modify: `backend/main.go`
- Test: `backend/internal/interfaces/http/handlers_portfolio_import_test.go`

- [ ] **Step 1: Write handler tests**

Create `backend/internal/interfaces/http/handlers_portfolio_import_test.go`:

```go
package httpapi

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type fakePortfolioImporter struct {
	got application.ImportImage
}

func (f *fakePortfolioImporter) ImportScreenshot(_ context.Context, args application.ImportPortfolioScreenshotArgs) (domain.PortfolioImportPreview, error) {
	f.got = args.Image
	return domain.PortfolioImportPreview{
		ID: "preview-1",
		Items: []domain.ImportedHoldingPreview{{
			Name: "鹏华新能源汽车主题混合C", Amount: 1503.04, RecommendedCode: "016067",
		}},
		OCRProvider: "tencent_cloud",
	}, nil
}

func TestPortfolioImportHandlerUploadScreenshot(t *testing.T) {
	gin.SetMode(gin.TestMode)
	importer := &fakePortfolioImporter{}
	router := gin.New()
	handler := NewPortfolioImportHandler(importer)
	router.POST("/api/portfolio-imports/screenshot", handler.UploadScreenshot)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("image", "holdings.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("png-bytes"))
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/portfolio-imports/screenshot", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	if importer.got.Filename != "holdings.png" || importer.got.ContentType != "image/png" {
		t.Fatalf("unexpected image: %+v", importer.got)
	}
}

func TestPortfolioImportHandlerRejectsMissingImage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler := NewPortfolioImportHandler(&fakePortfolioImporter{})
	router.POST("/api/portfolio-imports/screenshot", handler.UploadScreenshot)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/portfolio-imports/screenshot", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}
```

- [ ] **Step 2: Run tests to verify failure**

Run:

```bash
cd backend
go test ./internal/interfaces/http -run PortfolioImport
```

Expected: FAIL because handler types do not exist.

- [ ] **Step 3: Implement upload handler**

Create `backend/internal/interfaces/http/handlers_portfolio_import.go`:

```go
package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path"
	"strings"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type PortfolioImportUseCase interface {
	ImportScreenshot(ctx context.Context, args application.ImportPortfolioScreenshotArgs) (domain.PortfolioImportPreview, error)
}

type PortfolioImportHandler struct {
	importer PortfolioImportUseCase
}

func NewPortfolioImportHandler(importer PortfolioImportUseCase) PortfolioImportHandler {
	return PortfolioImportHandler{importer: importer}
}

func (h PortfolioImportHandler) UploadScreenshot(c *gin.Context) {
	file, err := c.FormFile("image")
	if err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "image is required")
		return
	}
	contentType := file.Header.Get("Content-Type")
	if contentType == "" {
		contentType = detectImageContentTypeFromFilename(file.Filename)
	}
	opened, err := file.Open()
	if err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	defer opened.Close()
	bytes, err := io.ReadAll(io.LimitReader(opened, (8<<20)+1))
	if err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	preview, err := h.importer.ImportScreenshot(c.Request.Context(), application.ImportPortfolioScreenshotArgs{
		Image: application.ImportImage{Filename: file.Filename, ContentType: contentType, Bytes: bytes},
	})
	if err != nil {
		writePortfolioImportError(c, err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

func writePortfolioImportError(c *gin.Context, err error) {
	if errors.Is(err, domain.ErrInvalidHolding) {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if errors.Is(err, domain.ErrInvalidOCRConfig) {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	writeError(c, http.StatusBadGateway, "UPSTREAM_ERROR", err.Error())
}

func detectImageContentTypeFromFilename(filename string) string {
	switch strings.ToLower(path.Ext(filename)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	default:
		return "application/octet-stream"
	}
}
```

- [ ] **Step 4: Register route and raise upload limit**

In `backend/internal/interfaces/http/router.go`, extend `RouterArgs`:

```go
PortfolioImportHandler PortfolioImportHandler
```

Change request-size middleware placement. Remove this global middleware from the top of `NewRouter`:

```go
router.Use(requestSizeLimit(1 << 20))
```

Register the upload route before applying the default 1MB API limit:

```go
api := router.Group("/api")
{
	api.POST("/portfolio-imports/screenshot", requestSizeLimit(8<<20), args.PortfolioImportHandler.UploadScreenshot)
	api.Use(requestSizeLimit(1 << 20))

	api.GET("/health", handler.Health)
	// keep the existing non-upload routes below this point
}
```

This keeps `/api/portfolio-imports/screenshot` at 8MB and keeps all existing non-upload API routes at 1MB.

- [ ] **Step 5: Wire main**

In `backend/main.go`, add imports:

```go
ocrinfra "market-backend/internal/infrastructure/ocr"
```

Create service after `marketProvider` and AI dispatcher setup:

```go
importService := application.NewPortfolioImportService(application.PortfolioImportServiceArgs{
	Config:     settingsService,
	OCR:        ocrinfra.NewTencentRecognizer(),
	Structurer: ai.NewImportStructurer(),
	Matcher:    marketdata.NewFundSearcher(10 * time.Second),
})
```

Pass handler into `RouterArgs`:

```go
PortfolioImportHandler: httpapi.NewPortfolioImportHandler(importService),
```

- [ ] **Step 6: Run tests and commit**

Run:

```bash
cd backend
go test ./internal/interfaces/http ./...
```

Expected: PASS.

Commit:

```bash
git add backend/internal/interfaces/http/handlers_portfolio_import.go backend/internal/interfaces/http/handlers_portfolio_import_test.go backend/internal/interfaces/http/router.go backend/main.go
git commit -m "feat: expose screenshot import endpoint"
```

---

### Task 7: Frontend API and Settings UI

**Files:**
- Modify: `frontend/src/lib/settings-api.ts`
- Modify: `frontend/src/lib/settings-api.test.ts`
- Create: `frontend/src/lib/portfolio-import-api.ts`
- Create: `frontend/src/lib/portfolio-import-api.test.ts`
- Modify: `frontend/src/pages/SettingsPage.tsx`
- Modify: `frontend/src/pages/SettingsPage.test.tsx`

- [ ] **Step 1: Extend settings API tests**

Add this test to `frontend/src/lib/settings-api.test.ts`:

```ts
it('PUT /settings sends partial ocr_config', async () => {
  mockedAxios.put.mockResolvedValueOnce({})
  const { updateSettings } = await import('./settings-api')
  await updateSettings({ ocr_config: { provider: 'tencent_cloud', secret_id: 'sid', secret_key: 'skey', region: 'ap-guangzhou' } })
  expect(mockedAxios.put).toHaveBeenCalledWith('/settings', {
    ocr_config: { provider: 'tencent_cloud', secret_id: 'sid', secret_key: 'skey', region: 'ap-guangzhou' },
  })
})
```

- [ ] **Step 2: Add upload API test**

Create `frontend/src/lib/portfolio-import-api.test.ts`:

```ts
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('portfolio-import-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => vi.clearAllMocks())

  it('uploads screenshot as multipart form data', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { id: 'preview-1', items: [], warnings: [], ocr_provider: 'tencent_cloud' } })
    const { importPortfolioScreenshot } = await import('./portfolio-import-api')
    const file = new File(['png'], 'holdings.png', { type: 'image/png' })
    const result = await importPortfolioScreenshot(file)
    expect(result.id).toBe('preview-1')
    expect(mockedAxios.post).toHaveBeenCalledWith('/portfolio-imports/screenshot', expect.any(FormData), {
      headers: { 'Content-Type': 'multipart/form-data' },
    })
  })
})
```

- [ ] **Step 3: Run tests to verify failure**

Run:

```bash
cd frontend
npm run test -- settings-api portfolio-import-api
```

Expected: FAIL because OCR types and import API do not exist.

- [ ] **Step 4: Implement frontend API types**

In `frontend/src/lib/settings-api.ts`, add:

```ts
export type OCRProvider = 'tencent_cloud'

export type OCRConfigView = {
  provider: OCRProvider
  secret_id: string
  secret_id_set: boolean
  secret_key: string
  secret_key_set: boolean
  region: string
}
```

Extend `SettingsView`:

```ts
ocr_config?: OCRConfigView
```

Extend `SettingsUpdate`:

```ts
ocr_config?: Partial<{
  provider: OCRProvider
  secret_id: string
  secret_key: string
  region: string
}>
```

Create `frontend/src/lib/portfolio-import-api.ts`:

```ts
import axios from 'axios'

const client = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 120_000,
})

export type FundMatchCandidate = {
  code: string
  name: string
  source: string
  confidence: number
}

export type ImportedHoldingPreview = {
  name: string
  amount: number
  yesterday_gain?: number
  holding_gain?: number
  recommended_code?: string
  match_confidence?: number
  candidates: FundMatchCandidate[]
  warnings: string[]
}

export type PortfolioImportPreview = {
  id: string
  items: ImportedHoldingPreview[]
  warnings: string[]
  ocr_provider: string
  generated_at?: string
}

export async function importPortfolioScreenshot(file: File): Promise<PortfolioImportPreview> {
  const form = new FormData()
  form.append('image', file)
  return (await client.post<PortfolioImportPreview>('/portfolio-imports/screenshot', form, {
    headers: { 'Content-Type': 'multipart/form-data' },
  })).data
}
```

- [ ] **Step 5: Add settings page OCR section**

In `frontend/src/pages/SettingsPage.tsx`, extend `formSchema` with a separate OCR schema:

```ts
const ocrFormSchema = z.object({
  provider: z.enum(['tencent_cloud']),
  secret_id: z.string(),
  secret_key: z.string(),
  region: z.string().min(1, '请输入地域'),
})

type OCRFormValues = z.infer<typeof ocrFormSchema>
```

Add form:

```ts
const ocrForm = useForm<OCRFormValues>({
  resolver: zodResolver(ocrFormSchema),
  values: data?.ocr_config
    ? {
        provider: data.ocr_config.provider,
        secret_id: '',
        secret_key: '',
        region: data.ocr_config.region || 'ap-guangzhou',
      }
    : undefined,
})
```

Add mutation:

```ts
const ocrMutation = useMutation({
  mutationFn: (values: OCRFormValues) =>
    updateSettings({
      ocr_config: {
        provider: values.provider,
        ...(values.secret_id ? { secret_id: values.secret_id } : {}),
        ...(values.secret_key ? { secret_key: values.secret_key } : {}),
        region: values.region,
      },
    }),
  onSuccess: () => queryClient.invalidateQueries({ queryKey: ['settings'] }),
})
```

Render a new card after system config:

```tsx
<Card>
  <CardHeader>
    <CardTitle>OCR 截图识别</CardTitle>
    <CardDescription>配置腾讯云 OCR，用于从持仓截图导入组合。密钥保存在后端，读取时脱敏。</CardDescription>
  </CardHeader>
  <CardContent>
    <form onSubmit={ocrForm.handleSubmit((values) => ocrMutation.mutate(values))} className="grid grid-cols-1 gap-4 md:grid-cols-2">
      <div className="space-y-2">
        <Label htmlFor="ocr_provider">OCR Provider</Label>
        <select id="ocr_provider" className="h-10 w-full rounded-md border border-input bg-background px-3 text-sm" {...ocrForm.register('provider')}>
          <option value="tencent_cloud">腾讯云 OCR</option>
        </select>
      </div>
      <div className="space-y-2">
        <Label htmlFor="ocr_region">Region</Label>
        <Input id="ocr_region" placeholder="ap-guangzhou" {...ocrForm.register('region')} />
      </div>
      <div className="space-y-2">
        <Label htmlFor="ocr_secret_id">Secret ID {data?.ocr_config?.secret_id_set && <span className="text-xs text-muted-foreground">(已配置)</span>}</Label>
        <Input id="ocr_secret_id" type="password" placeholder={data?.ocr_config?.secret_id_set ? '留空则不修改' : '请输入'} {...ocrForm.register('secret_id')} />
      </div>
      <div className="space-y-2">
        <Label htmlFor="ocr_secret_key">Secret Key {data?.ocr_config?.secret_key_set && <span className="text-xs text-muted-foreground">(已配置)</span>}</Label>
        <Input id="ocr_secret_key" type="password" placeholder={data?.ocr_config?.secret_key_set ? '留空则不修改' : '请输入'} {...ocrForm.register('secret_key')} />
      </div>
      <div className="md:col-span-2 flex items-center gap-3">
        <Button type="submit" disabled={ocrMutation.isPending}>{ocrMutation.isPending ? '保存中…' : '保存 OCR 配置'}</Button>
        {ocrMutation.isSuccess && <span className="text-sm text-emerald-600">已保存</span>}
        {ocrMutation.isError && <span className="text-sm text-destructive">保存失败</span>}
      </div>
    </form>
  </CardContent>
</Card>
```

- [ ] **Step 6: Run tests and commit**

Run:

```bash
cd frontend
npm run test -- settings-api portfolio-import-api SettingsPage
```

Expected: PASS.

Commit:

```bash
git add frontend/src/lib/settings-api.ts frontend/src/lib/settings-api.test.ts frontend/src/lib/portfolio-import-api.ts frontend/src/lib/portfolio-import-api.test.ts frontend/src/pages/SettingsPage.tsx frontend/src/pages/SettingsPage.test.tsx
git commit -m "feat: configure OCR in frontend"
```

---

### Task 8: Screenshot Import Confirmation UI

**Files:**
- Create: `frontend/src/components/PortfolioScreenshotImport.tsx`
- Create: `frontend/src/components/PortfolioScreenshotImport.test.tsx`
- Modify: `frontend/src/pages/PortfolioFormPage.tsx`
- Create or modify: `frontend/src/pages/PortfolioFormPage.test.tsx`

- [ ] **Step 1: Write component tests**

Create `frontend/src/components/PortfolioScreenshotImport.test.tsx`:

```tsx
import { describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { PortfolioScreenshotImport } from './PortfolioScreenshotImport'

vi.mock('@/lib/portfolio-import-api', () => ({
  importPortfolioScreenshot: vi.fn().mockResolvedValue({
    id: 'preview-1',
    items: [
      { name: '鹏华新能源汽车主题混合C', amount: 1503.04, recommended_code: '016067', match_confidence: 0.93, candidates: [], warnings: [], yesterday_gain: -26.25, holding_gain: -169.32 },
      { name: '中欧医疗创新股票C', amount: 974.05, recommended_code: '', match_confidence: 0, candidates: [], warnings: ['未匹配到代码'] },
    ],
    warnings: [],
    ocr_provider: 'tencent_cloud',
  }),
}))

describe('PortfolioScreenshotImport', () => {
  it('uploads and applies valid rows', async () => {
    const user = userEvent.setup()
    const onApply = vi.fn()
    render(<PortfolioScreenshotImport mode="create" onApply={onApply} />)

    const file = new File(['png'], 'holdings.png', { type: 'image/png' })
    await user.upload(screen.getByLabelText('上传截图'), file)
    expect(await screen.findByText('鹏华新能源汽车主题混合C')).toBeInTheDocument()
    await user.type(screen.getByLabelText('中欧医疗创新股票C 代码'), '006229')
    await user.click(screen.getByRole('button', { name: '应用到表单' }))

    expect(onApply).toHaveBeenCalledWith([
      { code: '016067', amount: 1503.04 },
      { code: '006229', amount: 974.05 },
    ], 'replace')
  })
})
```

- [ ] **Step 2: Run tests to verify failure**

Run:

```bash
cd frontend
npm run test -- PortfolioScreenshotImport
```

Expected: FAIL because the component does not exist.

- [ ] **Step 3: Implement confirmation component**

Create `frontend/src/components/PortfolioScreenshotImport.tsx`:

```tsx
import { useState } from 'react'
import { Upload, Trash2, Loader2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { importPortfolioScreenshot, type ImportedHoldingPreview } from '@/lib/portfolio-import-api'
import type { HoldingInput } from '@/lib/portfolio-api'

type DraftRow = ImportedHoldingPreview & { code: string; amountText: string }
type ApplyMode = 'append' | 'replace'

type Props = {
  mode: 'create' | 'edit'
  onApply: (holdings: HoldingInput[], mode: ApplyMode) => void
}

export function PortfolioScreenshotImport({ mode, onApply }: Props) {
  const [rows, setRows] = useState<DraftRow[]>([])
  const [warnings, setWarnings] = useState<string[]>([])
  const [error, setError] = useState('')
  const [isUploading, setIsUploading] = useState(false)

  const upload = async (file: File | undefined) => {
    if (!file) return
    setError('')
    setIsUploading(true)
    try {
      const preview = await importPortfolioScreenshot(file)
      setWarnings(preview.warnings ?? [])
      setRows(preview.items.map((item) => ({
        ...item,
        code: item.recommended_code ?? '',
        amountText: String(item.amount),
      })))
    } catch (err) {
      setError(err instanceof Error ? err.message : '截图导入失败')
    } finally {
      setIsUploading(false)
    }
  }

  const updateRow = (idx: number, patch: Partial<DraftRow>) => {
    setRows((current) => current.map((row, rowIdx) => (rowIdx === idx ? { ...row, ...patch } : row)))
  }

  const removeRow = (idx: number) => {
    setRows((current) => current.filter((_, rowIdx) => rowIdx !== idx))
  }

  const apply = (applyMode: ApplyMode) => {
    const holdings = rows
      .map((row) => ({ code: row.code.trim().toUpperCase(), amount: Number(row.amountText) }))
      .filter((row) => row.code && Number.isFinite(row.amount) && row.amount > 0)
    if (holdings.length === 0) {
      setError('请至少保留一条有效的代码和金额')
      return
    }
    onApply(holdings, applyMode)
  }

  return (
    <section className="space-y-3 rounded-lg border border-border p-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h3 className="text-sm font-semibold text-foreground">截图导入</h3>
          <p className="text-xs text-muted-foreground">收益数据仅用于核对，不会保存到组合。</p>
        </div>
        <label className="inline-flex cursor-pointer items-center gap-2 rounded-md border border-input px-3 py-2 text-sm font-medium hover:bg-accent">
          {isUploading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Upload className="h-4 w-4" />}
          上传截图
          <input
            aria-label="上传截图"
            type="file"
            accept="image/png,image/jpeg"
            className="sr-only"
            onChange={(event) => void upload(event.target.files?.[0])}
          />
        </label>
      </div>

      {warnings.map((warning) => <p key={warning} className="text-xs text-amber-600">{warning}</p>)}
      {error && <p className="text-sm text-destructive">{error}</p>}

      {rows.length > 0 && (
        <div className="space-y-2">
          {rows.map((row, idx) => (
            <div key={`${row.name}-${idx}`} className="grid grid-cols-1 gap-2 rounded-md border border-border p-3 md:grid-cols-[1.4fr_.8fr_.8fr_.8fr_40px]">
              <div>
                <div className="text-sm font-medium">{row.name}</div>
                <div className="text-xs text-muted-foreground">
                  昨日 {row.yesterday_gain ?? '-'} · 持有 {row.holding_gain ?? '-'}
                </div>
              </div>
              <Input
                aria-label={`${row.name} 代码`}
                value={row.code}
                placeholder="基金代码"
                onChange={(event) => updateRow(idx, { code: event.target.value })}
              />
              <Input
                aria-label={`${row.name} 金额`}
                value={row.amountText}
                onChange={(event) => updateRow(idx, { amountText: event.target.value })}
              />
              <div className="text-xs text-muted-foreground">
                置信度 {row.match_confidence ? `${Math.round(row.match_confidence * 100)}%` : '需确认'}
              </div>
              <Button type="button" variant="ghost" size="icon" onClick={() => removeRow(idx)} aria-label={`删除 ${row.name}`}>
                <Trash2 className="h-4 w-4" />
              </Button>
              {row.warnings?.map((warning) => <p key={warning} className="md:col-span-5 text-xs text-amber-600">{warning}</p>)}
            </div>
          ))}
          <div className="flex flex-wrap gap-2">
            {mode === 'edit' && <Button type="button" variant="outline" onClick={() => apply('append')}>追加到当前持仓</Button>}
            <Button type="button" onClick={() => apply('replace')}>{mode === 'edit' ? '覆盖当前持仓' : '应用到表单'}</Button>
          </div>
        </div>
      )}
    </section>
  )
}
```

- [ ] **Step 4: Integrate with portfolio form**

In `frontend/src/pages/PortfolioFormPage.tsx`, import:

```tsx
import { PortfolioScreenshotImport } from '@/components/PortfolioScreenshotImport'
```

Add helper inside `PortfolioForm`:

```tsx
const applyImportedHoldings = (imported: HoldingInput[], mode: 'append' | 'replace') => {
  if (mode === 'replace') {
    setHoldings(imported.map((h) => ({ code: h.code, amount: String(h.amount) })))
    return
  }
  setHoldings((current) => {
    const merged = new Map<string, number>()
    for (const h of current) {
      const code = h.code.trim().toUpperCase()
      const amount = Number(h.amount)
      if (code && Number.isFinite(amount) && amount > 0) merged.set(code, (merged.get(code) ?? 0) + amount)
    }
    for (const h of imported) {
      const code = h.code.trim().toUpperCase()
      merged.set(code, (merged.get(code) ?? 0) + h.amount)
    }
    return Array.from(merged.entries()).map(([code, amount]) => ({ code, amount: String(Number(amount.toFixed(2))) }))
  })
}
```

Render after the description field and before manual holdings:

```tsx
<PortfolioScreenshotImport mode={isEdit ? 'edit' : 'create'} onApply={applyImportedHoldings} />
```

- [ ] **Step 5: Run tests and commit**

Run:

```bash
cd frontend
npm run test -- PortfolioScreenshotImport PortfolioFormPage
```

Expected: PASS.

Commit:

```bash
git add frontend/src/components/PortfolioScreenshotImport.tsx frontend/src/components/PortfolioScreenshotImport.test.tsx frontend/src/pages/PortfolioFormPage.tsx frontend/src/pages/PortfolioFormPage.test.tsx
git commit -m "feat: import portfolio holdings from screenshot"
```

---

### Task 9: Documentation and Full Verification

**Files:**
- Modify: `README.md`
- Modify: `.env.example`

- [ ] **Step 1: Update README**

Add a subsection under `配置`:

```markdown
OCR 截图导入：

- 截图导入使用腾讯云 OCR。需要在「设置」页填写 Secret ID、Secret Key 和 Region（默认 `ap-guangzhou`）。
- OCR 密钥与 AI Key 一样保存在后端 SQLite 中，读取时脱敏。
- 上传图片只在请求内处理，不保存原图；截图中的昨日收益和持有收益只用于导入确认，不写入组合持仓。
```

Add a bullet under `组合与历史`:

```markdown
- 支持在新建/编辑组合时上传持仓截图，生成可确认的持仓草稿；确认后可覆盖或追加到当前组合。
```

- [ ] **Step 2: Update `.env.example`**

If `.env.example` already documents backend settings only by env vars, add a comment explaining OCR is configured in UI:

```dotenv
# OCR credentials are configured in the Settings page and stored in backend SQLite.
```

- [ ] **Step 3: Run backend verification**

Run:

```bash
cd backend
go test ./...
```

Expected: PASS.

- [ ] **Step 4: Run frontend verification**

Run:

```bash
cd frontend
npm run test
npm run lint
npm run build
```

Expected: all PASS.

- [ ] **Step 5: Optional local smoke test**

Run:

```bash
./start.sh
```

Expected: Frontend available at `http://localhost:5173`, backend health at `http://localhost:8000/api/health`.

Manual smoke flow:

1. Open Settings.
2. Save Tencent OCR config with a valid account.
3. Open new portfolio page.
4. Upload a holdings screenshot.
5. Confirm preview rows appear.
6. Fill any missing fund codes.
7. Apply to form.
8. Save portfolio.
9. Open saved portfolio detail and verify holdings use `code + amount`.

- [ ] **Step 6: Commit docs and final state**

Commit:

```bash
git add README.md .env.example
git commit -m "docs: document screenshot import"
```

Then show final status:

```bash
git status --short
```

Expected: no changes from this feature branch except unrelated pre-existing user changes.

---

## Self-Review

- Spec coverage: the plan covers Tencent Cloud OCR only, no local OCR, AI structuring, fund-name matching, preview-only backend behavior, settings secret masking, new/edit form integration, append/replace behavior, and收益字段仅预览不入库.
- Placeholder scan: no placeholder markers or open-ended implementation steps are intentionally left in the plan.
- Type consistency: `OCRConfig`, `RecognizeImageArgs`, `ImportPortfolioScreenshotArgs`, `PortfolioImportPreview`, frontend `PortfolioImportPreview`, and settings `ocr_config` use the same field names as the design spec.
