# ACP 模型与思考程度配置 — 设计文档

- 日期：2026-06-25
- 范围：仅需求 2（ACP 配置支持选择模型与思考程度）。需求 1（任务中断）经探查确认已全链路实现，本次不处理。

## 背景与目标

当 AI Provider 选为 ACP 时，用户通过预设 agent（`codex_cli` / `claude_code_cli`）或 `custom` 运行底层 agent。当前：

- `domain.ACPConfig`（`backend/internal/domain/portfolio.go`）只有 `agent / command / args / cwd / timeout_seconds / auto_approve`，没有模型与思考程度字段。
- 预设 agent 的命令行在 `ACPConfig.CommandLine()` 中写死（npx 包名与版本），用户无法选模型；只有 `custom` 能手写 args。
- 分析器 `acp_analyzer.GenerateText()` 建完 session 后直接 `Prompt`，从未读取 `NewSession` 返回的 `ConfigOptions` / `Modes`。

目标：让用户在配置 ACP 时为任意 agent（含 custom）选择**模型**与**思考程度**，所选项在分析任务执行时通过 ACP 协议生效。

## 协议依据（已验证）

项目 `go.mod` pin `github.com/coder/acp-go-sdk v0.13.5`。该版本提供：

- `NewSessionResponse.ConfigOptions []SessionConfigOption`：agent 在建 session 时声明它支持的可配置项。
- `SessionConfigOptionSelect`：含 `Id`、`Name`、`CurrentValue`、`Options`（候选值列表），以及语义分类 `Category`。
- `SessionConfigOptionCategory` 枚举含 `model`、`thought_level`、`mode`。
- `ClientSideConnection.SetSessionConfigOption(ctx, SetSessionConfigOptionRequest)`：客户端据此选定某 option 的值。

即模型与思考程度是 ACP 协议原生概念，由 agent 自行声明候选。

> ⚠️ 尚未验证（见"实现第一步：spike"）：`codex-acp@0.16.0` 与 `claude-code-acp@0.16.2` 这两个具体版本在 `NewSession` 时是否真的返回 `category=model` / `thought_level` 的 ConfigOptions。本设计在"应用"层预留 CLI 参数 / 环境变量的回退路径。

## 方案选型

采用**方案 B：动态探测**。后端临时起 agent 子进程、建探测 session、读取真实 `ConfigOptions`，回传前端填充下拉。相比静态写死候选（方案 A）或纯自由文本（方案 C），方案 B 的候选项始终与 agent 实际能力一致、随 agent 升级自动跟随。

探测触发方式：**显式按钮 + 缓存**。用户选好 agent 后点击「探测可选项」才起进程（带 loading），避免 npx 冷启动（数秒至数十秒）阻塞每次交互。

已确认的决策：

- 探测对**任意会说 ACP 的 agent 开放**，含 `custom`。
- 思考程度等下拉项**直接使用 agent 返回的原始 name / value id**，不做中文映射，避免错配。

## 详细设计

### 1. 数据模型（`domain.ACPConfig`）

新增两个可选字段：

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

- 仅存 value id，不存 option id；应用时按 `category` 匹配出对应 option。
- `Validate()` 不强制这两项，且对旧配置（缺这两字段）保持兼容。

### 2. 探测 endpoint（后端）

新增 `POST /api/settings/acp/probe`（走 `RequireAuth`，与其它业务路由一致）。
用 POST 而非 GET：需要在 body 携带 custom 的 command/args/cwd，且会起进程，非幂等。

请求体：

```json
{ "agent": "codex_cli", "command": "", "args": [], "cwd": "" }
```

- preset agent 用 `agent` 字段决定命令行（复用 `CommandLine()`）。
- `custom` 时用 body 里的 command/args/cwd。

响应体：

```json
{
  "options": [
    {
      "id": "model",
      "category": "model",
      "name": "Model",
      "current_value": "gpt-5-codex",
      "values": [{ "id": "gpt-5-codex", "name": "GPT-5 Codex" }]
    },
    {
      "id": "reasoning_effort",
      "category": "thought_level",
      "name": "Reasoning Effort",
      "current_value": "medium",
      "values": [{ "id": "low", "name": "Low" }, { "id": "high", "name": "High" }]
    }
  ]
}
```

处理逻辑：

1. 起 agent 子进程 → `Initialize` → `NewSession`。
2. 读取 `NewSessionResponse.ConfigOptions`，过滤出 `category ∈ {model, thought_level}`。
3. 投影为上面的响应结构后返回，并关闭进程。
4. 超时 60s（覆盖 npx 冷启动）。
5. 按 `(agent + command + args + cwd)` 签名在后端内存缓存结果，TTL ~10min；前端再用 react-query 缓存一层。

重构：把"启动进程 + `Initialize` + `NewSession`"从 `acp_analyzer.go` 抽成共享 helper（例如 `acpStartSession`），供 probe 与 `GenerateText` 复用，避免重复进程管理逻辑。

### 3. 应用配置（`acp_analyzer.GenerateText`）

在 `NewSession` 之后、`Prompt` 之前插入应用步骤：

1. 读取本次 session 的 `ConfigOptions`。
2. 若 `config.Model` 非空：找 `category==model` 的 option；若其候选含该 value id，则 `SetSessionConfigOption(ValueId{optionId, valueId})`。
3. 若 `config.ThoughtLevel` 非空：对 `category==thought_level` 同理处理。
4. 匹配不到 / agent 不支持 → 静默跳过用默认 + 记日志。绝不因应用失败而中断分析。

### 4. 前端 UI（`SettingsPage`，provider==acp 时）

- 在 agent 下拉下方新增「探测可选项」按钮（带 loading 态）。
- 点击 → 调 probe（preset 传 agent；custom 额外传 command/args/cwd），结果存 react-query。
- 探测成功 → 渲染 `model` 下拉 + `thought_level` 下拉，选项来自探测结果，含"默认 / 不指定"空项；下拉项标签直接用 agent 返回的原始 name。
- 探测前 / 失败 / 返回空 → `model`、`thought_level` 退化为自由文本输入框，并显示提示。
- 保存时把 `model` + `thought_level` 并入现有 settings PATCH。
- 改动文件：`SettingsPage.tsx`（form schema、UI、提交映射）、`settings-api.ts`（probe 调用 + 类型）。

### 5. 错误处理与降级

- probe 失败（npx 缺失 / 超时 / 非 ACP agent）→ toast 报错 + 提示手填；下拉退化为文本框。
- agent 未声明 model / thought_level → probe 返回空 → 提示"该 agent 未声明可选项，可手动输入"。
- 应用阶段匹配不到 → 静默使用默认 + 后端日志。

### 6. 测试

- domain：新字段 JSON 序列化 + `Validate` 对旧配置兼容。
- analyzer：用 fake ACP agent（参照现有 `acp_analyzer_test.go` 模式）验证 `SetSessionConfigOption` 被正确调用、匹配不到时跳过、应用失败不影响 Prompt。
- probe service + handler：fake agent 返回 ConfigOptions → 投影正确；超时 / 失败 / 空选项路径。
- 前端：探测按钮触发、下拉填充、降级文本框、保存映射。

## 实现第一步：spike（阻塞性）

实跑 `codex-acp@0.16.0` 与 `claude-code-acp@0.16.2`，确认 `NewSession` 是否返回 `category=model` / `thought_level` 的 ConfigOptions：

- **是** → 上述协议原生路径全链路成立，照此实现。
- **否**（agent 只认 CLI 参数 / 环境变量）→ 回退实现，UI 不变：
  - probe：改为返回 per-agent 静态候选（写死已知模型与思考档位）。
  - 应用：改为在启动进程时注入参数 / env，例如 codex `-c model=<v>` `-c model_reasoning_effort=<v>`；claude `ANTHROPIC_MODEL=<v>` 环境变量及对应思考设置。

## 不在本次范围

- 需求 1 任务中断（已实现）。
- 模型 / 思考档位的中文本地化标签。
- 跨 agent 的统一思考档位抽象（直接透传 agent 原始值）。
