package ai

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	acp "github.com/coder/acp-go-sdk"
)

// acpHandshakeTimeout bounds the silent parts of a run — spawning the agent,
// initialize, session/new and the config RPCs. Nothing streams during these, so
// the stall watchdog has no signal to work with and a plain deadline is right.
// It also keeps a wedged launch from sitting on the (much larger) run ceiling.
const acpHandshakeTimeout = 60 * time.Second

var (
	// errACPStalled means the agent stopped emitting session updates entirely —
	// the run is hung, not slow.
	errACPStalled = errors.New("AI agent 无响应")
	// errACPCeiling means the agent was still alive but the absolute cap hit.
	errACPCeiling = errors.New("AI 生成超时")
)

type ACPAnalyzer struct {
	// stall overrides the stall window the config would pick. Tests set it to
	// sub-second values so the watchdog is observable without a multi-minute
	// run; zero means the config decides.
	stall time.Duration
}

// ACPStallEnv overrides the stall window, as a Go duration ("10m").
//
// The window is a diagnosis as much as a limit: three minutes of total silence
// says the agent is hung, but only if a healthy run never goes that quiet. When
// a prompt does hang, raising this is how you tell "stopped working" from
// "working without streaming" — the two look identical from outside and point
// at opposite fixes. Unset it once the question is answered; the default is the
// safe one, and a long window turns a wedged run into a wedged worker.
const ACPStallEnv = "ACP_STALL_TIMEOUT"

func NewACPAnalyzer() ACPAnalyzer {
	analyzer := ACPAnalyzer{}
	if raw := strings.TrimSpace(os.Getenv(ACPStallEnv)); raw != "" {
		if override, err := time.ParseDuration(raw); err == nil && override > 0 {
			analyzer.stall = override
			log.Printf("acp: stall window overridden to %s via %s", override, ACPStallEnv)
		} else {
			log.Printf("acp: ignoring unparseable %s=%q", ACPStallEnv, raw)
		}
	}
	return analyzer
}

func (a ACPAnalyzer) stallFor(config domain.AIConfig) time.Duration {
	if a.stall > 0 {
		return a.stall
	}
	return config.ACPConfig.StallTimeout()
}

type acpAnalysisClient struct {
	autoApprove bool
	mu          sync.Mutex
	chunks      []string
	// lastActivity is the heartbeat the stall watchdog reads: any traffic from
	// the agent refreshes it, whether or not it contributed report text.
	lastActivity time.Time
	updates      int
	kinds        map[string]int
	firstUpdate  time.Time
}

func (c *acpAnalysisClient) touch() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.touchLocked()
}

func (c *acpAnalysisClient) touchLocked() {
	c.lastActivity = time.Now()
}

func (c *acpAnalysisClient) lastSeen() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastActivity
}

// stats reports what the run looked like from the client side, for the log line
// that makes the next timeout diagnosable without a trip to the database.
// kindTally renders the update mix as "msg:12,thought:3", stable order.
func (c *acpAnalysisClient) kindTally() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.kinds) == 0 {
		return "none"
	}
	names := make([]string, 0, len(c.kinds))
	for name := range c.kinds {
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, fmt.Sprintf("%s:%d", name, c.kinds[name]))
	}
	return strings.Join(parts, ",")
}

func (c *acpAnalysisClient) stats() (updates int, firstUpdate time.Time, chars int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, chunk := range c.chunks {
		chars += len(chunk)
	}
	return c.updates, c.firstUpdate, chars
}

func (c *acpAnalysisClient) RequestPermission(_ context.Context, params acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	c.touch()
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

// updateKind names which arm of the SessionUpdate union arrived. The kind is
// what distinguishes "the agent is thinking" from "the agent acknowledged the
// session and then stopped" — two updates and silence looks identical in a
// bare count, and that ambiguity is what made the rebalance hang unreadable.
func updateKind(u acp.SessionUpdate) string {
	switch {
	case u.AgentMessageChunk != nil:
		return "msg"
	case u.AgentThoughtChunk != nil:
		return "thought"
	case u.ToolCall != nil:
		return "tool"
	case u.ToolCallUpdate != nil:
		return "tool_update"
	case u.Plan != nil:
		return "plan"
	case u.PlanUpdate != nil:
		return "plan_update"
	case u.UserMessageChunk != nil:
		return "user_msg"
	default:
		return "other"
	}
}

func (c *acpAnalysisClient) SessionUpdate(_ context.Context, params acp.SessionNotification) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	// Every update is a heartbeat, including thought chunks and tool events: an
	// agent reasoning or running a tool is working even though the report has
	// not grown. Only counting report text would let the watchdog kill a run
	// that is thinking hard about a large portfolio.
	c.touchLocked()
	c.updates++
	if c.kinds == nil {
		c.kinds = map[string]int{}
	}
	c.kinds[updateKind(params.Update)]++
	if c.firstUpdate.IsZero() {
		c.firstUpdate = c.lastActivity
	}
	if params.Update.AgentMessageChunk == nil {
		return nil
	}
	content := params.Update.AgentMessageChunk.Content
	if content.Text == nil {
		return nil
	}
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
	// canReadImages is what the agent said at initialize, not what we assume.
	// claude-code-acp 0.16.2 answers true and converts an ACP image block into
	// Anthropic's base64 image block; codex may not, and a future version of
	// either may change its mind. Reading the handshake is the only way to be
	// telling the truth about the build that is actually running.
	canReadImages bool
	cleanup       func()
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
// 调用方负责在用完后调用 sess.cleanup()。
//
// ctx 决定子进程的存活期（会一直用到 cleanup），握手本身另走 acpHandshakeTimeout：
// 这两段的判据不一样——握手不产生任何流式输出，卡住就是卡住，不该跟着整轮生成的
// 大上限一起等下去。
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

	handshakeCtx, cancelHandshake := context.WithTimeout(ctx, acpHandshakeTimeout)
	defer cancelHandshake()

	client := &acpAnalysisClient{autoApprove: config.ACPConfig.AutoApprove}
	conn := acp.NewClientSideConnection(client, stdin, stdout)
	initialized, err := conn.Initialize(handshakeCtx, acp.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersionNumber,
		ClientCapabilities: acp.ClientCapabilities{
			Fs: acp.FileSystemCapabilities{
				ReadTextFile:  true,
				WriteTextFile: true,
			},
		},
	})
	if err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("acp initialize: %w", err)
	}

	session, err := conn.NewSession(handshakeCtx, acp.NewSessionRequest{
		Cwd:        config.ACPConfig.Cwd,
		McpServers: []acp.McpServer{},
	})
	if err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("acp new session: %w", err)
	}
	return &acpSession{
		conn:          conn,
		id:            session.SessionId,
		options:       session.ConfigOptions,
		canReadImages: initialized.AgentCapabilities.PromptCapabilities.Image,
		cleanup:       cleanup,
	}, client, nil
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

// watchACPStall cancels the returned context once the agent has sent nothing at
// all for stall. It is what actually bounds a prompt: the agent streams session
// updates continuously while it works, so silence distinguishes a hung run from
// a slow one, which elapsed wall-clock never could.
func watchACPStall(parent context.Context, client *acpAnalysisClient, stall time.Duration) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(parent)
	stop := make(chan struct{})
	// Poll at a fraction of the window so the worst-case overshoot stays small
	// without spinning.
	tick := stall / 4
	if tick < time.Millisecond {
		tick = time.Millisecond
	}
	go func() {
		ticker := time.NewTicker(tick)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				if time.Since(client.lastSeen()) >= stall {
					cancel(fmt.Errorf("%w：已静默 %s 没有任何输出，判定为挂起（agent 可能崩溃或登录态已失效）", errACPStalled, stall))
					return
				}
			}
		}
	}()
	return ctx, func() {
		close(stop)
		cancel(nil)
	}
}

// classifyPromptError turns the SDK's JSON-RPC wrapper back into something a
// user can act on. Both a stall and the ceiling reach Prompt as the same opaque
// `{"code":-32603,...,"error":"context deadline exceeded"}`, which is exactly
// what made the production failures unreadable; the cancel cause says which.
func classifyPromptError(promptCtx context.Context, config domain.AIConfig, err error) error {
	if cause := context.Cause(promptCtx); cause != nil {
		if errors.Is(cause, errACPStalled) {
			return cause
		}
		if errors.Is(cause, context.DeadlineExceeded) {
			return fmt.Errorf("%w：agent 仍在输出，但已到 %s 的绝对上限；如需更久可在账号管理 → 配置里调大 Timeout Seconds",
				errACPCeiling, config.ACPConfig.Timeout())
		}
	}
	return fmt.Errorf("acp prompt: %w", err)
}

func (a ACPAnalyzer) GenerateText(ctx context.Context, systemPrompt string, userPrompt string, config domain.AIConfig) (string, error) {
	if err := config.Validate(); err != nil {
		return "", err
	}
	// The ceiling only bounds the process lifetime; watchACPStall below is what
	// decides whether the run is still worth waiting for.
	runCtx, cancel := context.WithTimeout(ctx, config.ACPConfig.Timeout())
	defer cancel()

	sess, client, err := startACPSession(runCtx, config)
	if err != nil {
		return "", err
	}
	defer sess.cleanup()

	setupCtx, cancelSetup := context.WithTimeout(runCtx, acpHandshakeTimeout)
	applyACPConfigOptions(setupCtx, sess, config)
	err = applyClaudeCodeModel(setupCtx, sess, config)
	cancelSetup()
	if err != nil {
		return "", err
	}

	// Seed the heartbeat at send time so the watchdog measures the wait for the
	// first update rather than time.Since(zero).
	client.touch()
	stall := a.stallFor(config)
	promptCtx, stopWatch := watchACPStall(runCtx, client, stall)
	defer stopWatch()

	prompt := systemPrompt + "\n\n" + userPrompt
	started := time.Now()
	_, promptErr := sess.conn.Prompt(promptCtx, acp.PromptRequest{
		SessionId: sess.id,
		Prompt:    []acp.ContentBlock{acp.TextBlock(prompt)},
	})
	logACPRun(config, stall, started, client, len(prompt), promptErr)
	if promptErr != nil {
		return "", classifyPromptError(promptCtx, config, promptErr)
	}
	report := strings.TrimSpace(client.Report())
	if report == "" {
		return "", fmt.Errorf("acp text request returned empty response")
	}
	return report, nil
}

// GenerateFromImage shows the model one picture and returns what it says.
//
// The same shape as GenerateText — a fresh agent process per call, the same
// config options, the same stall watchdog — differing only in what goes into the
// prompt. Kept as a separate method rather than a variant of GenerateText
// because the block order below is the whole substance of it.
func (a ACPAnalyzer) GenerateFromImage(ctx context.Context, systemPrompt string, userPrompt string, img application.ImportImage, config domain.AIConfig) (string, error) {
	if err := config.Validate(); err != nil {
		return "", err
	}
	// Cheap and local: an agent launch costs seconds and, on a metered model, money.
	if len(img.Bytes) == 0 {
		return "", fmt.Errorf("%w：图片内容为空", domain.ErrInvalidHolding)
	}
	runCtx, cancel := context.WithTimeout(ctx, config.ACPConfig.Timeout())
	defer cancel()

	sess, client, err := startACPSession(runCtx, config)
	if err != nil {
		return "", err
	}
	defer sess.cleanup()

	// Asked before a prompt is spent. An agent that cannot read pictures will
	// answer a picture-shaped prompt with something — usually a polite refusal
	// that parses as zero holdings — and "the import found nothing" is the one
	// answer that must never come back from a configuration problem.
	if !sess.canReadImages {
		return "", fmt.Errorf("%w（%s）", domain.ErrAIImageUnsupported, config.ACPConfig.Agent)
	}

	setupCtx, cancelSetup := context.WithTimeout(runCtx, acpHandshakeTimeout)
	applyACPConfigOptions(setupCtx, sess, config)
	err = applyClaudeCodeModel(setupCtx, sess, config)
	cancelSetup()
	if err != nil {
		return "", err
	}

	client.touch()
	stall := a.stallFor(config)
	promptCtx, stopWatch := watchACPStall(runCtx, client, stall)
	defer stopWatch()

	contentType := img.ContentType
	if contentType == "" {
		contentType = "image/png"
	}
	// Instructions, then the picture, then the question — not the concatenated
	// system+user text GenerateText sends. For a single-image extraction the
	// instructions have to frame what the model is about to see and the question
	// has to follow it; both existing prompts were written for that reading, and
	// the agent forwards these blocks to Anthropic in the order they arrive.
	prompt := []acp.ContentBlock{
		acp.TextBlock(systemPrompt),
		acp.ImageBlock(base64.StdEncoding.EncodeToString(img.Bytes), contentType),
		acp.TextBlock(userPrompt),
	}
	started := time.Now()
	_, promptErr := sess.conn.Prompt(promptCtx, acp.PromptRequest{
		SessionId: sess.id,
		Prompt:    prompt,
	})
	// The byte count is what the log has always carried; for an image run the
	// image is nearly all of it, so count it rather than the two short strings.
	logACPRun(config, stall, started, client, len(systemPrompt)+len(userPrompt)+len(img.Bytes), promptErr)
	if promptErr != nil {
		return "", classifyPromptError(promptCtx, config, promptErr)
	}
	report := strings.TrimSpace(client.Report())
	if report == "" {
		return "", fmt.Errorf("acp image request returned empty response")
	}
	return report, nil
}

// logACPRun records what a run actually looked like. Diagnosing the 2026-08-10
// timeout took a dump of the production sqlite file because ACP runs left no
// trace in the container log at all; time-to-first-update is also the number
// that says whether the stall window is set sensibly.
//
// prompt_bytes is here because its absence cost an afternoon: the log said how
// much came back but never how much went in, so "the big prompt hangs and the
// small ones do not" stayed a hypothesis with no number attached to it.
func logACPRun(config domain.AIConfig, stall time.Duration, started time.Time, client *acpAnalysisClient, promptBytes int, err error) {
	updates, firstUpdate, chars := client.stats()
	firstDelay := time.Duration(-1)
	if !firstUpdate.IsZero() {
		firstDelay = firstUpdate.Sub(started)
	}
	outcome := "ok"
	if err != nil {
		outcome = "failed: " + err.Error()
	}
	log.Printf("acp prompt: agent=%s model=%q elapsed=%s first_update=%s updates=%d kinds=%s prompt_bytes=%d report_bytes=%d stall_window=%s ceiling=%s %s",
		config.ACPConfig.Agent, config.ACPConfig.Model, time.Since(started).Round(time.Millisecond),
		firstDelay.Round(time.Millisecond), updates, client.kindTally(), promptBytes, chars, stall, config.ACPConfig.Timeout(), outcome)
}
