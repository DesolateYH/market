package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"sync"
	"unsafe"

	"market-backend/internal/domain"

	acp "github.com/coder/acp-go-sdk"
)

type ACPAnalyzer struct{}

func NewACPAnalyzer() ACPAnalyzer {
	return ACPAnalyzer{}
}

type acpAnalysisClient struct {
	autoApprove bool
	mu          sync.Mutex
	chunks      []string
}

func (c *acpAnalysisClient) RequestPermission(_ context.Context, params acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	if !c.autoApprove {
		return acp.RequestPermissionResponse{
			Outcome: acp.RequestPermissionOutcome{Cancelled: &acp.RequestPermissionOutcomeCancelled{}},
		}, nil
	}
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

func (c *acpAnalysisClient) CreateTerminal(context.Context, acp.CreateTerminalRequest) (acp.CreateTerminalResponse, error) {
	return acp.CreateTerminalResponse{TerminalId: "market-disabled"}, nil
}

func (c *acpAnalysisClient) KillTerminal(context.Context, acp.KillTerminalRequest) (acp.KillTerminalResponse, error) {
	return acp.KillTerminalResponse{}, nil
}

func (c *acpAnalysisClient) TerminalOutput(context.Context, acp.TerminalOutputRequest) (acp.TerminalOutputResponse, error) {
	return acp.TerminalOutputResponse{Output: "", Truncated: false}, nil
}

func (c *acpAnalysisClient) ReleaseTerminal(context.Context, acp.ReleaseTerminalRequest) (acp.ReleaseTerminalResponse, error) {
	return acp.ReleaseTerminalResponse{}, nil
}

func (c *acpAnalysisClient) WaitForTerminalExit(context.Context, acp.WaitForTerminalExitRequest) (acp.WaitForTerminalExitResponse, error) {
	return acp.WaitForTerminalExitResponse{}, nil
}

func (c *acpAnalysisClient) Report() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return strings.Join(c.chunks, "")
}

type acpSession struct {
	conn    *acp.ClientSideConnection
	id      acp.SessionId
	options []acp.SessionConfigOption
	cleanup func()
}

// resolveAgentCommand prefers a globally-installed agent binary over the
// `npx -y <pkg>@<ver>` launch from CommandLine(). npx re-resolves the version
// against registry.npmjs.org on every launch (the image's npm cache is cleaned),
// so each AI call would depend on registry egress through the foreign proxy —
// a proxy hiccup then kills the launch and surfaces as "acp prompt: Internal
// error". The production image bakes the agents globally at the exact pinned
// versions, so the direct binary needs no npm and no network at all; dev
// machines without a global install keep the npx fallback.
func resolveAgentCommand(config domain.AIConfig) (string, []string) {
	if bin := acpGlobalBin(config.ACPConfig.Agent); bin != "" {
		if path, err := exec.LookPath(bin); err == nil {
			return path, nil
		}
	}
	return config.ACPConfig.CommandLine()
}

func acpGlobalBin(agent domain.AIACPAgent) string {
	switch agent {
	case domain.AIACPAgentClaudeCode:
		return "claude-code-acp"
	case domain.AIACPAgentCodex:
		return "codex-acp"
	default:
		return ""
	}
}

// envWithout returns env with any "KEY=..." entries for the given keys removed.
func envWithout(env []string, keys ...string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		drop := false
		for _, k := range keys {
			if strings.HasPrefix(kv, k+"=") {
				drop = true
				break
			}
		}
		if !drop {
			out = append(out, kv)
		}
	}
	return out
}

// startACPSession 启动 agent 子进程、完成 Initialize + NewSession，返回会话句柄。
// 调用方负责在用完后调用 sess.cleanup()。传入的 ctx 应已带超时。
func startACPSession(ctx context.Context, config domain.AIConfig) (*acpSession, *acpAnalysisClient, error) {
	command, args := resolveAgentCommand(config)
	cmd := exec.CommandContext(ctx, command, args...)
	if config.ACPConfig.Cwd != "" {
		cmd.Dir = config.ACPConfig.Cwd
	}
	// Strip CLAUDECODE: claude-code-acp refuses to launch when it detects it's
	// nested inside a Claude Code session. This headless ACP call is not an
	// interactive nested session, so the child must not inherit that marker.
	cmd.Env = envWithout(os.Environ(), "CLAUDECODE")
	// Run the agent in its own process group so cleanup can kill the whole tree
	// (the agent may spawn children, e.g. codex's MCP workers, that outlive it).
	configureProcessGroup(cmd)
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
		killProcessTree(cmd)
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

// applyClaudeCodeModel 通过 claude-code-acp 私有的 `session/set_model` 请求设置模型。
// 该 agent 不暴露 ACP 的 configOptions（session/new 不返回），applyACPConfigOptions
// 对它是空转——此前用户选的模型被静默忽略，永远跑 agent 默认档。实测（2026-07-22）
// set_model 接受别名（sonnet/haiku）和完整模型 id（claude-opus-4-8 等）。
// acp-go-sdk v0.13.5 没有 session/set_model 的类型化封装（CallExtension 又只放行
// "_" 前缀方法），只能经 reflect 取出底层 *acp.Connection 走公开的 SendRequest；
// SDK 升级若改了字段布局，TestClaudeCodeModelSentViaSetModel 会当场失败。
func applyClaudeCodeModel(ctx context.Context, sess *acpSession, config domain.AIConfig) error {
	if config.ACPConfig.Agent != domain.AIACPAgentClaudeCode {
		return nil
	}
	model := strings.TrimSpace(config.ACPConfig.Model)
	if model == "" || model == "default" {
		return nil
	}
	conn, err := acpRawConnection(sess.conn)
	if err != nil {
		return err
	}
	if _, err := acp.SendRequest[json.RawMessage](conn, ctx, "session/set_model", map[string]any{
		"sessionId": string(sess.id),
		"modelId":   model,
	}); err != nil {
		return fmt.Errorf("acp set model %q: %w", model, err)
	}
	return nil
}

func acpRawConnection(c *acp.ClientSideConnection) (*acp.Connection, error) {
	f := reflect.ValueOf(c).Elem().FieldByName("conn")
	if !f.IsValid() || f.Kind() != reflect.Pointer {
		return nil, fmt.Errorf("acp: ClientSideConnection.conn field not found (sdk layout changed?)")
	}
	conn := *(**acp.Connection)(unsafe.Pointer(f.UnsafeAddr()))
	if conn == nil {
		return nil, fmt.Errorf("acp: underlying connection is nil")
	}
	return conn, nil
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
	if opts.Ungrouped != nil && contains([]acp.SessionConfigSelectOption(*opts.Ungrouped)) {
		return true
	}
	if opts.Grouped != nil {
		for _, g := range []acp.SessionConfigSelectGroup(*opts.Grouped) {
			if contains(g.Options) {
				return true
			}
		}
	}
	return false
}

// ProbeOptions 临时建一个 session，读取 agent 声明的所有 select 型配置项后立即拆除会话。
func (a ACPAnalyzer) ProbeOptions(ctx context.Context, config domain.AIConfig) ([]domain.ACPProbedOption, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}
	// claude-code-acp 的 session/new 从不返回 configOptions（见 withProbeFallback 注释），
	// 探测必然降级到写死的候选。所以对 claude-code 直接返回固定 enum，省掉一次需要登录态 +
	// 出网代理的 ACP 会话（在服务器上探测很慢且易失败）。
	if config.ACPConfig.Agent == domain.AIACPAgentClaudeCode {
		return claudeCodeFallbackOptions(), nil
	}
	runCtx, cancel := context.WithTimeout(ctx, config.ACPConfig.Timeout())
	defer cancel()

	sess, _, err := startACPSession(runCtx, config)
	if err != nil {
		return nil, err
	}
	defer sess.cleanup()
	return withProbeFallback(config.ACPConfig.Agent, mapProbedOptions(sess.options)), nil
}

// withProbeFallback 为探测不到 model/thought_level 的 agent 补上写死的候选项。
//
// claude-code-acp@0.16.x 的 session/new 不返回 ACP 的 configOptions：model 列在顶层
// models.availableModels（对应 session/set_model），且根本没有 thought_level/effort 概念。
// acp-go-sdk v0.13.5 的 NewSessionResponse 解析不到这块，导致探测结果为空、前端降级成文本框。
// 这里按实测可选项写死，保证前端仍能展示下拉框。仅补缺失的 category，未来 SDK 支持后探测到的
// 真实选项优先。
func withProbeFallback(agent domain.AIACPAgent, probed []domain.ACPProbedOption) []domain.ACPProbedOption {
	if agent != domain.AIACPAgentClaudeCode {
		return probed
	}
	hasCategory := func(cat string) bool {
		for _, o := range probed {
			if o.Category == cat {
				return true
			}
		}
		return false
	}
	for _, fb := range claudeCodeFallbackOptions() {
		if !hasCategory(fb.Category) {
			probed = append(probed, fb)
		}
	}
	return probed
}

// claudeCodeFallbackOptions 是 claude-code-acp 探测不到时写死的 model / thought_level 候选。
// value id 与真实指向按 2026-07-22 容器内实测（session/set_model + 模型自报 id）：
// claude-code-acp@0.16.2 内置 SDK 的别名映射停在旧阵容（default→Opus 4.6、sonnet→Sonnet 4.5），
// 新模型（Fable 5 / Opus 4.8 / Sonnet 5）须用完整模型 id，set_model 实测均可用。
// thought_level 用 Claude 官方 effort 参数的完整五档 low/medium/high/xhigh/max，默认 high。
func claudeCodeFallbackOptions() []domain.ACPProbedOption {
	return []domain.ACPProbedOption{
		{
			ID:           "model",
			Category:     string(acp.SessionConfigOptionCategoryModel),
			Name:         "Model",
			CurrentValue: "default",
			Values: []domain.ACPProbedValue{
				{ID: "default", Name: "Default (Opus 4.6)"},
				{ID: "claude-fable-5", Name: "Fable 5"},
				{ID: "claude-opus-4-8", Name: "Opus 4.8"},
				{ID: "claude-sonnet-5", Name: "Sonnet 5"},
				{ID: "sonnet", Name: "Sonnet 4.5"},
				{ID: "haiku", Name: "Haiku 4.5"},
			},
		},
		{
			ID:           "thought_level",
			Category:     string(acp.SessionConfigOptionCategoryThoughtLevel),
			Name:         "Thought Level",
			CurrentValue: "high",
			Values: []domain.ACPProbedValue{
				{ID: "low", Name: "Low"},
				{ID: "medium", Name: "Medium"},
				{ID: "high", Name: "High (默认)"},
				{ID: "xhigh", Name: "Extra High"},
				{ID: "max", Name: "Max"},
			},
		},
	}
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
		add([]acp.SessionConfigSelectOption(*opts.Ungrouped))
	}
	if opts.Grouped != nil {
		for _, g := range []acp.SessionConfigSelectGroup(*opts.Grouped) {
			add(g.Options)
		}
	}
	return out
}

func (a ACPAnalyzer) AnalyzePortfolio(ctx context.Context, analysis domain.PortfolioAnalysis, config domain.AIConfig) (string, error) {
	systemPrompt, userPrompt, err := BuildPortfolioAnalysisMessages(analysis)
	if err != nil {
		return "", err
	}
	return a.GenerateText(ctx, systemPrompt, userPrompt, config)
}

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

	applyACPConfigOptions(runCtx, sess, config)
	if err := applyClaudeCodeModel(runCtx, sess, config); err != nil {
		return "", err
	}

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
