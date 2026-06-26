# Spike: 升级 acp-go-sdk 能否支持 claude-code-acp 的选模型机制？

- **日期 / owner**：2026-06-26 / DesolateYH（结对 Claude）
- **背景**：ACP 选模型/思考程度功能已上 master，对 codex 端到端可用，但对 claude-code-acp 拿不到模型列表——因为 claude 用顶层 `models` + `session/set_model`，而我们依赖的 acp-go-sdk v0.13.5 只认 `configOptions` + `session/set_config_option`。
- **要做的决策**：支持 claude 选模型这条路，是否能靠"升级 acp-go-sdk"解决；若不能，下一步交给谁。
- **timebox**：计划 ~半天 ｜ 实际 ~30 分钟（问题已答，提前收尾）

## 做法（最小实验）
1. `go list -m -versions github.com/coder/acp-go-sdk` 列出全部可用版本。
2. grep 当前（=最新）版本源码，找 `models`/`set_model`/`SetSessionModel`/`availableModels` 相关符号与 wire 常量。
3. 结合本 session 早前对真实 `claude-code-acp@0.16.2` 的实跑（`session/new` 返回顶层 `models{availableModels,currentModelId}`）。

## 结论（直接回答开头那个问题）
**不可行——靠升级 SDK 解决不了。** v0.13.5 已是 acp-go-sdk 的最新版，且该 SDK 完全没有 `models`/`set_model` 这套类型与方法。

- 证据｜🔎调研：`go list -m -versions github.com/coder/acp-go-sdk` 返回到 `v0.13.5` 为止（v0.4.3 … v0.13.4, v0.13.5），**v0.13.5 即最新**；go.mod 当前正 pin 此版本。
- 证据｜🔎调研：grep `…/acp-go-sdk@v0.13.5/*.go`（去 _test）对 `set_model|setsessionmodel|availablemodels|sessionmodelid|"models"|SessionModelState` **零命中**；`NewSessionResponse` 无 `Models` 字段；`constants_gen.go` 无 `session/set_model`。
- 证据｜🔎调研（本 session 早前）：真实 `claude-code-acp@0.16.2` 的 `session/new` 响应含顶层 `models{availableModels:[default/sonnet/haiku],currentModelId}`，但该字段被 v0.13.5 的强类型 `NewSessionResponse` 静默丢弃（不在 `_meta` 下，进不了 `Meta`）。
- 强度：强（版本列表 + 源码 grep 均为本次实测）。

补充事实：claude 没有 `thought_level` 概念，只有权限 `modes`（default/acceptEdits/plan/dontAsk/bypassPermissions）。即便解决了模型，"思考程度"对 claude 也无对应项。

## 发现的风险 + 缓解
若仍要支持 claude 选模型，只能绕开强类型 SDK，三条路各有代价：
1. **自写最小 JSON-RPC**：自己解析 `session/new` 原始响应里的 `models`、自己发 `session/set_model`。SDK 的 `ClientSideConnection.conn` 未导出，`SendRequest` 虽导出但拿不到内部 conn → 基本要为 claude 单独搭一套 stdin/stdout JSON-RPC，重复协议处理。
2. **fork/vendor acp-go-sdk**：加上 `models`/`SetSessionModel` 类型。维护负担、与上游漂移。
3. **等上游**：ACP 规范里已有 `models`（真实 agent 在用），等 coder/acp-go-sdk 跟进。时间不可控。
缓解：codex 已完整可用；claude 支持非必须，可暂缓。

## 下一步
- 交给 [[brainstorming]]：在"是否值得为 claude 付出上述成本"上拍板（考虑 codex 已满足主要诉求、三条路都非平凡）。
- 若决定做，倾向"等上游 / fork 最小补丁"而非自写一套 JSON-RPC；并明确 claude 无 thought_level。
- 若暂缓：保持现状（claude 走文本框降级、应用 no-op），在设置页对 claude 显式提示"该 agent 暂不支持自动探测模型"。
