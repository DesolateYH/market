# ACP AI Provider Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add an AI provider layer that keeps the existing OpenAI-compatible path and adds an ACP stdio adapter for Codex CLI and Claude Code CLI agents.

**Architecture:** Keep `application.AIAnalyzer` as the application port. Put provider selection in infrastructure with a dispatcher that routes `domain.AIConfig.Provider` to either the current OpenAI-compatible analyzer or a new ACP analyzer. The ACP analyzer starts a configured local agent command, speaks ACP over stdio through `github.com/coder/acp-go-sdk`, sends one portfolio-analysis prompt, streams agent message chunks, and returns the final Markdown report.

**Tech Stack:** Go 1.25, Gin, SQLite settings JSON, React 19 + TypeScript, `github.com/coder/acp-go-sdk@v0.13.5`, npm ACP agent packages `@zed-industries/codex-acp@0.16.0` and `@zed-industries/claude-code-acp@0.16.2`.

**External references checked on 2026-06-11:**
- ACP documentation: local agents communicate via JSON-RPC over stdio; Markdown is the default user-readable text format.
- Go SDK: `github.com/coder/acp-go-sdk@v0.13.5` provides `NewClientSideConnection`, `Initialize`, `NewSession`, `Prompt`, and typed session updates.
- Package versions verified with `npm view`: `@zed-industries/codex-acp` = `0.16.0`, `@zed-industries/claude-code-acp` = `0.16.2`.

---

## File Structure

- Modify `backend/go.mod` / `backend/go.sum`: add `github.com/coder/acp-go-sdk@v0.13.5`.
- Modify `backend/internal/domain/portfolio.go`: extend `AIConfig` with provider and ACP command config while preserving existing JSON fields.
- Modify `backend/internal/domain/portfolio_test.go`: cover provider defaults and validation.
- Modify `backend/internal/application/settings_service.go`: include provider and ACP fields in update/view, with secret masking preserved.
- Modify `backend/internal/application/settings_service_test.go`: cover partial update and masked ACP config.
- Create `backend/internal/infrastructure/ai/prompt.go`: shared portfolio prompt builder used by both OpenAI and ACP analyzers.
- Modify `backend/internal/infrastructure/ai/openai_analyzer.go`: use `BuildPortfolioAnalysisPrompt` to remove duplicate prompt code.
- Create `backend/internal/infrastructure/ai/dispatcher.go`: provider dispatcher implementing `application.AIAnalyzer`.
- Create `backend/internal/infrastructure/ai/acp_analyzer.go`: ACP stdio adapter using `acp-go-sdk`.
- Create `backend/internal/infrastructure/ai/acp_analyzer_test.go`: fake ACP agent process integration test.
- Modify `backend/main.go`: wire `ai.NewAnalyzerDispatcher()` instead of direct `ai.NewOpenAIAnalyzer()`.
- Modify `backend/internal/interfaces/http/handlers_settings.go`: allow settings update for new config shape through existing `AIConfigUpdate`.
- Modify `backend/internal/interfaces/http/handlers_settings_test.go`: verify provider and ACP fields are accepted.
- Modify `frontend/src/lib/settings-api.ts`: add provider and ACP config types.
- Modify `frontend/src/pages/SettingsPage.tsx`: render provider selector and ACP command controls.
- Modify `frontend/src/pages/SettingsPage.test.tsx`: cover provider switch and payload.
- Modify `README.md` and `.env.example`: document Codex/Claude ACP setup.

---

### Task 1: Domain AI Provider Config

**Files:**
- Modify: `backend/internal/domain/portfolio.go`
- Modify: `backend/internal/domain/portfolio_test.go`

- [ ] **Step 1: Write failing domain tests**

Append these tests to `backend/internal/domain/portfolio_test.go`:

```go
func TestAIConfigValidateOpenAICompatible(t *testing.T) {
	cfg := AIConfig{
		Provider:  AIProviderOpenAICompatible,
		BaseURL:   "https://api.openai.com/v1",
		APIKey:    "secret",
		ModelName: "gpt-4o-mini",
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestAIConfigValidateDefaultsProviderToOpenAICompatible(t *testing.T) {
	cfg := AIConfig{
		BaseURL: "https://api.openai.com/v1",
		APIKey:  "secret",
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.NormalizedProvider() != AIProviderOpenAICompatible {
		t.Fatalf("expected default provider %q, got %q", AIProviderOpenAICompatible, cfg.NormalizedProvider())
	}
}

func TestAIConfigValidateACPRequiresCommand(t *testing.T) {
	cfg := AIConfig{Provider: AIProviderACP}
	err := cfg.Validate()
	if err == nil {
		t.Fatal("expected validation error")
	}
	if !errors.Is(err, ErrInvalidAIConfig) {
		t.Fatalf("expected ErrInvalidAIConfig, got %v", err)
	}
}

func TestAIConfigValidateACPAllowsCodexPreset(t *testing.T) {
	cfg := AIConfig{
		Provider: AIProviderACP,
		ACPConfig: ACPConfig{
			Agent: AIACPAgentCodex,
		},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	cmd, args := cfg.ACPConfig.CommandLine()
	if cmd != "npx" {
		t.Fatalf("expected npx command, got %q", cmd)
	}
	if len(args) != 3 || args[2] != "@zed-industries/codex-acp@0.16.0" {
		t.Fatalf("unexpected args: %+v", args)
	}
}

func TestAIConfigValidateACPAllowsClaudeCodePreset(t *testing.T) {
	cfg := AIConfig{
		Provider: AIProviderACP,
		ACPConfig: ACPConfig{
			Agent: AIACPAgentClaudeCode,
		},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	cmd, args := cfg.ACPConfig.CommandLine()
	if cmd != "npx" {
		t.Fatalf("expected npx command, got %q", cmd)
	}
	if len(args) != 3 || args[2] != "@zed-industries/claude-code-acp@0.16.2" {
		t.Fatalf("unexpected args: %+v", args)
	}
}
```

- [ ] **Step 2: Run tests to verify failure**

Run:

```bash
cd backend && go test ./internal/domain
```

Expected: FAIL because `AIProviderOpenAICompatible`, `ACPConfig`, `AIACPAgentCodex`, `NormalizedProvider`, and `CommandLine` do not exist.

- [ ] **Step 3: Implement domain config**

In `backend/internal/domain/portfolio.go`, replace the current `AIConfig` block with:

```go
type AIProvider string

const (
	AIProviderOpenAICompatible AIProvider = "openai_compatible"
	AIProviderACP              AIProvider = "acp"
)

type AIACPAgent string

const (
	AIACPAgentCustom     AIACPAgent = "custom"
	AIACPAgentCodex      AIACPAgent = "codex_cli"
	AIACPAgentClaudeCode AIACPAgent = "claude_code_cli"
)

type ACPConfig struct {
	Agent          AIACPAgent `json:"agent"`
	Command        string     `json:"command"`
	Args           []string   `json:"args"`
	Cwd            string     `json:"cwd"`
	TimeoutSeconds int        `json:"timeout_seconds"`
	AutoApprove    bool       `json:"auto_approve"`
}

func (c ACPConfig) CommandLine() (string, []string) {
	switch c.Agent {
	case AIACPAgentCodex:
		return "npx", []string{"-y", "@zed-industries/codex-acp@0.16.0"}
	case AIACPAgentClaudeCode:
		return "npx", []string{"-y", "@zed-industries/claude-code-acp@0.16.2"}
	default:
		return strings.TrimSpace(c.Command), append([]string(nil), c.Args...)
	}
}

func (c ACPConfig) Timeout() time.Duration {
	if c.TimeoutSeconds <= 0 {
		return 120 * time.Second
	}
	return time.Duration(c.TimeoutSeconds) * time.Second
}

type AIConfig struct {
	Provider     AIProvider `json:"provider"`
	BaseURL      string     `json:"base_url"`
	APIKey       string     `json:"api_key"`
	ModelName    string     `json:"model_name"`
	TushareToken string     `json:"tushare_token"`
	ACPConfig    ACPConfig  `json:"acp_config"`
}

func (c AIConfig) NormalizedProvider() AIProvider {
	if c.Provider == "" {
		return AIProviderOpenAICompatible
	}
	return c.Provider
}

func (c AIConfig) Validate() error {
	switch c.NormalizedProvider() {
	case AIProviderOpenAICompatible:
		if strings.TrimSpace(c.APIKey) == "" {
			return fmt.Errorf("%w: api_key is required", ErrInvalidAIConfig)
		}
		if strings.TrimSpace(c.BaseURL) == "" {
			return fmt.Errorf("%w: base_url is required", ErrInvalidAIConfig)
		}
	case AIProviderACP:
		command, _ := c.ACPConfig.CommandLine()
		if strings.TrimSpace(command) == "" {
			return fmt.Errorf("%w: acp command is required", ErrInvalidAIConfig)
		}
	default:
		return fmt.Errorf("%w: unsupported provider %q", ErrInvalidAIConfig, c.Provider)
	}
	return nil
}
```

Keep the existing imports; `strings` and `time` are already imported in this file.

- [ ] **Step 4: Run tests to verify pass**

Run:

```bash
cd backend && go test ./internal/domain
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/domain/portfolio.go backend/internal/domain/portfolio_test.go
git commit -m "feat: add ai provider domain config"
```

---

### Task 2: Settings Service Supports Provider and ACP Config

**Files:**
- Modify: `backend/internal/application/settings_service.go`
- Modify: `backend/internal/application/settings_service_test.go`
- Modify: `backend/internal/interfaces/http/handlers_settings_test.go`

- [ ] **Step 1: Write failing service tests**

Append to `backend/internal/application/settings_service_test.go`:

```go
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
```

- [ ] **Step 2: Write failing HTTP handler test**

In `backend/internal/interfaces/http/handlers_settings_test.go`, extend `fakeSettings` to retain the new fields automatically through `application.AIConfigUpdate`, then append:

```go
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
```

- [ ] **Step 3: Run tests to verify failure**

Run:

```bash
cd backend && go test ./internal/application ./internal/interfaces/http
```

Expected: FAIL because `AIConfigUpdate.Provider`, `ACPConfigUpdate`, and `AIConfigView.ACPConfig` do not exist.

- [ ] **Step 4: Implement settings DTOs and patching**

In `backend/internal/application/settings_service.go`, add these DTO fields:

```go
type ACPConfigUpdate struct {
	Agent          *string   `json:"agent,omitempty"`
	Command        *string   `json:"command,omitempty"`
	Args           *[]string `json:"args,omitempty"`
	Cwd            *string   `json:"cwd,omitempty"`
	TimeoutSeconds *int      `json:"timeout_seconds,omitempty"`
	AutoApprove    *bool     `json:"auto_approve,omitempty"`
}

type ACPConfigView struct {
	Agent          string   `json:"agent"`
	Command        string   `json:"command"`
	Args           []string `json:"args"`
	Cwd            string   `json:"cwd"`
	TimeoutSeconds int      `json:"timeout_seconds"`
	AutoApprove    bool     `json:"auto_approve"`
}
```

Update `AIConfigUpdate` to:

```go
type AIConfigUpdate struct {
	Provider     *string          `json:"provider,omitempty"`
	BaseURL      *string          `json:"base_url,omitempty"`
	APIKey       *string          `json:"api_key,omitempty"`
	ModelName    *string          `json:"model_name,omitempty"`
	TushareToken *string          `json:"tushare_token,omitempty"`
	ACPConfig    *ACPConfigUpdate `json:"acp_config,omitempty"`
}
```

Update `AIConfigView` to include:

```go
Provider  string        `json:"provider"`
ACPConfig ACPConfigView `json:"acp_config"`
```

Update `defaultAIConfig()` to include the default provider:

```go
func defaultAIConfig() domain.AIConfig {
	return domain.AIConfig{
		Provider:  domain.AIProviderOpenAICompatible,
		BaseURL:   "https://api.openai.com/v1",
		ModelName: "gpt-4o-mini",
	}
}
```

Inside `UpdateAIConfig`, before non-secret fields:

```go
if patch.Provider != nil {
	current.Provider = domain.AIProvider(*patch.Provider)
}
if patch.ACPConfig != nil {
	current.ACPConfig = applyACPConfigPatch(current.ACPConfig, *patch.ACPConfig)
}
```

Add this helper below `UpdateAIConfig`:

```go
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
	return current
}
```

In `View`, build the AI config view with:

```go
AIConfig: AIConfigView{
	Provider:         string(ai.NormalizedProvider()),
	BaseURL:          ai.BaseURL,
	ModelName:        ai.ModelName,
	APIKey:           "",
	APIKeySet:        ai.APIKey != "",
	TushareToken:     "",
	TushareTokenSet:  ai.TushareToken != "",
	ACPConfig: ACPConfigView{
		Agent:          string(ai.ACPConfig.Agent),
		Command:        ai.ACPConfig.Command,
		Args:           append([]string(nil), ai.ACPConfig.Args...),
		Cwd:            ai.ACPConfig.Cwd,
		TimeoutSeconds: ai.ACPConfig.TimeoutSeconds,
		AutoApprove:    ai.ACPConfig.AutoApprove,
	},
},
```

- [ ] **Step 5: Run tests to verify pass**

Run:

```bash
cd backend && go test ./internal/application ./internal/interfaces/http
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add backend/internal/application/settings_service.go backend/internal/application/settings_service_test.go backend/internal/interfaces/http/handlers_settings_test.go
git commit -m "feat: persist ai provider settings"
```

---

### Task 3: Shared Portfolio Prompt Builder

**Files:**
- Create: `backend/internal/infrastructure/ai/prompt.go`
- Create: `backend/internal/infrastructure/ai/prompt_test.go`
- Modify: `backend/internal/infrastructure/ai/openai_analyzer.go`

- [ ] **Step 1: Write failing prompt tests**

Create `backend/internal/infrastructure/ai/prompt_test.go`:

```go
package ai

import (
	"strings"
	"testing"

	"market-backend/internal/domain"
)

func TestBuildPortfolioAnalysisMessages(t *testing.T) {
	analysis := domain.PortfolioAnalysis{
		Summary: domain.PortfolioSummary{TotalAmount: 1000, HoldingsCount: 1},
		Holdings: []domain.AnalyzedHolding{
			{Code: "AAPL", Amount: 1000, Allocation: 1},
		},
		Warnings: []string{"行情数据源已关闭"},
	}

	system, user, err := BuildPortfolioAnalysisMessages(analysis)
	if err != nil {
		t.Fatalf("BuildPortfolioAnalysisMessages: %v", err)
	}
	if !strings.Contains(system, "专业、谨慎") {
		t.Fatalf("system prompt missing expected role: %s", system)
	}
	if !strings.Contains(user, "AAPL") || !strings.Contains(user, "行情数据源已关闭") {
		t.Fatalf("user prompt missing analysis json: %s", user)
	}
}
```

- [ ] **Step 2: Run test to verify failure**

Run:

```bash
cd backend && go test ./internal/infrastructure/ai
```

Expected: FAIL because `BuildPortfolioAnalysisMessages` does not exist.

- [ ] **Step 3: Implement shared prompt builder**

Create `backend/internal/infrastructure/ai/prompt.go`:

```go
package ai

import (
	"encoding/json"
	"fmt"

	"market-backend/internal/domain"
)

const portfolioAnalysisSystemPrompt = `你是一个专业、谨慎的基金和证券组合分析助手。
请根据用户提供的持仓、行情、数据源和 warning 生成 Markdown 分析报告。
必须包含：
1. 当前持仓结构与集中度；
2. 数据质量与行情缺失说明；
3. 主要风险；
4. 可执行的观察清单，但不要给出确定收益承诺；
5. 固定免责声明：本报告由 AI 生成，仅供研究参考，不构成投资建议，市场数据可能延迟或不完整。`

func BuildPortfolioAnalysisMessages(analysis domain.PortfolioAnalysis) (string, string, error) {
	portfolioJSON, err := json.MarshalIndent(analysis, "", "  ")
	if err != nil {
		return "", "", fmt.Errorf("portfolio serialization failed: %w", err)
	}
	return portfolioAnalysisSystemPrompt, fmt.Sprintf("请分析以下投资组合数据：\n%s", string(portfolioJSON)), nil
}
```

- [ ] **Step 4: Refactor OpenAI analyzer**

In `backend/internal/infrastructure/ai/openai_analyzer.go`, remove `encoding/json` from imports and replace prompt serialization with:

```go
systemPrompt, userPrompt, err := BuildPortfolioAnalysisMessages(analysis)
if err != nil {
	return "", err
}
```

Then set messages to:

```go
Messages: []openai.ChatCompletionMessage{
	{Role: openai.ChatMessageRoleSystem, Content: systemPrompt},
	{Role: openai.ChatMessageRoleUser, Content: userPrompt},
},
```

- [ ] **Step 5: Run tests to verify pass**

Run:

```bash
cd backend && go test ./internal/infrastructure/ai
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add backend/internal/infrastructure/ai/prompt.go backend/internal/infrastructure/ai/prompt_test.go backend/internal/infrastructure/ai/openai_analyzer.go
git commit -m "refactor: share ai analysis prompt builder"
```

---

### Task 4: Provider Dispatcher

**Files:**
- Create: `backend/internal/infrastructure/ai/dispatcher.go`
- Create: `backend/internal/infrastructure/ai/dispatcher_test.go`
- Modify: `backend/main.go`

- [ ] **Step 1: Write failing dispatcher tests**

Create `backend/internal/infrastructure/ai/dispatcher_test.go`:

```go
package ai

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

type stubProviderAnalyzer struct {
	called bool
	report string
}

func (s *stubProviderAnalyzer) AnalyzePortfolio(_ context.Context, _ domain.PortfolioAnalysis, _ domain.AIConfig) (string, error) {
	s.called = true
	return s.report, nil
}

func TestAnalyzerDispatcherRoutesOpenAICompatibleByDefault(t *testing.T) {
	openAI := &stubProviderAnalyzer{report: "openai"}
	acp := &stubProviderAnalyzer{report: "acp"}
	dispatcher := NewAnalyzerDispatcherWithProviders(openAI, acp)

	report, err := dispatcher.AnalyzePortfolio(context.Background(), domain.PortfolioAnalysis{}, domain.AIConfig{
		BaseURL: "https://api.openai.com/v1",
		APIKey:  "secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	if report != "openai" || !openAI.called || acp.called {
		t.Fatalf("unexpected route: report=%q openai=%v acp=%v", report, openAI.called, acp.called)
	}
}

func TestAnalyzerDispatcherRoutesACP(t *testing.T) {
	openAI := &stubProviderAnalyzer{report: "openai"}
	acp := &stubProviderAnalyzer{report: "acp"}
	dispatcher := NewAnalyzerDispatcherWithProviders(openAI, acp)

	report, err := dispatcher.AnalyzePortfolio(context.Background(), domain.PortfolioAnalysis{}, domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent: domain.AIACPAgentCodex,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if report != "acp" || openAI.called || !acp.called {
		t.Fatalf("unexpected route: report=%q openai=%v acp=%v", report, openAI.called, acp.called)
	}
}
```

- [ ] **Step 2: Run test to verify failure**

Run:

```bash
cd backend && go test ./internal/infrastructure/ai
```

Expected: FAIL because dispatcher constructors do not exist.

- [ ] **Step 3: Implement dispatcher**

Create `backend/internal/infrastructure/ai/dispatcher.go`:

```go
package ai

import (
	"context"
	"fmt"

	"market-backend/internal/domain"
)

type ProviderAnalyzer interface {
	AnalyzePortfolio(ctx context.Context, analysis domain.PortfolioAnalysis, config domain.AIConfig) (string, error)
}

type AnalyzerDispatcher struct {
	openAICompatible ProviderAnalyzer
	acp              ProviderAnalyzer
}

func NewAnalyzerDispatcher() AnalyzerDispatcher {
	return NewAnalyzerDispatcherWithProviders(NewOpenAIAnalyzer(), NewACPAnalyzer())
}

func NewAnalyzerDispatcherWithProviders(openAICompatible ProviderAnalyzer, acp ProviderAnalyzer) AnalyzerDispatcher {
	return AnalyzerDispatcher{
		openAICompatible: openAICompatible,
		acp:              acp,
	}
}

func (d AnalyzerDispatcher) AnalyzePortfolio(ctx context.Context, analysis domain.PortfolioAnalysis, config domain.AIConfig) (string, error) {
	switch config.NormalizedProvider() {
	case domain.AIProviderOpenAICompatible:
		return d.openAICompatible.AnalyzePortfolio(ctx, analysis, config)
	case domain.AIProviderACP:
		return d.acp.AnalyzePortfolio(ctx, analysis, config)
	default:
		return "", fmt.Errorf("%w: unsupported provider %q", domain.ErrInvalidAIConfig, config.Provider)
	}
}
```

- [ ] **Step 4: Wire main**

In `backend/main.go`, replace:

```go
AIAnalyzer: ai.NewOpenAIAnalyzer(),
```

with:

```go
AIAnalyzer: ai.NewAnalyzerDispatcher(),
```

- [ ] **Step 5: Run tests to verify pass**

Run:

```bash
cd backend && go test ./internal/infrastructure/ai ./...
```

Expected: PASS until `NewACPAnalyzer` is referenced but not implemented. If it fails at `NewACPAnalyzer`, proceed to Task 5 before committing.

- [ ] **Step 6: Commit**

Commit after Task 5 compiles:

```bash
git add backend/internal/infrastructure/ai/dispatcher.go backend/internal/infrastructure/ai/dispatcher_test.go backend/main.go
git commit -m "feat: route ai analysis by provider"
```

---

### Task 5: ACP Analyzer Adapter

**Files:**
- Modify: `backend/go.mod`
- Modify: `backend/go.sum`
- Create: `backend/internal/infrastructure/ai/acp_analyzer.go`
- Create: `backend/internal/infrastructure/ai/acp_analyzer_test.go`

- [ ] **Step 1: Add SDK dependency**

Run:

```bash
cd backend && go get github.com/coder/acp-go-sdk@v0.13.5
```

Expected: `go.mod` and `go.sum` include `github.com/coder/acp-go-sdk`.

- [ ] **Step 2: Write fake-agent integration test**

Create `backend/internal/infrastructure/ai/acp_analyzer_test.go`:

```go
package ai

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func TestACPAnalyzerAnalyzePortfolioWithFakeAgent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake agent uses sh")
	}
	dir := t.TempDir()
	agentPath := filepath.Join(dir, "fake-acp-agent.sh")
	script := `#!/bin/sh
printf '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false}}}\n'
printf '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"sess-test"}}\n'
printf '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"sess-test","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"# ACP Report\n"}}}}\n'
printf '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"sess-test","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"分析完成"}}}}\n'
printf '{"jsonrpc":"2.0","id":3,"result":{}}\n'
while read line; do :; done
`
	if err := os.WriteFile(agentPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	analyzer := NewACPAnalyzer()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	report, err := analyzer.AnalyzePortfolio(ctx, domain.PortfolioAnalysis{
		Summary: domain.PortfolioSummary{TotalAmount: 100, HoldingsCount: 1},
		Holdings: []domain.AnalyzedHolding{
			{Code: "AAPL", Amount: 100, Allocation: 1},
		},
	}, domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:          domain.AIACPAgentCustom,
			Command:        agentPath,
			TimeoutSeconds: 3,
		},
	})
	if err != nil {
		t.Fatalf("AnalyzePortfolio: %v", err)
	}
	if !strings.Contains(report, "# ACP Report") || !strings.Contains(report, "分析完成") {
		t.Fatalf("unexpected report: %q", report)
	}
}
```

- [ ] **Step 3: Run test to verify failure**

Run:

```bash
cd backend && go test ./internal/infrastructure/ai -run TestACPAnalyzerAnalyzePortfolioWithFakeAgent
```

Expected: FAIL because `NewACPAnalyzer` and ACP implementation do not exist.

- [ ] **Step 4: Implement ACP analyzer**

Create `backend/internal/infrastructure/ai/acp_analyzer.go`:

```go
package ai

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"

	"market-backend/internal/domain"

	acp "github.com/coder/acp-go-sdk"
)

type ACPAnalyzer struct{}

func NewACPAnalyzer() ACPAnalyzer {
	return ACPAnalyzer{}
}

type acpAnalysisClient struct {
	mu     sync.Mutex
	chunks []string
}

func (c *acpAnalysisClient) RequestPermission(_ context.Context, params acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	for _, option := range params.Options {
		if option.Kind == acp.PermissionOptionKindAllowOnce || option.Kind == acp.PermissionOptionKindAllowAlways {
			return acp.RequestPermissionResponse{
				Outcome: acp.RequestPermissionOutcome{
					Selected: &acp.RequestPermissionOutcomeSelected{OptionId: option.OptionId},
				},
			}, nil
		}
	}
	if len(params.Options) > 0 {
		return acp.RequestPermissionResponse{
			Outcome: acp.RequestPermissionOutcome{
				Selected: &acp.RequestPermissionOutcomeSelected{OptionId: params.Options[0].OptionId},
			},
		}, nil
	}
	return acp.RequestPermissionResponse{
		Outcome: acp.RequestPermissionOutcome{Cancelled: &acp.RequestPermissionOutcomeCancelled{}},
	}, nil
}

func (c *acpAnalysisClient) SessionUpdate(_ context.Context, params acp.SessionNotification) error {
	if params.Update.AgentMessageChunk == nil {
		return nil
	}
	content := params.Update.AgentMessageChunk.Content
	if content.Text == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.chunks = append(c.chunks, content.Text.Text)
	return nil
}

func (c *acpAnalysisClient) ReadTextFile(context.Context, acp.ReadTextFileRequest) (acp.ReadTextFileResponse, error) {
	return acp.ReadTextFileResponse{}, nil
}

func (c *acpAnalysisClient) WriteTextFile(context.Context, acp.WriteTextFileRequest) (acp.WriteTextFileResponse, error) {
	return acp.WriteTextFileResponse{}, nil
}

func (c *acpAnalysisClient) Report() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return strings.Join(c.chunks, "")
}

func (a ACPAnalyzer) AnalyzePortfolio(ctx context.Context, analysis domain.PortfolioAnalysis, config domain.AIConfig) (string, error) {
	if err := config.Validate(); err != nil {
		return "", err
	}
	systemPrompt, userPrompt, err := BuildPortfolioAnalysisMessages(analysis)
	if err != nil {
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

	client := &acpAnalysisClient{}
	conn := acp.NewClientSideConnection(client, stdin, stdout)
	if _, err := conn.Initialize(runCtx, acp.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersionNumber,
		ClientCapabilities: acp.ClientCapabilities{
			Fs: acp.FileSystemCapabilities{
				ReadTextFile:  true,
				WriteTextFile: true,
			},
		},
	}); err != nil {
		return "", fmt.Errorf("acp initialize: %w", err)
	}

	session, err := conn.NewSession(runCtx, acp.NewSessionRequest{
		Cwd:        config.ACPConfig.Cwd,
		McpServers: []acp.McpServer{},
	})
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
		return "", fmt.Errorf("acp analysis returned empty report")
	}
	return report, nil
}
```

- [ ] **Step 5: Run focused tests**

Run:

```bash
cd backend && go test ./internal/infrastructure/ai
```

Expected: PASS.

- [ ] **Step 6: Run backend tests**

Run:

```bash
cd backend && go test ./...
```

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add backend/go.mod backend/go.sum backend/internal/infrastructure/ai/acp_analyzer.go backend/internal/infrastructure/ai/acp_analyzer_test.go backend/internal/infrastructure/ai/dispatcher.go backend/internal/infrastructure/ai/dispatcher_test.go backend/main.go
git commit -m "feat: add acp ai analyzer"
```

---

### Task 6: Frontend Settings UI

**Files:**
- Modify: `frontend/src/lib/settings-api.ts`
- Modify: `frontend/src/pages/SettingsPage.tsx`
- Modify: `frontend/src/pages/SettingsPage.test.tsx`

- [ ] **Step 1: Update TypeScript types**

In `frontend/src/lib/settings-api.ts`, replace `AIConfigView` and `AIConfigUpdate` with:

```ts
export type AIProvider = 'openai_compatible' | 'acp'
export type ACPAgent = 'codex_cli' | 'claude_code_cli' | 'custom' | ''

export type ACPConfigView = {
  agent: ACPAgent
  command: string
  args: string[]
  cwd: string
  timeout_seconds: number
  auto_approve: boolean
}

export type AIConfigView = {
  provider: AIProvider
  base_url: string
  api_key: string
  api_key_set: boolean
  model_name: string
  tushare_token: string
  tushare_token_set: boolean
  acp_config: ACPConfigView
}

export type AIConfigUpdate = Partial<{
  provider: AIProvider
  base_url: string
  api_key: string
  model_name: string
  tushare_token: string
  acp_config: Partial<{
    agent: ACPAgent
    command: string
    args: string[]
    cwd: string
    timeout_seconds: number
    auto_approve: boolean
  }>
}>
```

- [ ] **Step 2: Write failing UI test**

Append to `frontend/src/pages/SettingsPage.test.tsx`:

```tsx
it('submits ACP provider config for Codex CLI', async () => {
  const user = userEvent.setup()
  vi.mocked(fetchSettings).mockResolvedValue({
    ai_config: {
      provider: 'openai_compatible',
      base_url: 'https://api.openai.com/v1',
      api_key: '',
      api_key_set: false,
      model_name: 'gpt-4o-mini',
      tushare_token: '',
      tushare_token_set: false,
      acp_config: {
        agent: '',
        command: '',
        args: [],
        cwd: '',
        timeout_seconds: 120,
        auto_approve: false,
      },
    },
    source_config: { market_quotes_enabled: true, information_sources: [] },
  })
  vi.mocked(updateSettings).mockResolvedValue()

  render(<SettingsPage />)
  await screen.findByText('系统配置')

  await user.selectOptions(screen.getByLabelText('AI Provider'), 'acp')
  await user.selectOptions(screen.getByLabelText('ACP Agent'), 'codex_cli')
  await user.clear(screen.getByLabelText('Timeout Seconds'))
  await user.type(screen.getByLabelText('Timeout Seconds'), '90')
  await user.click(screen.getByRole('button', { name: '保存' }))

  await waitFor(() =>
    expect(updateSettings).toHaveBeenCalledWith({
      ai_config: expect.objectContaining({
        provider: 'acp',
        acp_config: expect.objectContaining({
          agent: 'codex_cli',
          timeout_seconds: 90,
        }),
      }),
    }),
  )
})
```

- [ ] **Step 3: Run test to verify failure**

Run:

```bash
cd frontend && npm run test -- SettingsPage.test.tsx
```

Expected: FAIL because provider controls are missing.

- [ ] **Step 4: Implement provider fields**

In `frontend/src/pages/SettingsPage.tsx`, extend `formSchema`:

```ts
const formSchema = z.object({
  provider: z.enum(['openai_compatible', 'acp']),
  base_url: z.string().url('请输入有效的 URL'),
  api_key: z.string(),
  model_name: z.string().min(1, '不能为空'),
  tushare_token: z.string(),
  acp_agent: z.enum(['', 'codex_cli', 'claude_code_cli', 'custom']),
  acp_command: z.string(),
  acp_args: z.string(),
  acp_cwd: z.string(),
  acp_timeout_seconds: z.coerce.number().int().min(1).max(3600),
  acp_auto_approve: z.boolean(),
})
```

Update `values`:

```ts
values: data
  ? {
      provider: data.ai_config.provider ?? 'openai_compatible',
      base_url: data.ai_config.base_url,
      api_key: '',
      model_name: data.ai_config.model_name,
      tushare_token: '',
      acp_agent: data.ai_config.acp_config?.agent ?? '',
      acp_command: data.ai_config.acp_config?.command ?? '',
      acp_args: data.ai_config.acp_config?.args?.join('\n') ?? '',
      acp_cwd: data.ai_config.acp_config?.cwd ?? '',
      acp_timeout_seconds: data.ai_config.acp_config?.timeout_seconds || 120,
      acp_auto_approve: data.ai_config.acp_config?.auto_approve ?? false,
    }
  : undefined,
```

Update mutation payload:

```ts
mutationFn: (values: FormValues) =>
  updateSettings({
    ai_config: {
      provider: values.provider,
      base_url: values.base_url,
      api_key: values.api_key || undefined,
      model_name: values.model_name,
      tushare_token: values.tushare_token || undefined,
      acp_config: {
        agent: values.acp_agent,
        command: values.acp_command,
        args: values.acp_args.split('\n').map((arg) => arg.trim()).filter(Boolean),
        cwd: values.acp_cwd,
        timeout_seconds: values.acp_timeout_seconds,
        auto_approve: values.acp_auto_approve,
      },
    },
  }),
```

Add controls above `API Base URL`:

```tsx
<div className="space-y-2">
  <Label htmlFor="provider">AI Provider</Label>
  <select id="provider" className="h-10 rounded-md border border-input bg-background px-3 text-sm" {...form.register('provider')}>
    <option value="openai_compatible">OpenAI Compatible</option>
    <option value="acp">ACP</option>
  </select>
</div>
<div className="space-y-2">
  <Label htmlFor="acp_agent">ACP Agent</Label>
  <select id="acp_agent" className="h-10 rounded-md border border-input bg-background px-3 text-sm" {...form.register('acp_agent')}>
    <option value="">未选择</option>
    <option value="codex_cli">Codex CLI</option>
    <option value="claude_code_cli">Claude Code CLI</option>
    <option value="custom">Custom Command</option>
  </select>
</div>
<div className="space-y-2">
  <Label htmlFor="acp_command">ACP Command</Label>
  <Input id="acp_command" placeholder="custom agent command" {...form.register('acp_command')} />
</div>
<div className="space-y-2">
  <Label htmlFor="acp_args">ACP Args</Label>
  <textarea id="acp_args" className="min-h-24 w-full rounded-md border border-input bg-background px-3 py-2 text-sm" {...form.register('acp_args')} />
</div>
<div className="space-y-2">
  <Label htmlFor="acp_cwd">ACP CWD</Label>
  <Input id="acp_cwd" placeholder="/path/to/workdir" {...form.register('acp_cwd')} />
</div>
<div className="space-y-2">
  <Label htmlFor="acp_timeout_seconds">Timeout Seconds</Label>
  <Input id="acp_timeout_seconds" type="number" {...form.register('acp_timeout_seconds')} />
</div>
<div className="md:col-span-2 flex items-center gap-2 text-sm">
  <input id="acp_auto_approve" type="checkbox" {...form.register('acp_auto_approve')} />
  <Label htmlFor="acp_auto_approve">Auto Approve ACP Permission Requests</Label>
</div>
```

- [ ] **Step 5: Run frontend tests**

Run:

```bash
cd frontend && npm run test -- SettingsPage.test.tsx settings-api.test.ts
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add frontend/src/lib/settings-api.ts frontend/src/pages/SettingsPage.tsx frontend/src/pages/SettingsPage.test.tsx
git commit -m "feat: configure acp ai provider"
```

---

### Task 7: Documentation and Final Verification

**Files:**
- Modify: `README.md`
- Modify: `.env.example`

- [ ] **Step 1: Update README**

Add this section after the AI configuration notes:

```markdown
## AI Provider 配置

系统支持两种 AI Provider：

- `openai_compatible`：默认模式，使用 OpenAI-compatible Chat Completion API，需要配置 API Base URL、API Key 和 Model Name。
- `acp`：通过 Agent Client Protocol 启动本地 agent 进程，后端通过 stdio 与 agent 通信。

ACP 预设：

- Codex CLI：后端会启动 `npx -y @zed-industries/codex-acp@0.16.0`
- Claude Code CLI：后端会启动 `npx -y @zed-industries/claude-code-acp@0.16.2`
- Custom：填写自定义 command 和逐行 args

ACP 依赖本机已具备对应 agent 的认证状态。生产使用时不要开启会修改文件的自动授权；当前分析报告场景只需要模型输出 Markdown，不需要文件写入能力。
```

- [ ] **Step 2: Update env example**

Append to `.env.example`:

```bash
# Optional: use ACP provider from Settings UI.
# Presets launch:
#   npx -y @zed-industries/codex-acp@0.16.0
#   npx -y @zed-industries/claude-code-acp@0.16.2
```

- [ ] **Step 3: Run full verification**

Run:

```bash
cd backend && go test ./...
```

Expected: PASS.

Run:

```bash
cd frontend && npm run test -- --run
```

Expected: PASS.

Run:

```bash
cd frontend && npm run build
```

Expected: PASS.

- [ ] **Step 4: Manual smoke test with installed packages**

Only run this when Node can reach npm and the relevant CLI credentials are configured:

```bash
cd backend
go test ./internal/infrastructure/ai -run TestACPAnalyzerAnalyzePortfolioWithFakeAgent
npx -y @zed-industries/codex-acp@0.16.0 --help >/tmp/codex-acp-help.txt 2>&1 || true
npx -y @zed-industries/claude-code-acp@0.16.2 --help >/tmp/claude-code-acp-help.txt 2>&1 || true
```

Expected: fake-agent test passes; `npx` commands can download or invoke the packages. The `--help` exit code may vary by adapter, so inspect `/tmp/*-acp-help.txt` if needed.

- [ ] **Step 5: Commit**

```bash
git add README.md .env.example
git commit -m "docs: document acp ai provider setup"
```

---

## Self-Review

**Spec coverage:** The plan adds a provider field, keeps OpenAI-compatible behavior, adds an ACP adapter, supports Codex CLI and Claude Code CLI via preset commands, and prioritizes existing packages.

**DDD boundary:** Domain owns config and validation. Application port stays unchanged. Infrastructure owns external SDK/process details. Interfaces expose config only through existing settings endpoints.

**Known execution risk:** The fake-agent test validates protocol plumbing without real credentials. A real Codex/Claude smoke test depends on local CLI authentication and npm availability.

