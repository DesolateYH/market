# Spike: 从 claude-code-acp 迁到 claude-agent-acp

日期：2026-08-27

## 背景

`@zed-industries/claude-code-acp` 已改名停更，继任者是
`@agentclientprotocol/claude-agent-acp`。我们停在 0.16.2，继任者已到 0.70.0，
内含 `@anthropic-ai/claude-agent-sdk@0.3.232`（我们那版内置的是 0.2.44）。

跨这么多版本，三件事必须先量出来再动代码：Go 侧的 `acp-go-sdk v0.13.5` 还能不能
握上手；`session/set_model` 那套私有请求还在不在；读图闸门依赖的
`promptCapabilities.image` 还报不报 true。

## 怎么测的

本机装 `@agentclientprotocol/claude-agent-acp@0.70.0`，用一个临时 Go 程序
（照抄 `startACPSession` 的形状，同一个 `acp-go-sdk v0.13.5`）真跑一遍
initialize → session/new → set_config_option → prompt，包括图片 prompt。

## 结论

| 问题 | 答案 |
| --- | --- |
| ACP 协议版本 | 1，和 `acp.ProtocolVersionNumber` 一致，握手直接通 |
| `promptCapabilities.image` | `true`，1×1 png 实测能读，读图闸门原样可用 |
| `session/new` 返回 configOptions | **返回了**，5 个：mode / model / effort / fast / agent |
| `session/set_config_option` | 类型化的 `SetSessionConfigOption` 直接可用，model 与 thought_level 都生效 |
| 私有 `session/set_model` | 不再需要 |
| 握手耗时 | initialize ~0.2–0.4s，session/new ~1.4–2.5s |

探测到的候选（本机登录态下）：

- `model`（category `model`）：`default` / `opus[1m]` / `sonnet` / `haiku`
- `effort`（category `thought_level`）：`default` / `low` / `medium` / `high` / `xhigh` / `max`

## 一个反直觉的点：候选列表不是受理范围

列表里只有四个别名，但**完整模型 id 照样收**：发 `claude-sonnet-5`
返回 `ok, now current=sonnet`，模型自报 `MODEL=claude-sonnet-5`。
线上库里存的正是 `claude-sonnet-5`。

真不认的值（`bogus-model-xyz`）会被干脆拒掉：

```
{"code":-32603,"message":"Internal error",
 "data":{"details":"Invalid value for config option model: bogus-model-xyz"}}
```

会话不受影响，后面的 prompt 照跑。

所以 `applyACPConfigOptions` 里原先那道「值不在列表里就不发」的前置过滤必须去掉——
它会把线上存的完整 id 静默降级成 agent 默认档，而这正是它想避免的那种错误。
现在一律发出去，agent 是它自己受理范围的唯一权威；被拒就记一条日志。

## 差点漏掉的破坏性变更：cwd 必须是绝对路径

用线上那份配置（`model: claude-sonnet-5`、`thought_level: high`、`cwd: ""`）跑
真实代码路径时，握手直接被拒：

```
acp new session: {"code":-32602,
 "message":"Invalid params: `cwd` must be an absolute path, but received: ",
 "data":{"cwd":""}}
```

旧版 claude-code-acp 收得下空 cwd，新版不收。**库里两个用户的配置 cwd 都是空的**，
所以只改包名就上线，AI 会在握手阶段全线崩掉——而且报错长得像登录态失效，很难往
这个方向想。

`resolveACPCwd` 补上：配了就取绝对路径，没配就开一个一次性临时目录，会话拆除时
删掉。用临时目录而不是后端自己的工作目录，是因为这些提示词一个字都不需要读文件，
把 `/app` 递给 agent 是白送的权限。

## 因此删掉的东西

- `applyClaudeCodeModel` + `acpRawConnection`：为了发 `session/set_model` 而用
  reflect + unsafe 掏 `ClientSideConnection.conn` 的那套。configOptions 一到位，
  这段的全部理由就没了。
- `selectHasValue`：见上。
- `withProbeFallback` / `claudeCodeFallbackOptions` 以及 `ProbeOptions` 里对
  claude 的短路。写死那张表的前提是「claude 探测不到」，前提没了之后它只剩撒谎的
  功能——表里列的 `claude-fable-5` / `claude-opus-4-8` 未必还在阵容里，而真实
  阵容 2 秒就能问出来。

## 前端的一个副作用

探测回来的列表里没有 `claude-sonnet-5`（它是别名解析后的结果，不是候选），
而库里存的就是它。下拉框会渲染成空选中项，下一次保存就把用户没打算改的模型清掉了。
`withCurrentValue` 在这种情况下把已存的值补进列表首位，标注「已保存，agent 未列出」。
