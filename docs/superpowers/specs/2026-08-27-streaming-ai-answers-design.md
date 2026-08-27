# AI 答案逐字流式输出

2026-08-27

## 问题

问助手一句话，界面显示「正在想…」，然后什么都不发生，一分钟、五分钟，最后可能是一个网络错误。

而模型其实一直在往外写。2026-08-27 在生产容器里录的更新时间线（`claude-agent-acp@0.70.0`，`claude-sonnet-5`，effort=high）：

```
t=  0.1s  available_commands_update
t=  5.5s  usage_update          used=34012 / 200000
t= 15.3s  agent_message_chunk   "**"
t= 15.8s  agent_message_chunk   "主动蓝筹基金(-12%,35%)：跑输沪深300说明…"
t= 16.4s  agent_message_chunk   "显,持仓过重放大了组合波动。建议减仓5-10个百分点…"
   …共 13 条，约每 0.5 秒一条…
t= 21.2s  agent_message_chunk   "-6个月分批调整,避免一次性择时。"
DONE t=21.3s stopReason=end_turn
```

`acpAnalysisClient.SessionUpdate` 把每一块都收进 `c.chunks`，`GenerateText` 在最后一次性 `strings.Join(c.chunks, "")` 返回。**逐字输出的数据一直都在，是后端把它扣住了。**

## 三个已经量过的约束

**一、这个 agent 不发 `agent_thought_chunk`。** `dist/acp-agent.js` 里有这个分支，但实测跑了几轮（low / medium / high 三档 effort）一条都不出。所以「把模型的推理过程显示出来」不在能力范围内——没有这个数据。上面 0→15.3s 那段空白是真的空白，只有一条 usage_update。

**二、`proxy_read_timeout 300s` 挂在 `/api/` 上**（`deploy/nginx/conf.d/market.conf`），而后端的绝对上限是 15 分钟、静默窗口 8 分钟。超过 5 分钟的请求是 **nginx 先掐的**，前端拿到 504 网络错误而不是后端那句「已到上限」。流式传输顺带修掉它：`proxy_read_timeout` 每收到一个字节就重置，只要 delta 在流就不会到期。

**三、不是限流。** `usage_update._meta._claude/rateLimit` 实测 `{"status":"allowed","rateLimitType":"five_hour",...}`。

## 目标

- 两条同步聊天路径的答案在屏幕上逐字出现，而不是等全文。
- 完成时的行为、错误分类、停止按钮全部保持今天的语义。
- 代理把响应缓冲了也不能坏——最差退化成今天的一次性返回。

## 非目标

- **不显示推理过程**，agent 不提供（约束一）。
- **不加阶段提示与已耗时计时器**（用户本轮明确只选了流式答案）。这意味着助手抽屉里路由那次调用的时间——2026-08-27 生产日志实测 41.1s——依然是完全空白的「正在想…」。见「已知局限」。
- 不动组合分析、调仓建议。那两条是异步任务 + run 记录，要流式得在 run 里存增量文本，是另一套机制。
- 不动 effort 过高导致的慢本身。那是独立问题，见「已知局限」。

## 一、范围

| 入口 | 端点 | 改后 |
| --- | --- | --- |
| 组合详情页「问一问这个组合」（`AskPanel`） | `POST /portfolios/:id/ask` | 全程流式 |
| 助手抽屉（`AssistantDrawer`） | `POST /assistant/turn` | 路由分类不流，`ask` / `ask_account` 的答案流 |

助手抽屉的其他意图（`import_holdings`、`add_trade`、`patch_holdings`、`watchlist_add`、`create_alert`、`patch_alert`、`unknown`）返回的是卡片或一句提示，没有可流的长文本，走原路。

`assistantApply` 不在范围内——它是落账写入，跟流式无关。

## 二、传输：同一个 POST 上的 NDJSON

不换端点、不换请求方法、不换鉴权。只把响应体从「一个 JSON 对象」改成「每行一个 JSON 对象」，`Content-Type: application/x-ndjson`。

```
{"type":"delta","text":"主动蓝筹基金"}
{"type":"delta","text":"：跑输沪深300说明…"}
{"type":"done","result":{ …与今天完全相同的响应对象… }}
```

出错时（且已经流出过 delta）追加一行：

```
{"type":"error","code":"INTERNAL","message":"…"}
```

### 为什么 `done` 装的是今天那个完整对象

这是整个设计里最省事的一处。前端的成功分支——`AskPanel` 的 `setTurns` / `setNotes`、抽屉的卡片渲染——**一行都不用改**，`delta` 纯粹是显示层的增量。

由此白拿一条：如果某个代理把整个响应缓冲了，所有行会一次到达，前端拿到 `done` 照常工作，只是没有逐字效果。**退化到今天的行为，不会坏。**

### 为什么不是 SSE

`EventSource` 不能带 POST body，所以 SSE 最后也要用 `fetch` 读流。既然如此，SSE 的 `event:` / `data:` 分帧就是白付的开销。

### 为什么不是轮询

轮询会把「中止请求 → 连接断开 → 服务端 ctx 取消 → ACP 子进程被 `killProcessTree` 杀掉」这条已经跑通并写进 `2026-08-26-stop-an-ai-answer-design.md` 的链路整个拆掉，换成一个带 TTL 的运行注册表加一个显式取消端点。同一个 POST 上流式，这条链路一个字都不用动。

## 三、后端

### 3.1 加一个接口，不动现有的

`ProviderAnalyzer.GenerateText` 的签名**不改**——有十个 structurer 在用 `TextGenerator`，改签名会波及全部，而它们没有一个需要流式。

新增一个可选接口：

```go
// TextStreamer is implemented by providers that can hand text over as it
// arrives. Optional on purpose: a provider that cannot stream is not broken,
// it just answers all at once, and callers must work either way.
type TextStreamer interface {
	GenerateTextStream(ctx context.Context, systemPrompt, userPrompt string,
		config domain.AIConfig, onDelta func(string)) (string, error)
}
```

返回值仍是完整文本，所以调用方拿到的最终结果与 `GenerateText` 一致；`onDelta` 是纯粹的旁路。

- **`ACPAnalyzer`** 实现它。`acpAnalysisClient` 加一个 `onDelta func(string)` 字段，`SessionUpdate` 在 `c.chunks = append(...)` 之后调它。回调在持有 `c.mu` 时**不能**调用——它会写 HTTP 响应并可能阻塞，压着锁会把 stall watchdog 读 `lastSeen()` 一起堵死。先在锁内取出文本，出锁后再调。
- **`AnalyzerDispatcher`** 实现它：ACP 走 `ACPAnalyzer.GenerateTextStream`；其他 provider 走 `GenerateText`，拿到全文后调一次 `onDelta(全文)`。
- **`OpenAIAnalyzer`** 不改。行为与今天完全一致。

### 3.2 application 层

各加一条 `Stream` 变体，接受末位 `onDelta func(string)`，内部除了把回调透传给 generator 之外与现有方法同构；现有方法保留（定时任务、结构化调用仍在用）：

- `ai.AskAnswerer.AskStream`（今天是 `Ask`）
- `application.AskService.AskStream`（今天是 `Ask`，`ask_service.go:123`）
- `application.AssistantService.TurnStream`（今天是 `Turn`，`assistant_service.go:141`）

抽屉里真正产出长文本的是 `AssistantService.answer`（`:315`）与 `answerAccount`（`:472`）两个私有方法，`onDelta` 由 `TurnStream` 按意图只透传给它们。

`AssistantService` 的流式变体只在 `route.Intent` 为 `ask` / `ask_account` 时把 `onDelta` 传下去，其余意图传 `nil`（generator 侧 `nil` 视为不回调）。

### 3.3 HTTP 层

新增 `writeNDJSONStream` 辅助，两个 handler 共用。职责：

1. 设 `Content-Type: application/x-ndjson`；
2. 设 `X-Accel-Buffering: no`（见第五节）；
3. **在第一个 delta 到来之前不写响应头**（见第四节）；
4. 每行 `json.Encoder` 写一个对象后立刻 `c.Writer.Flush()`——不 flush 就还是攒到最后，等于什么都没做。

## 四、错误处理：第一个 delta 之前不写响应头

HTTP 状态码只能在响应体之前发一次。规则：

- **第一个 delta 之前出错** → 走今天的路，正常 HTTP 状态码（404 / 400 / 500）+ 现有的 `writeError` / `writeInternalError`。**现有错误处理一行不改。**
- **第一个 delta 之后出错** → 已经是 200 了，只能在流里补一行 `{"type":"error",...}`。

这条分界线之所以成立：delta 只在模型真的开始写字之后才出现，而绝大多数失败发生在那之前——AI 配置无效、组合不存在、agent 起不起来、还没出字就撞上静默超时或绝对上限。它们全部落在干净的那一侧。

**一个 delta 都没有但成功了**（意图不是 `ask`、或 provider 不能流且全文为空）：照旧写 NDJSON，只有一行 `done`，状态码 200。前端只依赖 `done`，所以这与今天完全等价。

前端把在流里收到的 `error` 事件与 HTTP 错误映射到同一处理，用户看到的文案一致。

## 五、代理：用响应头，不改 nginx

后端在流式响应上加 `X-Accel-Buffering: no`。nginx 认这个头，按响应关掉 `proxy_buffering`。

**为什么不直接改 nginx.conf**：`deploy/nginx/conf.d/market.conf` 自己的文件头写着——部署的同步流程**不写 `deploy/` 目录**（为了保护 `.env`），所以改了必须单独 scp 再 reload，两边随时可能分叉。用响应头把这个风险整个绕开，而且它对将来任何反代都有效。

`application/x-ndjson` 不在 `gzip_types` 列表里，gzip 不会插一脚。

`proxy_read_timeout 300s` **不改**：流式之后它每收到一个字节就重置，delta 在流就到不了期。仍然有一种情况会撞上它——思考期静默超过 300 秒（effort=high 时会发生）。这是「已知局限」里那件事，独立处理。

## 六、前端

两处都要从 axios 换成 `fetch`，因为浏览器里的 axios 拿不到流式响应体（`responseType: 'stream'` 只在 Node 下有效）。

新增 `src/lib/ndjson.ts`：

```ts
// readNDJSON calls onLine for every complete JSON line as it arrives.
// Buffers the tail: a chunk boundary can land mid-line, and a half-parsed
// object thrown at JSON.parse is the one bug this file exists to prevent.
export async function readNDJSON(res: Response, onLine: (obj: unknown) => void): Promise<void>
```

`askPortfolio` / `assistantTurn` 各加一个可选的末位 `onDelta?: (text: string) => void`。不传就不订阅增量，`done` 之后照旧返回结果对象——签名向后兼容，测试和别的调用方不受影响。

**`assistantTurnWithImage` 不改**（写计划时收窄的范围）。带图那一轮产出的是识别任务和卡片，没有长文本可流；改它只会把 multipart + fetch 的复杂度引进来换零收益。后端 `TurnWithImage` 同样一行不动。

`signal` 继续透传，只是从 axios config 挪到 `fetch(url, { signal })`。

**`isAbortError` 必须扩展。** 现在只认 axios 的 `ERR_CANCELED`；`fetch` 中止抛的是 `DOMException` / `name === 'AbortError'`。不加这个分支，停止按钮会把「我自己停的」显示成红框「无法连接到服务器，请检查网络后重试」——正是 `2026-08-26-stop-an-ai-answer-design.md` 专门修掉的那个缺陷会原地复活。

**渲染**：`AskPanel` 与 `AssistantDrawer` 各加一份「正在流入的文本」局部状态，`onDelta` 里追加，`done` 时清空并交给现有的成功分支落成一条正式 turn。流式期间用与最终 turn 相同的 Markdown 渲染器，避免出字瞬间版式跳一下。

## 七、测试

**后端**

- 假 provider 按节奏吐 3 块 → 断言响应体是 3 行 `delta` + 1 行 `done`，顺序一致，`done.result` 与非流式端点的响应对象逐字段相等。
- 第一个 delta **之前**返回错误 → 断言 HTTP 状态码仍是 404 / 400 / 500，响应体是现有的错误 JSON。
- 第一个 delta **之后**返回错误 → 断言 200 + 最后一行是 `{"type":"error"}`。
- 断言响应头有 `X-Accel-Buffering: no`。
- 不能流的 provider（OpenAI 那条）→ 断言恰好一行 `delta`（全文）加一行 `done`。
- `ACPAnalyzer`：假 agent 分多条 `session/update` 送文本 → 断言 `onDelta` 被逐条调用，且返回的全文与 `Report()` 一致。
- 并发安全：断言 `onDelta` 不在持有 `acpAnalysisClient.mu` 时被调用（回调里读一次 `lastSeen()`，压着锁会死锁，能直接测出来）。

**前端**

- mock `fetch` 返回一个分多次 push 的 `ReadableStream` → 断言文本逐步出现在屏幕上，`done` 之后落成正式 turn。
- 一行 JSON 被切成两个 chunk → 断言 `readNDJSON` 不会把半个对象交给 `JSON.parse`。
- 流中途 abort → 断言不出现红色错误框（`isAbortError` 的新分支）。
- 只收到 `done`、没有任何 `delta`（代理缓冲的情形）→ 断言结果照常渲染。

## 已知局限

**一、助手抽屉前 41 秒依然空白。** 路由分类那次调用在流式开始之前，2026-08-27 生产日志实测 41.1s（`prompt_bytes=2338 report_bytes=129`）。本轮明确不做阶段提示和计时器，所以这段没有任何变化。要填它，最便宜的两样就是那两个被排除的东西。

**二、慢本身没有被修。** 根因是 `thought_level: high` —— 迁到 `claude-agent-acp` 之前这个开关对 claude 是空转的（旧 agent 没有 thought_level 概念），迁移之后第一次真的生效。同一个路由提示词实测：low 4.0s / medium 16.0s / default 24.3s / **high >300s 超时未返回**。流式让等待可见，但不让它变短。正确的修法是内部调用（意图分类、截图结构化、JSON 提取）不继承用户为「分析质量」设的那个旋钮。独立一轮。

**三、思考期没有心跳。** agent 在出第一个字之前只发一条 `usage_update`（t≈5.5s）。如果思考期超过 nginx 的 300s，仍然会被掐断，流式救不了——那一段确实一个字节都没有。
