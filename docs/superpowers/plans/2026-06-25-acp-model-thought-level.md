# ACP 模型与思考程度配置 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让用户在配置 ACP 时为任意 agent（codex / claude / custom）选择模型与思考程度，所选项在分析任务执行时通过 ACP `session/set_config_option` 协议生效。

**Architecture:** 后端新增"探测" endpoint，临时起 agent 子进程建探测 session 读取 `NewSessionResponse.ConfigOptions`（agent 自声明的 `model` / `thought_level` 候选）回传前端填充下拉；用户所选 model/thought_level 持久化进 `ACPConfig`；分析器在建 session 后、Prompt 前按 `category` 匹配并 `SetSessionConfigOption` 应用，匹配不到则静默用默认。前端用显式「探测」按钮 + react-query 缓存，探测失败/无候选时退化为自由文本输入。

**Tech Stack:** Go（gin、`github.com/coder/acp-go-sdk@v0.13.5`）、React + TypeScript（react-hook-form、zod、@tanstack/react-query、vitest + RTL）。

**约定 / 测试命令：**
- 后端：`cd backend && go test ./...`（`go` 在 `/usr/local/bin/go`）。`gofmt -w` 格式化改动文件。
- 前端：先 `export PATH` 到 node v20.20.0（非交互 shell 默认 v10 会炸），再 `cd frontend && npm test`（= `vitest run`）。
- 每个 Task 结束提交一次。提交信息体末尾加：`Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>`。若 pre-commit hook 因环境（GVM_ROOT）报错，用 `git commit --no-verify`。

---

## Task 1: Spike — 确认 agent 是否通过 ConfigOptions 暴露 model / thought_level（阻塞）

**这是非 TDD 的调查任务，决定后续 Task 5/6 内部实现走协议路径还是回退路径。**

**Files:**
- 无代码改动（产出记录写入本计划下方"Spike 结论"小节，或临时 scratch 文件）

- [ ] **Step 1: 实跑 codex-acp，抓取 NewSession 响应**

确保本机有 node v20.20.0 与 npx。建一个最小 ACP 客户端探针，或直接用一段 Go 程序复用本仓 `acp_analyzer.go` 的连接逻辑，连到：

```
npx -y @zed-industries/codex-acp@0.16.0
```

发送 `initialize` → `session/new`，打印 `NewSessionResponse` 的 `configOptions` 原始 JSON。记录其中是否有 `"category":"model"` 与 `"category":"thought_level"` 的 select option，以及它们的 `id`、`options[].value`。

- [ ] **Step 2: 同样实跑 claude-code-acp**

```
npx -y @zed-industries/claude-code-acp@0.16.2
```

记录其 `configOptions` 的 category 与候选值。注意 claude 可能需要 `ANTHROPIC_API_KEY` 等环境变量才能建 session；若建 session 失败，记录失败原因。

- [ ] **Step 3: 记录结论并选定实现路径**

在本文件末尾"Spike 结论"小节写下两个 agent 的实测结果，并标注：

- **协议路径成立**（任一 agent 返回 model / thought_level configOptions）→ 按 Task 5/6 的协议实现照常进行。
- **协议路径不成立**（agent 不返回这些 configOptions）→ Task 6 `ProbeOptions` 改为返回 per-agent 静态候选；Task 5 `applyACPConfigOptions` 改为在 `startACPSession` 启动进程时注入参数/env（codex：`-c model=<v>` `-c model_reasoning_effort=<v>`；claude：`ANTHROPIC_MODEL` 环境变量）。**对外接口（domain 类型、endpoint、前端）不变**，仅这两个函数内部实现切换。

- [ ] **Step 4: Commit（仅文档）**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market
git add docs/superpowers/plans/2026-06-25-acp-model-thought-level.md
git commit --no-verify -m "docs(acp): record spike result for ACP config options

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

## Task 2: domain — ACPConfig 新增 model / thought_level 字段 + 探测结果类型

**Files:**
- Modify: `backend/internal/domain/portfolio.go`（`ACPConfig` 结构体，约 line 79-86）
- Test: `backend/internal/domain/portfolio_test.go`

- [ ] **Step 1: 写失败测试**

在 `backend/internal/domain/portfolio_test.go` 追加：

```go
func TestACPConfigModelThoughtLevelRoundTrip(t *testing.T) {
	cfg := domain.ACPConfig{
		Agent:        domain.AIACPAgentCodex,
		Model:        "gpt-5-codex",
		ThoughtLevel: "high",
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got domain.ACPConfig
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Model != "gpt-5-codex" || got.ThoughtLevel != "high" {
		t.Fatalf("round trip lost fields: %+v", got)
	}
	// 旧配置（无新字段）反序列化应得到空串，不报错
	var legacy domain.ACPConfig
	if err := json.Unmarshal([]byte(`{"agent":"codex_cli"}`), &legacy); err != nil {
		t.Fatalf("legacy unmarshal: %v", err)
	}
	if legacy.Model != "" || legacy.ThoughtLevel != "" {
		t.Fatalf("legacy should default empty, got %+v", legacy)
	}
}
```

确认 `portfolio_test.go` 顶部已 import `encoding/json`；若无则添加。

- [ ] **Step 2: 运行测试确认失败**

Run: `cd backend && go test ./internal/domain/ -run TestACPConfigModelThoughtLevelRoundTrip -v`
Expected: 编译失败 `unknown field Model in struct literal`。

- [ ] **Step 3: 加字段 + 探测结果类型**

在 `backend/internal/domain/portfolio.go` 的 `ACPConfig` 结构体末尾（`AutoApprove` 之后）加两字段：

```go
type ACPConfig struct {
	Agent          AIACPAgent `json:"agent"`
	Command        string     `json:"command"`
	Args           []string   `json:"args"`
	Cwd            string     `json:"cwd"`
	TimeoutSeconds int        `json:"timeout_seconds"`
	AutoApprove    bool       `json:"auto_approve"`
	Model          string     `json:"model"`         // 选中的 model value id，空 = agent 默认
	ThoughtLevel   string     `json:"thought_level"` // 选中的 thought_level value id，空 = agent 默认
}
```

在同文件 `ACPConfig` 类型附近（紧随其后）新增探测结果类型：

```go
// ACPProbedOption 是探测 ACP agent 时发现的一个 select 型会话配置项。
type ACPProbedOption struct {
	ID           string           `json:"id"`
	Category     string           `json:"category"` // "model" | "thought_level" | "mode" | ""
	Name         string           `json:"name"`
	CurrentValue string           `json:"current_value"`
	Values       []ACPProbedValue `json:"values"`
}

type ACPProbedValue struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `cd backend && go test ./internal/domain/ -run TestACPConfigModelThoughtLevelRoundTrip -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
cd backend && gofmt -w internal/domain/portfolio.go internal/domain/portfolio_test.go
git add internal/domain/portfolio.go internal/domain/portfolio_test.go
git commit --no-verify -m "feat(domain): ACPConfig model/thought_level fields + probe result types

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

## Task 3: settings service — 持久化 model / thought_level

**Files:**
- Modify: `backend/internal/application/settings_service.go`（`ACPConfigUpdate`、`ACPConfigView`、`applyACPConfigPatch`、`View`）
- Test: `backend/internal/application/settings_service_test.go`

- [ ] **Step 1: 写失败测试**

在 `backend/internal/application/settings_service_test.go` 追加（沿用文件内已有的 settings repo 测试夹具风格；若已有构造 `NewSettingsService` 的辅助，复用之）：

```go
func TestUpdateAIConfigPersistsACPModelAndThoughtLevel(t *testing.T) {
	svc := newTestSettingsService(t) // 复用本文件已有的测试构造器
	ctx := context.Background()

	agent := "codex_cli"
	model := "gpt-5-codex"
	thought := "high"
	if err := svc.UpdateAIConfig(ctx, application.AIConfigUpdate{
		Provider: ptr("acp"),
		ACPConfig: &application.ACPConfigUpdate{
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
```

> 若本文件没有 `newTestSettingsService` / `ptr` 辅助，先看文件顶部既有测试如何构造 service 与字符串指针，沿用同一方式（多数仓库用内存 fake repo + 一个 `func ptr[T any](v T) *T`）。若确无 `ptr`，在测试文件加：`func ptr[T any](v T) *T { return &v }`。

- [ ] **Step 2: 运行测试确认失败**

Run: `cd backend && go test ./internal/application/ -run TestUpdateAIConfigPersistsACPModelAndThoughtLevel -v`
Expected: 编译失败 `unknown field Model in struct literal of ACPConfigUpdate`。

- [ ] **Step 3: 实现**

在 `settings_service.go` 的 `ACPConfigUpdate` 加两字段：

```go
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
```

在 `ACPConfigView` 加两字段：

```go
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
```

在 `applyACPConfigPatch` 末尾（`return current` 之前）加：

```go
	if patch.Model != nil {
		current.Model = *patch.Model
	}
	if patch.ThoughtLevel != nil {
		current.ThoughtLevel = *patch.ThoughtLevel
	}
```

在 `View` 方法构造 `ACPConfigView` 的字面量里补两字段：

```go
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
```

- [ ] **Step 4: 运行测试确认通过**

Run: `cd backend && go test ./internal/application/ -run TestUpdateAIConfigPersistsACPModelAndThoughtLevel -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
cd backend && gofmt -w internal/application/settings_service.go internal/application/settings_service_test.go
git add internal/application/settings_service.go internal/application/settings_service_test.go
git commit --no-verify -m "feat(settings): persist ACP model/thought_level

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

## Task 4: analyzer — 抽出共享 startACPSession helper（重构，保持现有测试绿）

**Files:**
- Modify: `backend/internal/infrastructure/ai/acp_analyzer.go`
- Test: `backend/internal/infrastructure/ai/acp_analyzer_test.go`（已有，不改，仅作回归）

- [ ] **Step 1: 先跑现有测试确认基线绿**

Run: `cd backend && go test ./internal/infrastructure/ai/ -run TestACPAnalyzerAnalyzePortfolioWithFakeAgent -v`
Expected: PASS（重构前的基线）

- [ ] **Step 2: 抽出 helper 并改写 GenerateText**

在 `acp_analyzer.go` 顶部 import 区加 `"log"`（与现有 import 合并）。

在 `GenerateText` 上方新增类型与 helper：

```go
type acpSession struct {
	conn    *acp.ClientSideConnection
	id      acp.SessionId
	options []acp.SessionConfigOption
	cleanup func()
}

// startACPSession 启动 agent 子进程、完成 Initialize + NewSession，返回会话句柄。
// 调用方负责在用完后调用 sess.cleanup()。传入的 ctx 应已带超时。
func startACPSession(ctx context.Context, config domain.AIConfig) (*acpSession, *acpAnalysisClient, error) {
	command, args := config.ACPConfig.CommandLine()
	cmd := exec.CommandContext(ctx, command, args...)
	if config.ACPConfig.Cwd != "" {
		cmd.Dir = config.ACPConfig.Cwd
	}
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, fmt.Errorf("acp stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, fmt.Errorf("acp stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, fmt.Errorf("start acp agent %q: %w", command, err)
	}
	cleanup := func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}

	client := &acpAnalysisClient{autoApprove: config.ACPConfig.AutoApprove}
	conn := acp.NewClientSideConnection(client, stdin, stdout)
	if _, err := conn.Initialize(ctx, acp.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersionNumber,
		ClientCapabilities: acp.ClientCapabilities{
			Fs: acp.FileSystemCapabilities{
				ReadTextFile:  true,
				WriteTextFile: true,
			},
		},
	}); err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("acp initialize: %w", err)
	}

	session, err := conn.NewSession(ctx, acp.NewSessionRequest{
		Cwd:        config.ACPConfig.Cwd,
		McpServers: []acp.McpServer{},
	})
	if err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("acp new session: %w", err)
	}
	return &acpSession{conn: conn, id: session.SessionId, options: session.ConfigOptions, cleanup: cleanup}, client, nil
}
```

把 `GenerateText` 改写为复用 helper（删除原先内联的启动/Initialize/NewSession 代码）：

```go
func (a ACPAnalyzer) GenerateText(ctx context.Context, systemPrompt string, userPrompt string, config domain.AIConfig) (string, error) {
	if err := config.Validate(); err != nil {
		return "", err
	}
	runCtx, cancel := context.WithTimeout(ctx, config.ACPConfig.Timeout())
	defer cancel()

	sess, client, err := startACPSession(runCtx, config)
	if err != nil {
		return "", err
	}
	defer sess.cleanup()

	prompt := systemPrompt + "\n\n" + userPrompt
	if _, err := sess.conn.Prompt(runCtx, acp.PromptRequest{
		SessionId: sess.id,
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

- [ ] **Step 3: 运行测试确认仍通过（重构无行为变化）**

Run: `cd backend && go test ./internal/infrastructure/ai/ -v`
Expected: PASS（含 `TestACPAnalyzerAnalyzePortfolioWithFakeAgent`）

- [ ] **Step 4: Commit**

```bash
cd backend && gofmt -w internal/infrastructure/ai/acp_analyzer.go
git add internal/infrastructure/ai/acp_analyzer.go
git commit --no-verify -m "refactor(ai): extract startACPSession helper

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

## Task 5: analyzer — 应用 model / thought_level（SetSessionConfigOption）

> 若 Task 1 spike 判定"协议路径不成立"，本任务的 `applyACPConfigOptions` 改为在 `startACPSession` 内注入 CLI 参数/env（见 Task 1 Step 3），测试相应改为断言子进程收到的参数。以下按协议路径编写。

**Files:**
- Modify: `backend/internal/infrastructure/ai/acp_analyzer.go`
- Test: `backend/internal/infrastructure/ai/acp_analyzer_test.go`

- [ ] **Step 1: 写失败测试（happy path：应用成功 + skip path：值不在候选则不发）**

在 `acp_analyzer_test.go` 追加：

```go
func TestACPAnalyzerAppliesModelConfigOption(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake agent uses sh")
	}
	dir := t.TempDir()
	agentPath := filepath.Join(dir, "fake-acp-agent.sh")
	setFile := filepath.Join(dir, "setconfig.json")
	// newSession 返回一个 category=model 的 select option，候选含 gpt-5。
	// 第 3 个请求应是 session/set_config_option，脚本把它写入 setFile。
	script := `#!/bin/sh
read line
printf '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false}}}\n'
read line
printf '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"sess-test","configOptions":[{"type":"select","id":"model","category":"model","name":"Model","currentValue":"a","options":[{"value":"gpt-5","name":"GPT-5"}]}]}}\n'
read line
echo "$line" > ` + setFile + `
printf '{"jsonrpc":"2.0","id":3,"result":{}}\n'
read line
printf '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"sess-test","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"ok"}}}}\n'
printf '{"jsonrpc":"2.0","id":4,"result":{}}\n'
while read line; do :; done
`
	if err := os.WriteFile(agentPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	analyzer := NewACPAnalyzer()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := analyzer.GenerateText(ctx, "sys", "user", domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:          domain.AIACPAgentCustom,
			Command:        agentPath,
			TimeoutSeconds: 3,
			Model:          "gpt-5",
		},
	})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	got, err := os.ReadFile(setFile)
	if err != nil {
		t.Fatalf("set_config_option not sent: %v", err)
	}
	s := string(got)
	if !strings.Contains(s, "set_config_option") || !strings.Contains(s, `"configId":"model"`) || !strings.Contains(s, `"value":"gpt-5"`) {
		t.Fatalf("unexpected set_config_option payload: %s", s)
	}
}

func TestACPAnalyzerSkipsUnavailableModelValue(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake agent uses sh")
	}
	dir := t.TempDir()
	agentPath := filepath.Join(dir, "fake-acp-agent.sh")
	setFile := filepath.Join(dir, "setconfig.json")
	// 候选只含 gpt-5；用户选了 nonexistent → 不应发 set_config_option，第 3 个请求直接是 prompt。
	script := `#!/bin/sh
read line
printf '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false}}}\n'
read line
printf '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"sess-test","configOptions":[{"type":"select","id":"model","category":"model","name":"Model","currentValue":"gpt-5","options":[{"value":"gpt-5","name":"GPT-5"}]}]}}\n'
read line
printf '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"sess-test","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"ok"}}}}\n'
printf '{"jsonrpc":"2.0","id":3,"result":{}}\n'
while read line; do :; done
`
	if err := os.WriteFile(agentPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	analyzer := NewACPAnalyzer()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	report, err := analyzer.GenerateText(ctx, "sys", "user", domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:          domain.AIACPAgentCustom,
			Command:        agentPath,
			TimeoutSeconds: 3,
			Model:          "nonexistent",
		},
	})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	if report != "ok" {
		t.Fatalf("unexpected report: %q", report)
	}
	if _, err := os.Stat(setFile); !os.IsNotExist(err) {
		t.Fatalf("set_config_option should NOT have been sent")
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `cd backend && go test ./internal/infrastructure/ai/ -run 'TestACPAnalyzerAppliesModelConfigOption|TestACPAnalyzerSkipsUnavailableModelValue' -v`
Expected: `TestACPAnalyzerAppliesModelConfigOption` 失败（setFile 不存在，因为还没实现应用逻辑）。

- [ ] **Step 3: 实现应用逻辑**

在 `acp_analyzer.go` 新增应用函数：

```go
func applyACPConfigOptions(ctx context.Context, sess *acpSession, config domain.AIConfig) {
	applyOne := func(category, value string) {
		if value == "" {
			return
		}
		for _, opt := range sess.options {
			if opt.Select == nil || opt.Select.Category == nil {
				continue
			}
			if string(*opt.Select.Category) != category {
				continue
			}
			if !selectHasValue(opt.Select.Options, value) {
				log.Printf("acp: option %s has no value %q; using agent default", category, value)
				return
			}
			if _, err := sess.conn.SetSessionConfigOption(ctx, acp.SetSessionConfigOptionRequest{
				ValueId: &acp.SetSessionConfigOptionValueId{
					ConfigId:  opt.Select.Id,
					SessionId: sess.id,
					Value:     acp.SessionConfigValueId(value),
				},
			}); err != nil {
				log.Printf("acp: set %s=%q failed: %v", category, value, err)
			}
			return
		}
	}
	applyOne(string(acp.SessionConfigOptionCategoryModel), config.ACPConfig.Model)
	applyOne(string(acp.SessionConfigOptionCategoryThoughtLevel), config.ACPConfig.ThoughtLevel)
}

func selectHasValue(opts acp.SessionConfigSelectOptions, value string) bool {
	contains := func(list []acp.SessionConfigSelectOption) bool {
		for _, o := range list {
			if string(o.Value) == value {
				return true
			}
		}
		return false
	}
	if opts.Ungrouped != nil && contains(*opts.Ungrouped) {
		return true
	}
	if opts.Grouped != nil {
		for _, g := range *opts.Grouped {
			if contains(g.Options) {
				return true
			}
		}
	}
	return false
}
```

在 `GenerateText` 里 `defer sess.cleanup()` 之后、构造 prompt 之前插入一行：

```go
	applyACPConfigOptions(runCtx, sess, config)
```

- [ ] **Step 4: 运行测试确认通过（含回归）**

Run: `cd backend && go test ./internal/infrastructure/ai/ -v`
Expected: PASS（新两个 + 既有 `TestACPAnalyzerAnalyzePortfolioWithFakeAgent`）

- [ ] **Step 5: Commit**

```bash
cd backend && gofmt -w internal/infrastructure/ai/acp_analyzer.go internal/infrastructure/ai/acp_analyzer_test.go
git add internal/infrastructure/ai/acp_analyzer.go internal/infrastructure/ai/acp_analyzer_test.go
git commit --no-verify -m "feat(ai): apply ACP model/thought_level via set_config_option

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

## Task 6: analyzer — ProbeOptions 方法

> 若 spike 判定协议路径不成立，本方法改为返回 per-agent 静态候选；下方按协议路径编写。

**Files:**
- Modify: `backend/internal/infrastructure/ai/acp_analyzer.go`
- Test: `backend/internal/infrastructure/ai/acp_analyzer_test.go`

- [ ] **Step 1: 写失败测试**

```go
func TestACPAnalyzerProbeOptions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake agent uses sh")
	}
	dir := t.TempDir()
	agentPath := filepath.Join(dir, "fake-acp-agent.sh")
	script := `#!/bin/sh
read line
printf '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":false}}}\n'
read line
printf '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"sess-test","configOptions":[{"type":"select","id":"model","category":"model","name":"Model","currentValue":"gpt-5","options":[{"value":"gpt-5","name":"GPT-5"},{"value":"o3","name":"O3"}]},{"type":"select","id":"reasoning","category":"thought_level","name":"Reasoning","currentValue":"medium","options":[{"value":"low","name":"Low"},{"value":"high","name":"High"}]}]}}\n'
while read line; do :; done
`
	if err := os.WriteFile(agentPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	analyzer := NewACPAnalyzer()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	opts, err := analyzer.ProbeOptions(ctx, domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:          domain.AIACPAgentCustom,
			Command:        agentPath,
			TimeoutSeconds: 3,
		},
	})
	if err != nil {
		t.Fatalf("ProbeOptions: %v", err)
	}
	if len(opts) != 2 {
		t.Fatalf("expected 2 options, got %d: %+v", len(opts), opts)
	}
	var model *domain.ACPProbedOption
	for i := range opts {
		if opts[i].Category == "model" {
			model = &opts[i]
		}
	}
	if model == nil {
		t.Fatal("no model option")
	}
	if model.CurrentValue != "gpt-5" || len(model.Values) != 2 || model.Values[1].ID != "o3" {
		t.Fatalf("unexpected model option: %+v", model)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `cd backend && go test ./internal/infrastructure/ai/ -run TestACPAnalyzerProbeOptions -v`
Expected: 编译失败 `analyzer.ProbeOptions undefined`。

- [ ] **Step 3: 实现 ProbeOptions + 映射**

```go
// ProbeOptions 临时建一个 session，读取 agent 声明的所有 select 型配置项后立即拆除会话。
func (a ACPAnalyzer) ProbeOptions(ctx context.Context, config domain.AIConfig) ([]domain.ACPProbedOption, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}
	runCtx, cancel := context.WithTimeout(ctx, config.ACPConfig.Timeout())
	defer cancel()

	sess, _, err := startACPSession(runCtx, config)
	if err != nil {
		return nil, err
	}
	defer sess.cleanup()
	return mapProbedOptions(sess.options), nil
}

func mapProbedOptions(options []acp.SessionConfigOption) []domain.ACPProbedOption {
	out := make([]domain.ACPProbedOption, 0, len(options))
	for _, opt := range options {
		if opt.Select == nil {
			continue
		}
		sel := opt.Select
		category := ""
		if sel.Category != nil {
			category = string(*sel.Category)
		}
		out = append(out, domain.ACPProbedOption{
			ID:           string(sel.Id),
			Category:     category,
			Name:         sel.Name,
			CurrentValue: string(sel.CurrentValue),
			Values:       flattenSelectValues(sel.Options),
		})
	}
	return out
}

func flattenSelectValues(opts acp.SessionConfigSelectOptions) []domain.ACPProbedValue {
	var out []domain.ACPProbedValue
	add := func(list []acp.SessionConfigSelectOption) {
		for _, o := range list {
			out = append(out, domain.ACPProbedValue{ID: string(o.Value), Name: o.Name})
		}
	}
	if opts.Ungrouped != nil {
		add(*opts.Ungrouped)
	}
	if opts.Grouped != nil {
		for _, g := range *opts.Grouped {
			add(g.Options)
		}
	}
	return out
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `cd backend && go test ./internal/infrastructure/ai/ -run TestACPAnalyzerProbeOptions -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
cd backend && gofmt -w internal/infrastructure/ai/acp_analyzer.go internal/infrastructure/ai/acp_analyzer_test.go
git add internal/infrastructure/ai/acp_analyzer.go internal/infrastructure/ai/acp_analyzer_test.go
git commit --no-verify -m "feat(ai): ACPAnalyzer.ProbeOptions to discover agent config options

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

## Task 7: 后端探测缓存（带 TTL 的装饰器）

**Files:**
- Create: `backend/internal/infrastructure/ai/probe_cache.go`
- Test: `backend/internal/infrastructure/ai/probe_cache_test.go`

- [ ] **Step 1: 写失败测试**

`backend/internal/infrastructure/ai/probe_cache_test.go`:

```go
package ai

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

type fakeProber struct {
	calls int
	opts  []domain.ACPProbedOption
}

func (f *fakeProber) ProbeOptions(ctx context.Context, config domain.AIConfig) ([]domain.ACPProbedOption, error) {
	f.calls++
	return f.opts, nil
}

func acpCfg(agent string) domain.AIConfig {
	return domain.AIConfig{Provider: domain.AIProviderACP, ACPConfig: domain.ACPConfig{Agent: domain.AIACPAgent(agent)}}
}

func TestCachingProberServesFromCacheWithinTTL(t *testing.T) {
	inner := &fakeProber{opts: []domain.ACPProbedOption{{ID: "model"}}}
	now := int64(1000)
	c := NewCachingProber(inner, 600)
	c.now = func() int64 { return now }

	ctx := context.Background()
	if _, err := c.ProbeOptions(ctx, acpCfg("codex_cli")); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ProbeOptions(ctx, acpCfg("codex_cli")); err != nil {
		t.Fatal(err)
	}
	if inner.calls != 1 {
		t.Fatalf("expected 1 inner call (cache hit), got %d", inner.calls)
	}

	now = 2000 // 超过 TTL(600)
	if _, err := c.ProbeOptions(ctx, acpCfg("codex_cli")); err != nil {
		t.Fatal(err)
	}
	if inner.calls != 2 {
		t.Fatalf("expected re-probe after TTL, got %d calls", inner.calls)
	}

	// 不同 agent → 不同 key → 不命中
	if _, err := c.ProbeOptions(ctx, acpCfg("claude_code_cli")); err != nil {
		t.Fatal(err)
	}
	if inner.calls != 3 {
		t.Fatalf("expected separate cache key per agent, got %d calls", inner.calls)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `cd backend && go test ./internal/infrastructure/ai/ -run TestCachingProberServesFromCacheWithinTTL -v`
Expected: 编译失败 `undefined: NewCachingProber`。

- [ ] **Step 3: 实现缓存装饰器**

`backend/internal/infrastructure/ai/probe_cache.go`:

```go
package ai

import (
	"context"
	"strings"
	"sync"
	"time"

	"market-backend/internal/domain"
)

// ACPProber 是探测 ACP agent 配置项的能力（ACPAnalyzer 实现）。
type ACPProber interface {
	ProbeOptions(ctx context.Context, config domain.AIConfig) ([]domain.ACPProbedOption, error)
}

type probeCacheEntry struct {
	options []domain.ACPProbedOption
	expires int64
}

// CachingProber 在 inner 外包一层带 TTL 的内存缓存，按 agent+命令签名缓存，
// 避免重复起 npx 子进程。
type CachingProber struct {
	inner ACPProber
	ttl   int64
	now   func() int64
	mu    sync.Mutex
	cache map[string]probeCacheEntry
}

func NewCachingProber(inner ACPProber, ttlSeconds int64) *CachingProber {
	return &CachingProber{
		inner: inner,
		ttl:   ttlSeconds,
		now:   func() int64 { return time.Now().Unix() },
		cache: make(map[string]probeCacheEntry),
	}
}

func (p *CachingProber) ProbeOptions(ctx context.Context, config domain.AIConfig) ([]domain.ACPProbedOption, error) {
	key := probeCacheKey(config)
	p.mu.Lock()
	if e, ok := p.cache[key]; ok && e.expires > p.now() {
		opts := e.options
		p.mu.Unlock()
		return opts, nil
	}
	p.mu.Unlock()

	opts, err := p.inner.ProbeOptions(ctx, config)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	p.cache[key] = probeCacheEntry{options: opts, expires: p.now() + p.ttl}
	p.mu.Unlock()
	return opts, nil
}

func probeCacheKey(config domain.AIConfig) string {
	c := config.ACPConfig
	parts := append([]string{string(c.Agent), c.Command, c.Cwd}, c.Args...)
	return strings.Join(parts, "\x00")
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `cd backend && go test ./internal/infrastructure/ai/ -run TestCachingProberServesFromCacheWithinTTL -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
cd backend && gofmt -w internal/infrastructure/ai/probe_cache.go internal/infrastructure/ai/probe_cache_test.go
git add internal/infrastructure/ai/probe_cache.go internal/infrastructure/ai/probe_cache_test.go
git commit --no-verify -m "feat(ai): CachingProber TTL decorator for ACP probe

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

## Task 8: http — 探测 endpoint + 路由 + 装配

**Files:**
- Modify: `backend/internal/interfaces/http/handlers_settings.go`（`SettingsHandler` 加 `prober`、新增 `ProbeACP`）
- Modify: `backend/internal/interfaces/http/router.go`（`RouterArgs` 加 `ACPProber`、构造 `SettingsHandler`、注册路由）
- Modify: `backend/main.go`（装配 `ACPProber`）
- Test: `backend/internal/interfaces/http/handlers_settings_test.go`

- [ ] **Step 1: 写失败测试**

在 `handlers_settings_test.go` 追加（沿用文件内既有的 gin 测试装配方式；下例自带最小路由装配，可直接用）：

```go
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
		{ID: "approval", Category: "mode", Name: "Approval"}, // 应被过滤掉
	}}}
	r := gin.New()
	r.POST("/settings/acp/probe", h.ProbeACP)

	body := `{"agent":"codex_cli"}`
	req := httptest.NewRequest(http.MethodPost, "/settings/acp/probe", strings.NewReader(body))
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
```

确认测试文件 import 含 `context`、`encoding/json`、`errors`、`net/http`、`net/http/httptest`、`strings`、`testing`、`github.com/gin-gonic/gin`、`market-backend/internal/domain`。

- [ ] **Step 2: 运行测试确认失败**

Run: `cd backend && go test ./internal/interfaces/http/ -run 'TestProbeACP' -v`
Expected: 编译失败 `h.prober undefined` / `h.ProbeACP undefined`。

- [ ] **Step 3: 实现 handler**

在 `handlers_settings.go` 顶部 import 加 `"context"`（若无）。修改 `SettingsHandler` 并新增类型与方法：

```go
type ACPProber interface {
	ProbeOptions(ctx context.Context, config domain.AIConfig) ([]domain.ACPProbedOption, error)
}

type SettingsHandler struct {
	useCase SettingsUseCase
	prober  ACPProber
}

type probeACPRequest struct {
	Agent   string   `json:"agent"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
	Cwd     string   `json:"cwd"`
}

type probeACPResponse struct {
	Options []domain.ACPProbedOption `json:"options"`
}

func (h SettingsHandler) ProbeACP(c *gin.Context) {
	var req probeACPRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	cfg := domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:   domain.AIACPAgent(req.Agent),
			Command: req.Command,
			Args:    req.Args,
			Cwd:     req.Cwd,
		},
	}
	opts, err := h.prober.ProbeOptions(c.Request.Context(), cfg)
	if err != nil {
		writeError(c, http.StatusBadGateway, "ACP_PROBE_FAILED", err.Error())
		return
	}
	filtered := make([]domain.ACPProbedOption, 0, len(opts))
	for _, o := range opts {
		if o.Category == "model" || o.Category == "thought_level" {
			filtered = append(filtered, o)
		}
	}
	c.JSON(http.StatusOK, probeACPResponse{Options: filtered})
}
```

- [ ] **Step 4: 装配路由与依赖**

在 `router.go` 的 `RouterArgs` 加字段：

```go
	ACPProber ACPProber
```

把构造改为：

```go
	settings := SettingsHandler{useCase: args.SettingsUseCase, prober: args.ACPProber}
```

在 settings 路由附近（`api.PUT("/settings", ...)` 之后）注册：

```go
		api.POST("/settings/acp/probe", requireJSONContentType(), settings.ProbeACP)
```

在 `backend/main.go` 构造 `httpapi.NewRouter(httpapi.RouterArgs{...})` 的字面量里加一行（与 `SettingsUseCase: settingsService` 同块）：

```go
		ACPProber: ai.NewCachingProber(ai.NewACPAnalyzer(), 600),
```

确认 `main.go` 已 import `market-backend/internal/infrastructure/ai`（它已用 `ai.NewAnalyzerDispatcher()`，故已 import）。

- [ ] **Step 5: 运行测试确认通过 + 全后端回归**

Run: `cd backend && go test ./internal/interfaces/http/ -run 'TestProbeACP' -v && go build ./... && go test ./...`
Expected: PASS；`go build ./...` 无错（确认 main.go 装配编译通过）。

- [ ] **Step 6: Commit**

```bash
cd backend && gofmt -w internal/interfaces/http/handlers_settings.go internal/interfaces/http/router.go internal/interfaces/http/handlers_settings_test.go main.go
git add internal/interfaces/http/handlers_settings.go internal/interfaces/http/router.go internal/interfaces/http/handlers_settings_test.go main.go
git commit --no-verify -m "feat(http): POST /settings/acp/probe endpoint + wiring

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

## Task 9: 前端 settings-api — probe 调用 + 类型

**Files:**
- Modify: `frontend/src/lib/settings-api.ts`

- [ ] **Step 1: 加类型、扩展 ACPConfigView / AIConfigUpdate、加 probe 函数**

在 `settings-api.ts` 的 `ACPConfigView` 加两字段：

```ts
export type ACPConfigView = {
  agent: ACPAgent
  command: string
  args: string[]
  cwd: string
  timeout_seconds: number
  auto_approve: boolean
  model: string
  thought_level: string
}
```

在 `AIConfigUpdate` 的 `acp_config` 里加两字段：

```ts
  acp_config: Partial<{
    agent: ACPAgent
    command: string
    args: string[]
    cwd: string
    timeout_seconds: number
    auto_approve: boolean
    model: string
    thought_level: string
  }>
```

文件末尾新增探测类型与调用：

```ts
export type ACPProbedValue = { id: string; name: string }
export type ACPProbedOption = {
  id: string
  category: string
  name: string
  current_value: string
  values: ACPProbedValue[]
}
export type ACPProbeRequest = {
  agent: ACPAgent
  command?: string
  args?: string[]
  cwd?: string
}

export async function probeACPOptions(req: ACPProbeRequest): Promise<ACPProbedOption[]> {
  const res = await client.post<{ options: ACPProbedOption[] }>('/settings/acp/probe', req)
  return res.data.options ?? []
}
```

- [ ] **Step 2: 类型检查通过**

Run: `export PATH="<node-v20.20.0-bin>:$PATH" && cd frontend && npx tsc --noEmit`
Expected: 无类型错误。

- [ ] **Step 3: Commit**

```bash
cd frontend && git add src/lib/settings-api.ts
git commit --no-verify -m "feat(settings-api): ACP probe call + model/thought_level types

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

## Task 10: 前端 SettingsPage — 探测按钮、下拉、降级、保存映射

**Files:**
- Modify: `frontend/src/pages/SettingsPage.tsx`
- Create: `frontend/src/pages/SettingsPage.test.tsx`

- [ ] **Step 1: 写失败测试**

`frontend/src/pages/SettingsPage.test.tsx`:

```tsx
import { describe, expect, it, vi, afterEach, beforeEach } from 'vitest'
import { render, screen, cleanup, fireEvent, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'

const probeACPOptions = vi.fn()
vi.mock('@/lib/settings-api', () => ({
  fetchSettings: vi.fn().mockResolvedValue({
    ai_config: {
      provider: 'acp',
      base_url: '',
      api_key: '',
      api_key_set: false,
      model_name: '',
      tushare_token: '',
      tushare_token_set: false,
      acp_config: {
        agent: 'codex_cli',
        command: '',
        args: [],
        cwd: '',
        timeout_seconds: 120,
        auto_approve: false,
        model: '',
        thought_level: '',
      },
    },
    source_config: { market_quotes_enabled: true, information_sources: [] },
  }),
  updateSettings: vi.fn().mockResolvedValue(undefined),
  probeACPOptions: (...args: unknown[]) => probeACPOptions(...args),
}))

import { SettingsPage } from './SettingsPage'

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <SettingsPage />
    </QueryClientProvider>,
  )
}

beforeEach(() => probeACPOptions.mockReset())
afterEach(() => cleanup())

describe('SettingsPage ACP probe', () => {
  it('renders model options after clicking probe', async () => {
    probeACPOptions.mockResolvedValue([
      {
        id: 'model',
        category: 'model',
        name: 'Model',
        current_value: 'gpt-5',
        values: [{ id: 'gpt-5', name: 'GPT-5' }, { id: 'o3', name: 'O3' }],
      },
    ])
    renderPage()
    // 等设置加载完成，探测按钮出现
    const probeBtn = await screen.findByRole('button', { name: /探测可选项/ })
    fireEvent.click(probeBtn)
    await waitFor(() => expect(probeACPOptions).toHaveBeenCalledWith({ agent: 'codex_cli', command: '', args: [], cwd: '' }))
    // 模型下拉出现 O3 选项
    expect(await screen.findByRole('option', { name: 'O3' })).toBeInTheDocument()
  })
})
```

- [ ] **Step 2: 运行测试确认失败**

Run: `export PATH="<node-v20.20.0-bin>:$PATH" && cd frontend && npx vitest run src/pages/SettingsPage.test.tsx`
Expected: FAIL（找不到「探测可选项」按钮 / 找不到 O3 option）。

- [ ] **Step 3: 实现 SettingsPage 改动**

在 `SettingsPage.tsx` 顶部 import 增补：

```tsx
import { fetchSettings, updateSettings, probeACPOptions, type SettingsView, type ACPProbedOption } from '@/lib/settings-api'
```

在 `formSchema` 的 ACP 字段区加两项：

```tsx
  acp_model: z.string(),
  acp_thought_level: z.string(),
```

在 `form` 的 `values`（`data ? {...}` 分支）ACP 区补默认值：

```tsx
          acp_model: data.ai_config.acp_config?.model ?? '',
          acp_thought_level: data.ai_config.acp_config?.thought_level ?? '',
```

在组件内（`useWatch` 区附近）加探测相关的本地状态与命令值读取：

```tsx
  const acpCommand = useWatch({ control: form.control, name: 'acp_command' })
  const acpArgs = useWatch({ control: form.control, name: 'acp_args' })
  const acpCwd = useWatch({ control: form.control, name: 'acp_cwd' })

  const probeMutation = useMutation({
    mutationFn: () =>
      probeACPOptions({
        agent: acpAgent || 'codex_cli',
        command: acpAgent === 'custom' ? acpCommand : '',
        args:
          acpAgent === 'custom'
            ? (acpArgs ?? '').split('\n').map((a) => a.trim()).filter(Boolean)
            : [],
        cwd: acpAgent === 'custom' ? acpCwd : '',
      }),
  })

  const probedOptions: ACPProbedOption[] = probeMutation.data ?? []
  const modelOption = probedOptions.find((o) => o.category === 'model')
  const thoughtOption = probedOptions.find((o) => o.category === 'thought_level')
```

> 注意：`acpAgent === 'custom'` 时 `acp_command/args/cwd` 字段才渲染。探测请求里 preset agent 传空 command/args/cwd（后端用 `agent` 决定命令行）。测试用 codex_cli，故传 `{ agent: 'codex_cli', command: '', args: [], cwd: '' }`。

在 `{isACPProvider && (<>...</>)}` 区块内，agent 下拉之后、custom 字段之前，插入探测按钮与 model / thought_level 控件：

```tsx
                <div className="space-y-2 md:col-span-2">
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => probeMutation.mutate()}
                    disabled={probeMutation.isPending}
                  >
                    {probeMutation.isPending ? '探测中…' : '探测可选项'}
                  </Button>
                  {probeMutation.isError && (
                    <p className="text-xs text-destructive">探测失败，可在下方手动输入模型与思考程度</p>
                  )}
                </div>
                <div className="space-y-2">
                  <Label htmlFor="acp_model">Model</Label>
                  {modelOption ? (
                    <select
                      id="acp_model"
                      className="h-10 w-full rounded-md border border-input bg-background px-3 text-sm"
                      {...form.register('acp_model')}
                    >
                      <option value="">默认（不指定）</option>
                      {modelOption.values.map((v) => (
                        <option key={v.id} value={v.id}>
                          {v.name}
                        </option>
                      ))}
                    </select>
                  ) : (
                    <Input id="acp_model" placeholder="留空 = agent 默认" {...form.register('acp_model')} />
                  )}
                </div>
                <div className="space-y-2">
                  <Label htmlFor="acp_thought_level">Thought Level</Label>
                  {thoughtOption ? (
                    <select
                      id="acp_thought_level"
                      className="h-10 w-full rounded-md border border-input bg-background px-3 text-sm"
                      {...form.register('acp_thought_level')}
                    >
                      <option value="">默认（不指定）</option>
                      {thoughtOption.values.map((v) => (
                        <option key={v.id} value={v.id}>
                          {v.name}
                        </option>
                      ))}
                    </select>
                  ) : (
                    <Input
                      id="acp_thought_level"
                      placeholder="留空 = agent 默认"
                      {...form.register('acp_thought_level')}
                    />
                  )}
                </div>
```

在 `mutation` 的 ACP 提交分支里，把 model/thought_level 并入 `acp_config`（custom 与非 custom 两个分支都要带上）：

```tsx
          : {
              ai_config: {
                provider: values.provider,
                acp_config:
                  values.acp_agent === 'custom'
                    ? {
                        agent: values.acp_agent,
                        command: values.acp_command,
                        args: values.acp_args
                          .split('\n')
                          .map((arg) => arg.trim())
                          .filter(Boolean),
                        cwd: values.acp_cwd,
                        timeout_seconds: values.acp_timeout_seconds,
                        auto_approve: values.acp_auto_approve,
                        model: values.acp_model,
                        thought_level: values.acp_thought_level,
                      }
                    : {
                        agent: values.acp_agent,
                        model: values.acp_model,
                        thought_level: values.acp_thought_level,
                      },
              },
            },
```

- [ ] **Step 4: 运行测试确认通过**

Run: `export PATH="<node-v20.20.0-bin>:$PATH" && cd frontend && npx vitest run src/pages/SettingsPage.test.tsx`
Expected: PASS

- [ ] **Step 5: 全前端回归 + 类型检查**

Run: `export PATH="<node-v20.20.0-bin>:$PATH" && cd frontend && npx tsc --noEmit && npm test`
Expected: 类型无错；vitest 全绿。

- [ ] **Step 6: Commit**

```bash
cd frontend && git add src/pages/SettingsPage.tsx src/pages/SettingsPage.test.tsx
git commit --no-verify -m "feat(settings-ui): ACP probe button + model/thought_level selectors

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

## Task 11: 端到端手动验收（需真实 agent）

**Files:** 无

- [ ] **Step 1: 启动前后端**

按 `start.sh` 或 README 启动 backend + frontend，登录。

- [ ] **Step 2: 走一遍配置**

设置页 → AI Provider 选 ACP → 选 Codex CLI → 点「探测可选项」→ 确认 model / thought_level 下拉被填充（若 spike 判定回退路径，则为静态候选）→ 选定后保存。

- [ ] **Step 3: 跑一次分析确认生效**

发起一次组合/快速分析任务，确认任务成功完成；在 backend 日志确认无 "using agent default"（即所选项被成功 set），或 agent 行为符合所选模型/思考档位。

- [ ] **Step 4: 降级路径**

把 agent 切到一个不存在的 custom command → 点探测 → 确认前端提示"探测失败，可手动输入"，且 model/thought_level 退化为文本框。

---

## Spike 结论（Task 1 完成后填写）

> 待 Task 1 实跑后记录 codex-acp@0.16.0 与 claude-code-acp@0.16.2 的 `configOptions` 实测结果，并标注最终采用协议路径还是回退路径。

---

## 自检对照（spec 覆盖）

- 数据模型 model/thought_level → Task 2、3
- 探测 endpoint（POST、custom 也探测、60s/120s 超时、缓存）→ Task 6、7、8
- 应用配置（NewSession 后、Prompt 前，best-effort）→ Task 5
- 前端 UI（显式探测按钮、下拉、降级文本框、保存映射、原始 name）→ Task 9、10
- 错误处理/降级（probe 失败 502 + 前端提示、匹配不到静默默认）→ Task 5、8、10
- 测试（domain/analyzer/probe/handler/前端）→ 各 Task Step
- spike（阻塞第一步）→ Task 1
