package ai

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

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
	// onDelta, when set, is handed each piece of report text as it arrives. Nil
	// for every caller that only wants the finished text.
	onDelta func(string)
	// onThought, when set, is handed each piece of the agent's reasoning as it
	// arrives — the AgentThoughtChunk arm that record() otherwise only counts
	// for the heartbeat. Nil for every caller that does not want it surfaced;
	// unlike onDelta its text never joins c.chunks, so the final Report() is
	// unaffected by whether a caller asked for thoughts.
	onThought func(string)
	mu        sync.Mutex
	chunks  []string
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
	kind, text := c.record(params)
	// Outside the lock on purpose. onDelta/onThought write the HTTP response and
	// can block on a slow reader; holding c.mu across it would also block the
	// stall watchdog's lastSeen(), and a slow reader would then be diagnosed —
	// and killed — as a hung agent.
	if text == "" {
		return nil
	}
	switch kind {
	case "msg":
		if c.onDelta != nil {
			c.onDelta(text)
		}
	case "thought":
		if c.onThought != nil {
			c.onThought(text)
		}
	}
	return nil
}

// record books one update and returns the kind and text it contributed — text
// is empty when the update carried neither report nor thought content.
// Everything that touches shared state lives here so SessionUpdate can call out
// with the lock released.
func (c *acpAnalysisClient) record(params acp.SessionNotification) (string, string) {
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
	kind := updateKind(params.Update)
	c.kinds[kind]++
	if c.firstUpdate.IsZero() {
		c.firstUpdate = c.lastActivity
	}
	switch {
	case params.Update.AgentMessageChunk != nil:
		content := params.Update.AgentMessageChunk.Content
		if content.Text == nil {
			return kind, ""
		}
		c.chunks = append(c.chunks, content.Text.Text)
		return kind, content.Text.Text
	case params.Update.AgentThoughtChunk != nil:
		content := params.Update.AgentThoughtChunk.Content
		if content.Text == nil {
			return kind, ""
		}
		// Not appended to c.chunks: the final Report() must stay exactly the
		// answer text regardless of whether a caller asked for thoughts.
		return kind, content.Text.Text
	default:
		return kind, ""
	}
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
	// claude-agent-acp 0.70.0 answers true and converts an ACP image block into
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
		return "claude-agent-acp"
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

// resolveACPCwd 决定 agent 在哪个目录里跑，并返回一个用完要调的清理函数。
//
// session/new 的 cwd 必须是绝对路径：claude-agent-acp 会直接拒绝空值
// （"`cwd` must be an absolute path, but received: "），而库里存的配置正是空的
// ——旧版 claude-code-acp 收得下，这条约束是这次迁移才冒出来的。
//
// 没配 cwd 时给一个一次性空目录，而不是后端自己的工作目录：这些提示词一个字都不
// 需要读文件，把整个 /app 递给 agent 是白送的权限。目录随会话拆除一起删掉。
func resolveACPCwd(config domain.AIConfig) (string, func(), error) {
	noop := func() {}
	if configured := strings.TrimSpace(config.ACPConfig.Cwd); configured != "" {
		abs, err := filepath.Abs(configured)
		if err != nil {
			return "", noop, fmt.Errorf("acp cwd %q: %w", configured, err)
		}
		return abs, noop, nil
	}
	dir, err := os.MkdirTemp("", "market-acp-")
	if err != nil {
		return "", noop, fmt.Errorf("acp scratch cwd: %w", err)
	}
	return dir, func() { _ = os.RemoveAll(dir) }, nil
}

// startACPSession 启动 agent 子进程、完成 Initialize + NewSession，返回会话句柄。
// 调用方负责在用完后调用 sess.cleanup()。
//
// ctx 决定子进程的存活期（会一直用到 cleanup），握手本身另走 acpHandshakeTimeout：
// 这两段的判据不一样——握手不产生任何流式输出，卡住就是卡住，不该跟着整轮生成的
// 大上限一起等下去。
func startACPSession(ctx context.Context, config domain.AIConfig, onDelta func(string), onThought func(string)) (*acpSession, *acpAnalysisClient, error) {
	cwd, dropCwd, err := resolveACPCwd(config)
	if err != nil {
		return nil, nil, err
	}
	command, args := resolveAgentCommand(config)
	cmd := exec.CommandContext(ctx, command, args...)
	cmd.Dir = cwd
	// Strip CLAUDECODE: the Claude ACP agent refuses to launch when it detects
	// it's nested inside a Claude Code session. This headless ACP call is not an
	// interactive nested session, so the child must not inherit that marker.
	cmd.Env = envWithout(os.Environ(), "CLAUDECODE")
	// Run the agent in its own process group so cleanup can kill the whole tree
	// (the agent may spawn children, e.g. codex's MCP workers, that outlive it).
	configureProcessGroup(cmd)
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		dropCwd()
		return nil, nil, fmt.Errorf("acp stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		dropCwd()
		return nil, nil, fmt.Errorf("acp stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		dropCwd()
		return nil, nil, fmt.Errorf("start acp agent %q: %w", command, err)
	}
	cleanup := func() {
		killProcessTree(cmd)
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
		dropCwd()
	}

	handshakeCtx, cancelHandshake := context.WithTimeout(ctx, acpHandshakeTimeout)
	defer cancelHandshake()

	client := &acpAnalysisClient{autoApprove: config.ACPConfig.AutoApprove, onDelta: onDelta, onThought: onThought}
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
		Cwd:        cwd,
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

// applyACPConfigOptions 把用户选的 model / thought_level 下发给会话。
//
// 值不在 agent 声明的候选里也照发不误：候选列表是给人看的下拉框，不是 agent 的
// 受理范围。claude-agent-acp 声明 default/opus[1m]/sonnet/haiku 四个别名，却同样
// 接受完整模型 id（2026-08-27 实测 claude-sonnet-5 → 生效，模型自报 claude-sonnet-5）；
// 先按列表过滤只会把历史配置里存的完整 id 静默降级成 agent 默认档。真不认的值会被
// 干脆地拒掉（"Invalid value for config option model"），会话照常继续，这条日志就是
// 全部代价。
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
			if _, err := sess.conn.SetSessionConfigOption(ctx, acp.SetSessionConfigOptionRequest{
				ValueId: &acp.SetSessionConfigOptionValueId{
					ConfigId:  opt.Select.Id,
					SessionId: sess.id,
					Value:     acp.SessionConfigValueId(value),
				},
			}); err != nil {
				log.Printf("acp: set %s=%q rejected by agent, using its default: %v", category, value, err)
			}
			return
		}
		log.Printf("acp: agent exposes no %s option; ignoring configured %q", category, value)
	}
	applyOne(string(acp.SessionConfigOptionCategoryModel), config.ACPConfig.Model)
	applyOne(string(acp.SessionConfigOptionCategoryThoughtLevel), config.ACPConfig.ThoughtLevel)
	// opencode 的默认 agent 是 build：能改文件、跑命令。这里的提示词只要它读和写字，
	// 而且里面带着新闻这类外部文本，所以固定用只读的 plan。
	if config.ACPConfig.Agent == domain.AIACPAgentOpenCode {
		applyOne(string(acp.SessionConfigOptionCategoryMode), openCodeReadOnlyMode)
	}
}

const openCodeReadOnlyMode = "plan"

// ProbeOptions 临时建一个 session，读取 agent 声明的所有 select 型配置项后立即拆除会话。
//
// claude 这条线曾经短路成一张写死的候选表，因为 claude-code-acp@0.16.x 的 session/new
// 根本不返回 configOptions。claude-agent-acp@0.70 返回了（model / thought_level / mode
// 一应俱全，握手到 session/new 实测约 2 秒），写死的表就只剩撒谎的功能——它列的模型 id
// 未必还在阵容里。现在所有 agent 一视同仁地实测。
func (a ACPAnalyzer) ProbeOptions(ctx context.Context, config domain.AIConfig) ([]domain.ACPProbedOption, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}
	runCtx, cancel := context.WithTimeout(ctx, config.ACPConfig.Timeout())
	defer cancel()

	sess, _, err := startACPSession(runCtx, config, nil, nil)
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

// GenerateText answers without streaming. The streaming variant below is the
// real implementation; this is the shape every non-chat caller wants.
func (a ACPAnalyzer) GenerateText(ctx context.Context, systemPrompt string, userPrompt string, config domain.AIConfig) (string, error) {
	return a.GenerateTextStream(ctx, systemPrompt, userPrompt, config, nil)
}

// GenerateTextStream answers and hands each piece of the answer over as the
// agent writes it. onDelta may be nil.
//
// The agent has always streamed — session/update carries the report a fragment
// at a time, roughly twice a second once the model starts writing. Collecting
// those fragments and returning only the join is what made a two-minute answer
// look identical to a hang.
func (a ACPAnalyzer) GenerateTextStream(ctx context.Context, systemPrompt string, userPrompt string, config domain.AIConfig, onDelta func(string)) (string, error) {
	return a.GenerateTextStreamWithThought(ctx, systemPrompt, userPrompt, config, onDelta, nil)
}

// GenerateTextStreamWithThought is GenerateTextStream plus onThought, which is
// handed each piece of the agent's reasoning (the AgentThoughtChunk arm) as it
// arrives. onThought may be nil, same as onDelta — most callers do not want the
// reasoning surfaced, only the answer it is asked to explain.
func (a ACPAnalyzer) GenerateTextStreamWithThought(ctx context.Context, systemPrompt string, userPrompt string,
	config domain.AIConfig, onDelta func(string), onThought func(string)) (string, error) {
	if err := config.Validate(); err != nil {
		return "", err
	}
	// The ceiling only bounds the process lifetime; watchACPStall below is what
	// decides whether the run is still worth waiting for.
	runCtx, cancel := context.WithTimeout(ctx, config.ACPConfig.Timeout())
	defer cancel()

	sess, client, err := startACPSession(runCtx, config, onDelta, onThought)
	if err != nil {
		return "", err
	}
	defer sess.cleanup()

	setupCtx, cancelSetup := context.WithTimeout(runCtx, acpHandshakeTimeout)
	applyACPConfigOptions(setupCtx, sess, config)
	cancelSetup()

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

	sess, client, err := startACPSession(runCtx, config, nil, nil)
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
	cancelSetup()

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
