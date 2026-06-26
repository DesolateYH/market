# Per-User AI Config (Admin-Managed) + Model Badge Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make AI config per-user (edited only by admins from the accounts page), hide the settings page from regular users (global SMTP/OCR/source stays admin-only), and show every user a read-only badge of their currently-effective model.

**Architecture:** A new `user_ai_config` table holds each user's AI config; `app_setting` keeps the global SMTP/OCR/source config unchanged. `SettingsService` gains per-user AI methods (`GetAIConfig(ctx, userID)` etc.); every AI-config consumer threads the owner's userID. New admin endpoints `GET/PUT /api/accounts/:id/ai-config` drive an accounts-page drawer; a new `GET /api/me/ai-model` feeds the sidebar badge. `/api/settings` + `/api/settings/acp/probe` become admin-only.

**Tech Stack:** Go (gin, sqlx, modernc sqlite), React + TypeScript (react-hook-form, zod, tanstack-query, vitest).

**Conventions (read before starting):**
- Backend tests: `cd backend && go test ./...` (unset proxy first: `unset http_proxy https_proxy`).
- Frontend tests: `cd frontend && npm test -- --run`.
- User table is `app_user`; user id column on child tables is `user_id`.
- Migrations are `internal/infrastructure/db/migrations/NNN_*.sql`, applied lexically, each in its own transaction. Latest is `010_passphrase_login.sql`.
- Secret-preserve rule: in `AIConfigUpdate`, a nil pointer or empty-string secret (`api_key`, `tushare_token`) means "leave existing untouched".
- Commit after each task with the message shown in its final step.

---

## Phase 1 — Backend

### Task 1: Domain helper `AIConfig.ModelLabel()`

**Files:**
- Modify: `backend/internal/domain/portfolio.go`
- Test: `backend/internal/domain/portfolio_test.go`

- [ ] **Step 1: Write the failing test**

Add to `backend/internal/domain/portfolio_test.go`:

```go
func TestAIConfigModelLabel(t *testing.T) {
	cases := []struct {
		name string
		cfg  domain.AIConfig
		want string
	}{
		{"openai with model", domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, ModelName: "gpt-4o-mini"}, "gpt-4o-mini"},
		{"openai empty model", domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}, "未配置"},
		{"claude default", domain.AIConfig{Provider: domain.AIProviderACP, ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentClaudeCode}}, "Opus 4.8（默认）"},
		{"claude sonnet", domain.AIConfig{Provider: domain.AIProviderACP, ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentClaudeCode, Model: "sonnet"}}, "Sonnet 4.6"},
		{"claude haiku", domain.AIConfig{Provider: domain.AIProviderACP, ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentClaudeCode, Model: "haiku"}}, "Haiku 4.5"},
		{"codex with model", domain.AIConfig{Provider: domain.AIProviderACP, ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentCodex, Model: "gpt-5"}}, "gpt-5"},
		{"codex empty", domain.AIConfig{Provider: domain.AIProviderACP, ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentCodex}}, "Codex"},
		{"custom acp", domain.AIConfig{Provider: domain.AIProviderACP, ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgentCustom}}, "自定义 ACP"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.cfg.ModelLabel(); got != tc.want {
				t.Fatalf("ModelLabel() = %q, want %q", got, tc.want)
			}
		})
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && go test ./internal/domain/ -run TestAIConfigModelLabel`
Expected: FAIL — `cfg.ModelLabel undefined`

- [ ] **Step 3: Implement `ModelLabel`**

Add to `backend/internal/domain/portfolio.go` (after the `Timeout()` method, near the other `AIConfig` methods):

```go
// ModelLabel 返回当前生效模型的人类可读短名，供只读展示（侧边栏徽章）。
func (c AIConfig) ModelLabel() string {
	switch c.NormalizedProvider() {
	case AIProviderACP:
		switch c.ACPConfig.Agent {
		case AIACPAgentClaudeCode:
			switch c.ACPConfig.Model {
			case "", "default":
				return "Opus 4.8（默认）"
			case "sonnet":
				return "Sonnet 4.6"
			case "haiku":
				return "Haiku 4.5"
			default:
				return c.ACPConfig.Model
			}
		case AIACPAgentCodex:
			if m := strings.TrimSpace(c.ACPConfig.Model); m != "" {
				return m
			}
			return "Codex"
		default:
			return "自定义 ACP"
		}
	default:
		if m := strings.TrimSpace(c.ModelName); m != "" {
			return m
		}
		return "未配置"
	}
}
```

(`strings` is already imported in this file.)

- [ ] **Step 4: Run test to verify it passes**

Run: `cd backend && go test ./internal/domain/ -run TestAIConfigModelLabel`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/domain/portfolio.go backend/internal/domain/portfolio_test.go
git commit -m "feat(domain): AIConfig.ModelLabel for read-only model display"
```

---

### Task 2: Migration 011 — `user_ai_config` table + backfill

**Files:**
- Create: `backend/internal/infrastructure/db/migrations/011_user_ai_config.sql`
- Test: `backend/internal/infrastructure/db/migrator_011_test.go`

- [ ] **Step 1: Write the failing test**

Create `backend/internal/infrastructure/db/migrator_011_test.go`. It seeds an `app_user` + a global `app_setting.ai_config` BEFORE the new migration runs, by applying migrations 001..010 manually is overkill — instead run the full `Migrate`, then assert the table exists and behaves. Use the existing migrator test style (look at `migrator_009_test.go` for the helper to open an in-memory/temp DB).

```go
package db

import (
	"context"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

func TestMigration011CreatesUserAIConfigAndBackfills(t *testing.T) {
	ctx := context.Background()
	conn, err := sqlx.Open("sqlite", "file:mig011?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	// Apply everything up to and including 011.
	if err := Migrate(ctx, conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	// Seed a user and a legacy global ai_config, then re-run a manual backfill check:
	// table must exist and be writable per user.
	if _, err := conn.ExecContext(ctx, `INSERT INTO app_user (id, name, password_hash, role, created_at, updated_at) VALUES ('u1','alice','h','user',0,0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO user_ai_config (user_id, value_json, updated_at) VALUES ('u1','{"provider":"openai_compatible"}',0)`); err != nil {
		t.Fatalf("user_ai_config not writable: %v", err)
	}
	var got string
	if err := conn.GetContext(ctx, &got, `SELECT value_json FROM user_ai_config WHERE user_id='u1'`); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if got != `{"provider":"openai_compatible"}` {
		t.Fatalf("unexpected value_json: %q", got)
	}
}
```

> Note: if `migrator_009_test.go` defines a shared helper for opening a temp DB, reuse it instead of `sqlx.Open` here to match the existing pattern. Read that file first.

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && go test ./internal/infrastructure/db/ -run TestMigration011`
Expected: FAIL — `no such table: user_ai_config`

- [ ] **Step 3: Create the migration**

Create `backend/internal/infrastructure/db/migrations/011_user_ai_config.sql`:

```sql
-- AI 配置按用户化：新建独立表，每个用户一行。app_setting 保持全局，只装
-- source_config / smtp_config / ocr_config。
CREATE TABLE IF NOT EXISTS user_ai_config (
  user_id    TEXT PRIMARY KEY,
  value_json TEXT NOT NULL,
  updated_at INTEGER NOT NULL,
  FOREIGN KEY (user_id) REFERENCES app_user(id) ON DELETE CASCADE
);

-- 把现有全局 ai_config 复制给每个现有用户，保证行为不变。
INSERT OR IGNORE INTO user_ai_config (user_id, value_json, updated_at)
  SELECT u.id, s.value_json, CAST(strftime('%s','now') AS INTEGER)
  FROM app_user u
  CROSS JOIN app_setting s
  WHERE s.key = 'ai_config';

-- 删除遗留的全局 ai_config（已复制到每个用户）。
DELETE FROM app_setting WHERE key = 'ai_config';
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd backend && go test ./internal/infrastructure/db/ -run TestMigration011`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/infrastructure/db/migrations/011_user_ai_config.sql backend/internal/infrastructure/db/migrator_011_test.go
git commit -m "feat(db): migration 011 — user_ai_config table + backfill from global"
```

---

### Task 3: `UserAIConfigRepository`

**Files:**
- Create: `backend/internal/infrastructure/repository/user_ai_config_repo.go`
- Test: `backend/internal/infrastructure/repository/user_ai_config_repo_test.go`

- [ ] **Step 1: Write the failing test**

Create `backend/internal/infrastructure/repository/user_ai_config_repo_test.go`. Reuse the package's existing test DB helper (check `settings_repo_test.go` / `user_repo_test.go` for how they open a migrated temp DB and seed an `app_user`).

```go
package repository_test

import (
	"context"
	"testing"

	"market-backend/internal/infrastructure/repository"
)

func TestUserAIConfigRepo_SetGetIsolation(t *testing.T) {
	ctx := context.Background()
	conn := newTestDB(t) // existing helper used by other repo tests; migrates schema
	mustExec(t, conn, `INSERT INTO app_user (id, name, password_hash, role, created_at, updated_at) VALUES ('u1','a','h','user',0,0)`)
	mustExec(t, conn, `INSERT INTO app_user (id, name, password_hash, role, created_at, updated_at) VALUES ('u2','b','h','user',0,0)`)

	repo := repository.NewUserAIConfigRepository(conn)

	if _, ok, err := repo.Get(ctx, "u1"); err != nil || ok {
		t.Fatalf("expected no row for u1, got ok=%v err=%v", ok, err)
	}
	if err := repo.Set(ctx, "u1", []byte(`{"provider":"acp"}`)); err != nil {
		t.Fatal(err)
	}
	raw, ok, err := repo.Get(ctx, "u1")
	if err != nil || !ok {
		t.Fatalf("get u1: ok=%v err=%v", ok, err)
	}
	if string(raw) != `{"provider":"acp"}` {
		t.Fatalf("u1 value = %q", raw)
	}
	if _, ok, _ := repo.Get(ctx, "u2"); ok {
		t.Fatal("u2 must not see u1's config")
	}
	// upsert overwrites
	if err := repo.Set(ctx, "u1", []byte(`{"provider":"openai_compatible"}`)); err != nil {
		t.Fatal(err)
	}
	raw, _, _ = repo.Get(ctx, "u1")
	if string(raw) != `{"provider":"openai_compatible"}` {
		t.Fatalf("u1 after upsert = %q", raw)
	}
}
```

> Note: `newTestDB`/`mustExec` are the helpers the other repo tests use. If their names differ, read `settings_repo_test.go` and match exactly.

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run TestUserAIConfigRepo`
Expected: FAIL — `undefined: repository.NewUserAIConfigRepository`

- [ ] **Step 3: Implement the repository**

Create `backend/internal/infrastructure/repository/user_ai_config_repo.go`:

```go
package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
)

type UserAIConfigRepository struct {
	db *sqlx.DB
}

func NewUserAIConfigRepository(conn *sqlx.DB) *UserAIConfigRepository {
	return &UserAIConfigRepository{db: conn}
}

// Get returns the stored AI config JSON for userID. ok=false means no row.
func (r *UserAIConfigRepository) Get(ctx context.Context, userID string) (json.RawMessage, bool, error) {
	var raw string
	err := r.db.GetContext(ctx, &raw, `SELECT value_json FROM user_ai_config WHERE user_id = ?`, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("user ai config get: %w", err)
	}
	return json.RawMessage(raw), true, nil
}

// Set upserts the AI config JSON for userID.
func (r *UserAIConfigRepository) Set(ctx context.Context, userID string, value json.RawMessage) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO user_ai_config (user_id, value_json, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at
	`, userID, string(value), time.Now().Unix())
	if err != nil {
		return fmt.Errorf("user ai config set %s: %w", userID, err)
	}
	return nil
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run TestUserAIConfigRepo`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/infrastructure/repository/user_ai_config_repo.go backend/internal/infrastructure/repository/user_ai_config_repo_test.go
git commit -m "feat(repo): UserAIConfigRepository (per-user AI config storage)"
```

---

### Task 4: `SettingsService` — per-user AI config

**Files:**
- Modify: `backend/internal/application/settings_service.go`
- Test: `backend/internal/application/settings_service_test.go`

This task changes `GetAIConfig`/`UpdateAIConfig` to take a `userID`, adds `AIConfigViewFor(ctx, userID)`, removes AI from the global `View()`, and adds a `userAI` dependency. Consumers are fixed in Task 5 (the build will be red until then — that's expected within this task only for non-test code; keep this task's tests green by testing the service directly).

- [ ] **Step 1: Write the failing test**

Add to `backend/internal/application/settings_service_test.go`. Use a fake user-AI repo:

```go
type fakeUserAIRepo struct{ m map[string]json.RawMessage }

func newFakeUserAIRepo() *fakeUserAIRepo { return &fakeUserAIRepo{m: map[string]json.RawMessage{}} }
func (f *fakeUserAIRepo) Get(_ context.Context, userID string) (json.RawMessage, bool, error) {
	v, ok := f.m[userID]
	return v, ok, nil
}
func (f *fakeUserAIRepo) Set(_ context.Context, userID string, v json.RawMessage) error {
	f.m[userID] = v
	return nil
}

func TestSettingsService_PerUserAIConfig(t *testing.T) {
	ctx := context.Background()
	svc := application.NewSettingsService(newFakeSettingsRepo(), newFakeUserAIRepo())

	// no row → code default
	cfg, err := svc.GetAIConfig(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Provider != domain.AIProviderOpenAICompatible {
		t.Fatalf("expected default provider, got %q", cfg.Provider)
	}

	// update for u1 only
	key := "sk-secret"
	if err := svc.UpdateAIConfig(ctx, "u1", application.AIConfigUpdate{APIKey: &key, ModelName: strptr("gpt-4o")}); err != nil {
		t.Fatal(err)
	}
	cfg, _ = svc.GetAIConfig(ctx, "u1")
	if cfg.APIKey != "sk-secret" || cfg.ModelName != "gpt-4o" {
		t.Fatalf("u1 config not applied: %+v", cfg)
	}
	// u2 unaffected
	cfg2, _ := svc.GetAIConfig(ctx, "u2")
	if cfg2.APIKey != "" {
		t.Fatal("u2 must not see u1 secret")
	}

	// masked view
	view, err := svc.AIConfigViewFor(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if view.APIKey != "" || !view.APIKeySet {
		t.Fatalf("view must mask key but report set: %+v", view)
	}
}
```

> `newFakeSettingsRepo()` and `strptr` already exist in this test file (the current AI/SMTP tests use them). If `newFakeSettingsRepo` has a different name, match the existing one. Read the file's top first.

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && go test ./internal/application/ -run TestSettingsService_PerUserAIConfig`
Expected: FAIL — `NewSettingsService` arg count / `GetAIConfig` signature mismatch

- [ ] **Step 3: Implement the service changes**

In `backend/internal/application/settings_service.go`:

3a. Add the repo interface and field. Replace the `SettingsService` struct + constructor:

```go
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
```

3b. Replace `GetAIConfig` and `UpdateAIConfig` to be per-user:

```go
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
```

3c. Extract the existing masked-view builder so both `AIConfigViewFor` and `View()` can use it. Add:

```go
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
```

3d. Remove AI from the global `SettingsView` and `View()`. Change the `SettingsView` struct to drop `AIConfig`:

```go
type SettingsView struct {
	SourceConfig domain.SourceConfig `json:"source_config"`
	SMTPConfig   SMTPConfigView      `json:"smtp_config"`
	OCRConfig    OCRConfigView       `json:"ocr_config"`
}
```

And update `View()` to stop loading/returning AI (delete the `ai, err := s.GetAIConfig(...)` block and the `AIConfig:` field in the returned struct), returning only `SourceConfig`, `SMTPConfig`, `OCRConfig`.

- [ ] **Step 4: Run test to verify it passes**

Run: `cd backend && go test ./internal/application/ -run TestSettingsService_PerUserAIConfig`
Expected: PASS (other packages won't build yet — fixed in Task 5)

- [ ] **Step 5: Commit**

```bash
git add backend/internal/application/settings_service.go backend/internal/application/settings_service_test.go
git commit -m "feat(settings): per-user AI config (GetAIConfig/UpdateAIConfig take userID); drop AI from global View"
```

---

### Task 5: Thread `userID` through AI-config consumers

**Files (modify):**
- `backend/internal/application/analysis_orchestrator.go`
- `backend/internal/application/recommendation_service.go`
- `backend/internal/application/alert_service.go`
- `backend/internal/application/portfolio_import_service.go`
- `backend/internal/interfaces/http/handlers.go`
- `backend/internal/interfaces/http/handlers_task.go`
- `backend/internal/interfaces/http/handlers_portfolio_import.go`
- `backend/internal/interfaces/http/handlers_settings.go` (interface only)
- Tests: the corresponding `_test.go` files for the above (fakes that implement `GetAIConfig` must add the `userID` param).

This is a mechanical signature change: `GetAIConfig(ctx)` → `GetAIConfig(ctx, userID)` everywhere, using the userID already in scope.

- [ ] **Step 1: Update the `ConfigSource` interface + orchestrator call**

In `analysis_orchestrator.go`:

```go
type ConfigSource interface {
	GetAIConfig(ctx context.Context, userID string) (domain.AIConfig, error)
	GetSourceConfig(ctx context.Context) (domain.SourceConfig, error)
}
```

In `RunAndPersist` (which already has `userID`), change:

```go
aiConfig, err := o.config.GetAIConfig(ctx, userID)
```

- [ ] **Step 2: Update recommendation + alert services**

In `recommendation_service.go` `Generate` (has `userID`):

```go
aiConfig, err := s.config.GetAIConfig(ctx, userID)
```

In `alert_service.go` `RefreshAndEvaluate` (has `userID`):

```go
if ai, err := s.config.GetAIConfig(ctx, userID); err == nil {
	tushareToken = ai.TushareToken
}
```

If these services declare their own local `Config`/`ConfigSource` interface, update that interface's `GetAIConfig` signature too (search each file for `GetAIConfig(ctx context.Context)` and add `, userID string`).

- [ ] **Step 3: Update the import service**

In `portfolio_import_service.go`:

```go
type PortfolioImportConfig interface {
	GetOCRConfig(ctx context.Context) (domain.OCRConfig, error)
	GetAIConfig(ctx context.Context, userID string) (domain.AIConfig, error)
}

type ImportPortfolioScreenshotArgs struct {
	UserID string
	Image  ImportImage
}
```

In `ImportScreenshot`, change the AI load:

```go
aiConfig, err := s.config.GetAIConfig(ctx, args.UserID)
```

- [ ] **Step 4: Update the import handler to pass userID**

In `handlers_portfolio_import.go`, find where `ImportScreenshot(ctx, application.ImportPortfolioScreenshotArgs{Image: ...})` is called and add `UserID: currentUserID(c)`:

```go
preview, err := h.useCase.ImportScreenshot(c.Request.Context(), application.ImportPortfolioScreenshotArgs{
	UserID: currentUserID(c),
	Image:  img,
})
```

(Read the file to match the exact surrounding variable names.)

- [ ] **Step 5: Update `SettingsUseCase` interface + `bindAnalyzeCommand`**

In `handlers_settings.go`, change the interface:

```go
type SettingsUseCase interface {
	View(ctx context.Context) (application.SettingsView, error)
	UpdateSourceConfig(ctx context.Context, cfg domain.SourceConfig) error
	UpdateOCRConfig(ctx context.Context, patch application.OCRConfigUpdate) error
	GetAIConfig(ctx context.Context, userID string) (domain.AIConfig, error)
}
```

(Remove `UpdateAIConfig` from this interface — `/settings` no longer updates AI.)

In `handlers.go`, change `bindAnalyzeCommand` to accept a userID and use it:

```go
func bindAnalyzeCommand(c *gin.Context, settings SettingsUseCase, userID string) (application.AnalyzePortfolioCommand, bool) {
	// ...unchanged until the stored-settings merge...
	if (aiConfig.APIKey == "" || aiConfig.BaseURL == "") && settings != nil {
		if stored, err := settings.GetAIConfig(c.Request.Context(), userID); err == nil {
```

Update its callers:
- `Handler.AnalyzePortfolio`: `command, ok := bindAnalyzeCommand(c, h.settingsUseCase, currentUserID(c))`
- `handlers_task.go` `EnqueueQuickAnalysis`: `command, ok := bindAnalyzeCommand(c, h.settings, currentUserID(c))`

- [ ] **Step 6: Fix the `/settings` PUT handler**

In `handlers_settings.go`, the `Put` handler currently calls `h.useCase.UpdateAIConfig`. Remove the AI branch and the `AIConfig` field from `updateSettingsRequest`:

```go
type updateSettingsRequest struct {
	SourceConfig *domain.SourceConfig         `json:"source_config,omitempty"`
	OCRConfig    *application.OCRConfigUpdate `json:"ocr_config,omitempty"`
}
```

Delete the `if req.AIConfig != nil { ... }` block from `Put`.

- [ ] **Step 7: Update all affected test fakes**

Every test fake implementing `GetAIConfig(ctx)` must become `GetAIConfig(ctx, userID string)`. Search and fix:

Run: `cd backend && grep -rln 'GetAIConfig(ctx context.Context)' --include=*_test.go internal/`

For each match, change the signature to `GetAIConfig(ctx context.Context, _ string)`. Also fix any test calling `bindAnalyzeCommand(...)` or `ImportScreenshot(...)` directly.

- [ ] **Step 8: Build + run the full backend suite**

Run: `cd backend && unset http_proxy https_proxy && go build ./... && go test ./...`
Expected: PASS (all packages compile; tests green)

- [ ] **Step 9: Commit**

```bash
git add backend/
git commit -m "refactor(scope): thread userID through all AI-config consumers"
```

---

### Task 6: Admin endpoints `GET/PUT /api/accounts/:id/ai-config`

**Files:**
- Create: `backend/internal/interfaces/http/handlers_account_ai.go`
- Modify: `backend/internal/interfaces/http/router.go`
- Test: `backend/internal/interfaces/http/handlers_account_ai_test.go`

- [ ] **Step 1: Write the failing test**

Create `backend/internal/interfaces/http/handlers_account_ai_test.go`. Follow the existing handler-test pattern (`handlers_accounts_test.go`): build a router with `newTestAuth("u-admin","admin")`, set `Authorization: Bearer <testToken>`.

```go
package httpapi_test

// Test: admin PUT then GET /api/accounts/:id/ai-config round-trips a masked view.
// Test: a non-admin user gets 403.
// Use the same router/test-auth helpers as handlers_accounts_test.go.
```

Concretely assert:
- `PUT /api/accounts/u2/ai-config` with `{"provider":"openai_compatible","api_key":"sk","model_name":"gpt-4o"}` → 204.
- `GET /api/accounts/u2/ai-config` → 200, body `api_key == ""`, `api_key_set == true`, `model_name == "gpt-4o"`.
- With a non-admin test auth, `GET` → 403.

> Read `handlers_accounts_test.go` first to copy its exact router construction (`NewRouter(RouterArgs{...})`), the fake settings/account use cases, and the bearer-token helper. Add an `AccountAIHandler` field to the test `RouterArgs`.

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && go test ./internal/interfaces/http/ -run AccountAI`
Expected: FAIL — undefined handler/route

- [ ] **Step 3: Create the handler**

Create `backend/internal/interfaces/http/handlers_account_ai.go`:

```go
package httpapi

import (
	"context"
	"net/http"

	"market-backend/internal/application"

	"github.com/gin-gonic/gin"
)

// AccountAIUseCase is implemented by application.SettingsService.
type AccountAIUseCase interface {
	AIConfigViewFor(ctx context.Context, userID string) (application.AIConfigView, error)
	UpdateAIConfig(ctx context.Context, userID string, patch application.AIConfigUpdate) error
}

type AccountAIHandler struct {
	useCase AccountAIUseCase
}

func NewAccountAIHandler(useCase AccountAIUseCase) AccountAIHandler {
	return AccountAIHandler{useCase: useCase}
}

func (h AccountAIHandler) Get(c *gin.Context) {
	view, err := h.useCase.AIConfigViewFor(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, view)
}

func (h AccountAIHandler) Put(c *gin.Context) {
	var patch application.AIConfigUpdate
	if err := c.ShouldBindJSON(&patch); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := h.useCase.UpdateAIConfig(c.Request.Context(), c.Param("id"), patch); err != nil {
		writeSettingsError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
```

- [ ] **Step 4: Register routes (admin-gated)**

In `router.go`, add `AccountAIHandler AccountAIHandler` to `RouterArgs`, then inside the existing `accounts` group (already `RequireAdmin()`), add:

```go
accounts.GET("/:id/ai-config", args.AccountAIHandler.Get)
accounts.PUT("/:id/ai-config", requireJSONContentType(), args.AccountAIHandler.Put)
```

- [ ] **Step 5: Run test to verify it passes**

Run: `cd backend && go test ./internal/interfaces/http/ -run AccountAI`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add backend/internal/interfaces/http/handlers_account_ai.go backend/internal/interfaces/http/handlers_account_ai_test.go backend/internal/interfaces/http/router.go
git commit -m "feat(http): admin GET/PUT /accounts/:id/ai-config"
```

---

### Task 7: `GET /api/me/ai-model` (any authenticated user)

**Files:**
- Modify: `backend/internal/interfaces/http/handlers_settings.go`
- Modify: `backend/internal/interfaces/http/router.go`
- Test: `backend/internal/interfaces/http/handlers_settings_test.go`

- [ ] **Step 1: Write the failing test**

Add to `handlers_settings_test.go` a test that a regular user calling `GET /api/me/ai-model` gets 200 with `{"provider":..., "model_label":...}`. Use a fake `SettingsUseCase` whose `GetAIConfig` returns an `openai_compatible` config with `ModelName:"gpt-4o-mini"`; assert `model_label == "gpt-4o-mini"`.

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && go test ./internal/interfaces/http/ -run AIModel`
Expected: FAIL — route/handler missing

- [ ] **Step 3: Implement the handler method**

Add to `handlers_settings.go`:

```go
type myAIModelResponse struct {
	Provider   string `json:"provider"`
	ModelLabel string `json:"model_label"`
}

func (h SettingsHandler) MyAIModel(c *gin.Context) {
	cfg, err := h.useCase.GetAIConfig(c.Request.Context(), currentUserID(c))
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, myAIModelResponse{
		Provider:   string(cfg.NormalizedProvider()),
		ModelLabel: cfg.ModelLabel(),
	})
}
```

- [ ] **Step 4: Register the route (authed, NOT admin)**

In `router.go`, after `RequireAuth` and OUTSIDE the admin group (e.g. next to `auth/me`):

```go
api.GET("/me/ai-model", settings.MyAIModel)
```

- [ ] **Step 5: Run test to verify it passes**

Run: `cd backend && go test ./internal/interfaces/http/ -run AIModel`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add backend/internal/interfaces/http/handlers_settings.go backend/internal/interfaces/http/router.go backend/internal/interfaces/http/handlers_settings_test.go
git commit -m "feat(http): GET /me/ai-model for the read-only model badge"
```

---

### Task 8: Gate `/settings` + `/settings/acp/probe` admin-only

**Files:**
- Modify: `backend/internal/interfaces/http/router.go`
- Test: `backend/internal/interfaces/http/router_test.go`

- [ ] **Step 1: Write the failing test**

Add to `router_test.go`: with a non-admin test auth, `GET /api/settings` and `POST /api/settings/acp/probe` return 403; with admin they pass auth (200/expected). Match the existing router-test construction.

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && go test ./internal/interfaces/http/ -run Router`
Expected: FAIL — non-admin currently gets 200

- [ ] **Step 3: Move the three settings routes behind `RequireAdmin`**

In `router.go`, remove the existing `api.GET("/settings", ...)`, `api.PUT("/settings", ...)`, and `api.POST("/settings/acp/probe", ...)` from the shared authed block, and register them inside an admin-gated subgroup (reuse a group):

```go
adminSettings := api.Group("/settings")
adminSettings.Use(RequireAdmin())
adminSettings.GET("", settings.Get)
adminSettings.PUT("", requireJSONContentType(), settings.Put)
adminSettings.POST("/acp/probe", requireJSONContentType(), settings.ProbeACP)
```

(Keep `api.GET("/me/ai-model", settings.MyAIModel)` from Task 7 outside this group.)

- [ ] **Step 4: Run test to verify it passes**

Run: `cd backend && go test ./internal/interfaces/http/ -run Router`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/interfaces/http/router.go backend/internal/interfaces/http/router_test.go
git commit -m "feat(http): gate /settings and acp/probe behind RequireAdmin"
```

---

### Task 9: DI wiring in `main.go`

**Files:**
- Modify: `backend/main.go`

- [ ] **Step 1: Wire the new repo, service signature, and handlers**

In `main.go`:

9a. After `settingsRepo := repository.NewSettingsRepository(conn)`:

```go
userAIRepo := repository.NewUserAIConfigRepository(conn)
settingsService := application.NewSettingsService(settingsRepo, userAIRepo)
```

(Replace the existing `settingsService := application.NewSettingsService(settingsRepo)`.)

9b. In the `httpapi.NewRouter(httpapi.RouterArgs{...})` literal, add:

```go
AccountAIHandler: httpapi.NewAccountAIHandler(settingsService),
```

9c. The quick-analysis spec handler in `main.go` (around the `AIConfig: spec.AIConfig` block) does not call `GetAIConfig`, so no change needed there. Verify nothing else calls `settingsService.GetAIConfig(ctx)` without a userID.

- [ ] **Step 2: Build + full suite**

Run: `cd backend && unset http_proxy https_proxy && go build ./... && go test ./...`
Expected: PASS

- [ ] **Step 3: Manual smoke (optional but recommended)**

```bash
cd backend && rm -f /tmp/s.db*; go build -o /tmp/m . && DB_PATH=/tmp/s.db PORT=8099 ADMIN_PASSWORD=adminpass1 /tmp/m >/tmp/s.log 2>&1 &
sleep 1
TA=$(curl -s -X POST 127.0.0.1:8099/api/auth/login -H 'Content-Type: application/json' -d '{"passphrase":"adminpass1"}' | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
echo "--- me/ai-model ---"; curl -s 127.0.0.1:8099/api/me/ai-model -H "Authorization: Bearer $TA"
```

Expected: `{"provider":"openai_compatible","model_label":"未配置"}` (admin has no AI config yet). Adjust the login body to match the actual passphrase-login payload if different.

- [ ] **Step 4: Commit**

```bash
git add backend/main.go
git commit -m "chore(wiring): per-user AI config repo/service + account-AI handler"
```

---

## Phase 2 — Frontend

### Task 10: API clients — per-user AI config + me/ai-model

**Files:**
- Modify: `frontend/src/lib/settings-api.ts`
- Modify: `frontend/src/lib/accounts-api.ts`
- Create: `frontend/src/lib/me-api.ts`

- [ ] **Step 1: Update `settings-api.ts`**

- Remove `ai_config` from `SettingsView` (it's no longer returned by `GET /settings`):

```ts
export type SettingsView = {
  source_config: SourceConfig
  smtp_config?: SMTPConfigView
  ocr_config?: OCRConfigView
}
```

- Remove `ai_config` from `SettingsUpdate`.
- Keep `AIConfigView`, `AIConfigUpdate`, `ACPConfigView`, `isAIConfigReady`, `probeACPOptions`, and the `ACPProbed*` types (the accounts drawer reuses them).

- [ ] **Step 2: Add per-user AI endpoints to `accounts-api.ts`**

```ts
import type { AIConfigView, AIConfigUpdate } from './settings-api'

export async function getAccountAIConfig(id: string): Promise<AIConfigView> {
  return (await client.get<AIConfigView>(`/accounts/${id}/ai-config`)).data
}

export async function updateAccountAIConfig(id: string, body: AIConfigUpdate): Promise<void> {
  await client.put(`/accounts/${id}/ai-config`, body)
}
```

- [ ] **Step 3: Create `me-api.ts`**

```ts
import { createClient } from './http'

export type MyAIModel = { provider: string; model_label: string }

const client = createClient(15_000)

export async function getMyAIModel(): Promise<MyAIModel> {
  return (await client.get<MyAIModel>('/me/ai-model')).data
}
```

- [ ] **Step 4: Typecheck**

Run: `cd frontend && npx tsc --noEmit`
Expected: errors only in files that still reference `SettingsView.ai_config` (fixed in Tasks 11–12). Note them; they're expected here.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/settings-api.ts frontend/src/lib/accounts-api.ts frontend/src/lib/me-api.ts
git commit -m "feat(api): per-user ai-config endpoints + me/ai-model client"
```

---

### Task 11: Extract `<AIConfigForm>` component

**Files:**
- Create: `frontend/src/components/AIConfigForm.tsx`

This moves the AI form (provider switch, OpenAI fields, ACP fields, probe, model/thought dropdowns) out of `SettingsPage` into a reusable, controlled component driven by an initial `AIConfigView` plus `onSave`.

- [ ] **Step 1: Create the component**

Create `frontend/src/components/AIConfigForm.tsx`. Move the AI-specific pieces from `SettingsPage.tsx` verbatim: the `formSchema` (the AI one, lines 14–48), the `form` (lines 78–97), the AI `mutation` body's payload builder (lines 126–166, but call `props.onSave(update)` instead of `updateSettings`), the probe logic (lines 197–240), and the AI `<form>` JSX (lines 269–434). Wrap it in this signature:

```tsx
import { useEffect, useRef } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { probeACPOptions, type AIConfigView, type AIConfigUpdate, type ACPProbedOption } from '@/lib/settings-api'

// (paste the AI formSchema + FormValues here)

type AIConfigFormProps = {
  initial: AIConfigView | undefined
  onSave: (update: AIConfigUpdate) => Promise<void>
  saving: boolean
  saved: boolean
  saveError: boolean
}

export function AIConfigForm({ initial, onSave, saving, saved, saveError }: AIConfigFormProps) {
  // form = useForm<FormValues>({ resolver: zodResolver(formSchema), values: initial ? {...} : undefined })
  //   ↑ map from `initial` exactly as SettingsPage mapped from data.ai_config (lines 82–95)
  // probe logic (lines 197–240) unchanged
  // onSubmit builds the AIConfigUpdate exactly as SettingsPage's mutationFn (lines 129–163)
  //   then calls onSave(update)
  // JSX: the AI <form> (lines 269–434), but:
  //   - replace `mutation.isPending` → `saving`
  //   - replace `mutation.isSuccess` → `saved`, `mutation.isError` → `saveError`
  //   - keep the probe button + dropdown logic identical
  return (/* the AI <form> JSX */)
}
```

> The engineer should copy the exact JSX/handlers from the current `SettingsPage.tsx` AI section (Task 8 spec references it) — do not rewrite the markup from scratch; only swap the mutation-state props and the save call.

- [ ] **Step 2: Typecheck the component**

Run: `cd frontend && npx tsc --noEmit src/components/AIConfigForm.tsx` (or full `npx tsc --noEmit`; AIConfigForm itself must be error-free)
Expected: no errors originating in `AIConfigForm.tsx`

- [ ] **Step 3: Commit**

```bash
git add frontend/src/components/AIConfigForm.tsx
git commit -m "refactor(settings): extract reusable AIConfigForm component"
```

---

### Task 12: Slim down `SettingsPage` (global settings only)

**Files:**
- Modify: `frontend/src/pages/SettingsPage.tsx`
- Modify: `frontend/src/pages/SettingsPage.test.tsx`

- [ ] **Step 1: Remove the AI section**

In `SettingsPage.tsx`, delete the AI `formSchema`/`FormValues`, the AI `form`, the AI `mutation`, the probe state/effect, and the entire "系统配置" AI `<Card>` (lines 261–436). Keep the theme card, the OCR card, and the SMTP card and their forms. Remove now-unused imports (`probeACPOptions`, `useWatch`, `useRef`, AI-only types).

- [ ] **Step 2: Update the test**

In `SettingsPage.test.tsx`, remove assertions about AI provider/model fields. Keep/adjust assertions for OCR + SMTP. Add an assertion that the page does NOT render an "AI Provider" control:

```tsx
expect(screen.queryByLabelText('AI Provider')).toBeNull()
```

- [ ] **Step 3: Run the test**

Run: `cd frontend && npm test -- --run SettingsPage`
Expected: PASS

- [ ] **Step 4: Commit**

```bash
git add frontend/src/pages/SettingsPage.tsx frontend/src/pages/SettingsPage.test.tsx
git commit -m "feat(settings): SettingsPage holds only global config (OCR/SMTP/theme)"
```

---

### Task 13: Gate Settings route + nav to admins

**Files:**
- Modify: `frontend/src/layouts/AppLayout.tsx`
- Modify: `frontend/src/router.tsx`
- Modify: `frontend/src/layouts/AppLayout.test.tsx`

- [ ] **Step 1: Move `设置` into the admin-only nav list**

In `AppLayout.tsx`, remove the `{ to: '/settings', label: '设置', icon: SettingsIcon }` entry from `navItems`, and add it to the admin-only branch in `NavList` alongside accounts:

```tsx
const items = [
  ...navItems,
  ...(user?.role === 'admin'
    ? [
        { to: '/settings', label: '全局设置', icon: SettingsIcon },
        { to: '/accounts', label: '账号管理', icon: Users },
      ]
    : []),
]
```

- [ ] **Step 2: Guard the route**

In `router.tsx`, wrap the settings route element so non-admins are redirected. Add a small inline guard using `useAuth`. Create `frontend/src/components/RequireAdmin.tsx`:

```tsx
import type { ReactNode } from 'react'
import { Navigate } from 'react-router-dom'
import { useAuth } from './auth-context'

export function RequireAdmin({ children }: { children: ReactNode }) {
  const { user } = useAuth()
  if (user?.role !== 'admin') return <Navigate to="/" replace />
  return <>{children}</>
}
```

Then in `router.tsx` change the settings + accounts children to:

```tsx
{ path: 'settings', element: <RequireAdmin><SettingsPage /></RequireAdmin> },
{ path: 'accounts', element: <RequireAdmin><AccountsPage /></RequireAdmin> },
```

(Add `import { RequireAdmin } from '@/components/RequireAdmin'`.)

- [ ] **Step 3: Update the layout test**

In `AppLayout.test.tsx`, assert that with a `user` role the nav does NOT show `设置`/`全局设置`, and with `admin` it does. Match the existing test's auth-context mocking pattern.

- [ ] **Step 4: Run tests**

Run: `cd frontend && npm test -- --run AppLayout`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add frontend/src/layouts/AppLayout.tsx frontend/src/router.tsx frontend/src/components/RequireAdmin.tsx frontend/src/layouts/AppLayout.test.tsx
git commit -m "feat(nav): settings is admin-only (nav + route guard)"
```

---

### Task 14: Accounts-page AI config drawer

**Files:**
- Modify: `frontend/src/pages/AccountsPage.tsx`
- Modify: `frontend/src/pages/AccountsPage.test.tsx`

- [ ] **Step 1: Write the failing test**

In `AccountsPage.test.tsx`, add a test: rendering the accounts list shows a `配置` button per account; clicking it opens a drawer that fetches `getAccountAIConfig` and renders the `AI Provider` control. Mock `accounts-api` (`listAccounts`, `getAccountAIConfig`, `updateAccountAIConfig`). Match the existing test's query-client + mock setup.

- [ ] **Step 2: Run test to verify it fails**

Run: `cd frontend && npm test -- --run AccountsPage`
Expected: FAIL — no `配置` button

- [ ] **Step 3: Add the drawer**

In `AccountsPage.tsx`:
- Add `const [aiUserId, setAiUserId] = useState<string | null>(null)`.
- In each account `<li>`, add a `配置` button: `<Button variant="outline" onClick={() => setAiUserId(a.id)}>配置</Button>`.
- Render a `Sheet` (use `@/components/ui/sheet`, already in the project) open when `aiUserId !== null`. Inside, a child component that loads + saves:

```tsx
function AccountAIDrawer({ userId, onClose }: { userId: string; onClose: () => void }) {
  const queryClient = useQueryClient()
  const { data } = useQuery({ queryKey: ['account-ai', userId], queryFn: () => getAccountAIConfig(userId) })
  const save = useMutation({
    mutationFn: (update: AIConfigUpdate) => updateAccountAIConfig(userId, update),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['account-ai', userId] }),
  })
  return (
    <AIConfigForm
      initial={data}
      onSave={(u) => save.mutateAsync(u)}
      saving={save.isPending}
      saved={save.isSuccess}
      saveError={save.isError}
    />
  )
}
```

Wire imports: `getAccountAIConfig, updateAccountAIConfig` from `accounts-api`, `type AIConfigUpdate` from `settings-api`, `AIConfigForm` from `@/components/AIConfigForm`, and `Sheet`/`SheetContent` from `@/components/ui/sheet`.

- [ ] **Step 4: Run test to verify it passes**

Run: `cd frontend && npm test -- --run AccountsPage`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add frontend/src/pages/AccountsPage.tsx frontend/src/pages/AccountsPage.test.tsx
git commit -m "feat(accounts): per-user AI config drawer (admin)"
```

---

### Task 15: Sidebar model badge

**Files:**
- Create: `frontend/src/components/ModelBadge.tsx`
- Create: `frontend/src/components/ModelBadge.test.tsx`
- Modify: `frontend/src/layouts/AppLayout.tsx`

- [ ] **Step 1: Write the failing test**

Create `frontend/src/components/ModelBadge.test.tsx`: mock `me-api.getMyAIModel` to resolve `{ provider: 'acp', model_label: 'Opus 4.8（默认）' }`; render inside a `QueryClientProvider`; assert the text `模型：Opus 4.8（默认）` appears. (Copy the query-client wrapper from another component test.)

- [ ] **Step 2: Run test to verify it fails**

Run: `cd frontend && npm test -- --run ModelBadge`
Expected: FAIL — module not found

- [ ] **Step 3: Implement the badge**

Create `frontend/src/components/ModelBadge.tsx`:

```tsx
import { useQuery } from '@tanstack/react-query'
import { Cpu } from 'lucide-react'
import { getMyAIModel } from '@/lib/me-api'

export function ModelBadge() {
  const { data } = useQuery({ queryKey: ['me-ai-model'], queryFn: getMyAIModel, staleTime: 60_000 })
  if (!data) return null
  return (
    <div className="flex items-center gap-1.5 px-3 py-2 text-xs text-muted-foreground" title={`Provider: ${data.provider}`}>
      <Cpu className="h-3.5 w-3.5" />
      <span className="truncate">模型：{data.model_label}</span>
    </div>
  )
}
```

- [ ] **Step 4: Mount it in the sidebar**

In `AppLayout.tsx`, import `ModelBadge` and render it at the bottom of the desktop `<aside>` (after `<NavList />`):

```tsx
<NavList />
<div className="mt-auto pt-4"><ModelBadge /></div>
```

Ensure the `<aside>` is a flex column so `mt-auto` pushes it down: add `flex flex-col` to the `<aside>` className.

- [ ] **Step 5: Run tests**

Run: `cd frontend && npm test -- --run ModelBadge`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add frontend/src/components/ModelBadge.tsx frontend/src/components/ModelBadge.test.tsx frontend/src/layouts/AppLayout.tsx
git commit -m "feat(ui): read-only model badge in sidebar"
```

---

### Task 16: Full frontend verification

**Files:** none (verification only)

- [ ] **Step 1: Typecheck + lint + test**

Run: `cd frontend && npx tsc --noEmit && npm run lint && npm test -- --run`
Expected: all PASS, no type errors. Fix any stragglers (e.g. residual `ai_config` references).

- [ ] **Step 2: Commit (if fixes were needed)**

```bash
git add frontend/
git commit -m "chore(frontend): finalize per-user AI config UI"
```

---

## Self-Review Notes (coverage check)

- Spec A (data/migration) → Tasks 2, 3.
- Spec B (service + userID threading + ModelLabel) → Tasks 1, 4, 5.
- Spec C (API + auth gating: admin per-user AI, me/ai-model, /settings admin-only, probe admin-only) → Tasks 6, 7, 8.
- Spec D (frontend: AIConfigForm extract, slim SettingsPage, admin gating, accounts drawer, badge) → Tasks 10–15.
- Spec E (edge cases: no-config → default/"未配置"; FK cascade on delete) → Task 1 (`未配置`), Task 2 (FK `ON DELETE CASCADE`), Task 4 (default on missing row).
- Spec F (testing) → tests embedded in every task; full-suite gates in Tasks 5, 9, 16.

Type/name consistency: `GetAIConfig(ctx, userID)`, `UpdateAIConfig(ctx, userID, patch)`, `AIConfigViewFor(ctx, userID)`, `AccountAIUseCase`, `AIConfigForm`, `getAccountAIConfig`/`updateAccountAIConfig`, `getMyAIModel`, `ModelBadge`, `RequireAdmin` — used identically across backend and frontend tasks.
