# AI 答案逐字流式输出 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让两条同步聊天路径（组合问答、助手抽屉）的 AI 答案在屏幕上逐字出现，而不是等全文返回。

**Architecture:** 同一个 POST 上把响应体从「一个 JSON」改成 NDJSON（`delta` 多行 + `done` 一行）。`done` 装今天那个完整响应对象，所以前端成功分支不变、代理缓冲时退化成今天的行为。后端一路用**可选接口 + 类型断言 + 降级**加流式能力，不改任何现有签名，所以现有的 fake 与测试全部继续编译。

**Tech Stack:** Go 1.25 / gin / acp-go-sdk v0.13.5；React 19 / TypeScript / vitest / 原生 `fetch` + `ReadableStream`

设计文档：`docs/superpowers/specs/2026-08-27-streaming-ai-answers-design.md`

## Global Constraints

- **不改任何现有方法签名。** 每一层的流式能力都是「新增一个方法 + 一个可选接口 + 类型断言失败时降级」。理由：`TextGenerator` 有十个 structurer 在用，`AssistantUseCase` / `AskGenerator` 各有多个测试 fake。
- **NDJSON 行格式**（三种，`type` 字段区分）：
  - `{"type":"delta","text":"…"}`
  - `{"type":"done","result":{…}}` —— `result` 与非流式端点的响应对象**逐字段相等**
  - `{"type":"error","code":"…","message":"…"}`
- **Content-Type:** `application/x-ndjson`
- **响应头必须有** `X-Accel-Buffering: no`
- **第一个 delta 之前不写响应头。** 之前出错走今天的 `writeError` / `writeInternalError` + 真实状态码；之后出错才在流里补 `error` 行。
- **零 delta 但成功**：照旧写 NDJSON，只有一行 `done`，状态码 200。
- **`onDelta` 绝不能在持有 `acpAnalysisClient.mu` 时被调用**（它会写 HTTP 响应并可能阻塞，压着锁会把 stall watchdog 读 `lastSeen()` 一起堵死）。
- **带图那条路径（`assistantTurnWithImage` / `TurnWithImage`）不改。** 它产出的是识别任务和卡片，没有长文本可流。这是对设计文档的一处收窄，已回写文档。
- 后端 Go：`PATH="$HOME/sdk/go1.24.3/bin:$PATH"`，在 `backend/` 下跑。
- 前端：`PATH="/Users/ws.qiu/.nvm/versions/node/v20.20.0/bin:$PATH"`，在 `frontend/` 下跑，vitest 用 `./node_modules/.bin/vitest`。

---

### Task 1: ACPAnalyzer 逐块回调

**Files:**
- Modify: `backend/internal/infrastructure/ai/acp_analyzer.go`
- Test: `backend/internal/infrastructure/ai/acp_stream_test.go`（新建）

**Interfaces:**
- Produces:
  ```go
  type TextStreamer interface {
      GenerateTextStream(ctx context.Context, systemPrompt, userPrompt string,
          config domain.AIConfig, onDelta func(string)) (string, error)
  }
  func (a ACPAnalyzer) GenerateTextStream(ctx context.Context, systemPrompt, userPrompt string,
      config domain.AIConfig, onDelta func(string)) (string, error)
  ```

- [ ] **Step 1: 写失败的测试** `acp_stream_test.go`

两个测试：

`TestACPGenerateTextStreamHandsOverEachChunkAsItArrives` —— 假 agent 分三条 `session/update` 送 `"A"` / `"B"` / `"C"`，断言 `onDelta` 收到恰好 `["A","B","C"]`，且返回的全文是 `"ABC"`。

`TestACPStreamCallbackIsNotHoldingTheClientLock` —— `onDelta` 里调一次 `client.lastSeen()`。`acpAnalysisClient.mu` 是 `sync.Mutex`，压着锁调就是自死锁，测试会挂在 3s 的 `TimeoutSeconds` 上失败。这是唯一能自动抓到锁纪律违规的办法。

第二个测试拿不到内部的 `client` 句柄，所以改成等价形式：`onDelta` 里 `time.Sleep(50ms)` 并断言整轮仍然成功——如果回调压着锁，watchdog 的 `lastSeen()` 会被堵住，配合极小的 stall 窗口会把运行判死。用 `ACPAnalyzer{stall: 30*time.Millisecond}` 触发。

- [ ] **Step 2: 跑测试确认失败**

`go test ./internal/infrastructure/ai/ -run TestACPGenerateTextStream -v`
Expected: FAIL，`GenerateTextStream` undefined。

- [ ] **Step 3: 实现**

`acpAnalysisClient` 加字段 `onDelta func(string)`。`SessionUpdate` 拆成两段——锁内记账并取出新文本，锁外回调：

```go
func (c *acpAnalysisClient) SessionUpdate(_ context.Context, params acp.SessionNotification) error {
	text := c.record(params)
	// Outside the lock on purpose: onDelta writes the HTTP response and can
	// block on a slow reader. Holding c.mu across it would also block the stall
	// watchdog's lastSeen(), and a wedged reader would be diagnosed as a wedged
	// agent.
	if text != "" && c.onDelta != nil {
		c.onDelta(text)
	}
	return nil
}
```

`record` 是原来 `SessionUpdate` 的全部内容，返回本次追加进 `chunks` 的文本（没有则空串）。

`startACPSession` 加一个末位参数 `onDelta func(string)`，构造 client 时带上；三个现有调用点（`ProbeOptions`、`GenerateText`、`GenerateFromImage`）传 `nil`。

`GenerateTextStream` 是现在 `GenerateText` 的全部内容，只是把 `onDelta` 透传给 `startACPSession`；`GenerateText` 改成 `return a.GenerateTextStream(ctx, systemPrompt, userPrompt, config, nil)`。

`TextStreamer` 接口声明放 `dispatcher.go`（和 `ProviderAnalyzer` 同处）。

- [ ] **Step 4: 跑测试确认通过**

`go test ./internal/infrastructure/ai/ -count=1`
Expected: ok（`TestACPPromptSurvivesRunLongerThanTheStallWindow` 在满并发下偶发超时，单跑复验）。

- [ ] **Step 5: 提交**

```bash
git add backend/internal/infrastructure/ai/
git commit -m "feat(acp): hand each text chunk over as it arrives"
```

---

### Task 2: Dispatcher 的流式分发与降级

**Files:**
- Modify: `backend/internal/infrastructure/ai/dispatcher.go`
- Test: `backend/internal/infrastructure/ai/dispatcher_test.go`

**Interfaces:**
- Consumes: `TextStreamer`（Task 1）
- Produces: `func (d AnalyzerDispatcher) GenerateTextStream(...) (string, error)`

- [ ] **Step 1: 写失败的测试**

`TestDispatcherStreamsFromAProviderThatCan` —— 假 ACP provider 实现 `TextStreamer`，断言 `onDelta` 被逐块调用。

`TestDispatcherFallsBackToOneDeltaForAProviderThatCannot` —— provider 只有 `GenerateText`（OpenAI 那条就是），断言 `onDelta` 恰好被调用一次、参数是全文。这条是 OpenAI 兼容 provider 不改代码却仍然能用的保证。

`TestDispatcherStreamEmitsNoDeltaForEmptyText` —— 全文为空时 `onDelta` 一次都不调（下游靠「有没有 delta」决定要不要已经提交响应头）。

- [ ] **Step 2: 跑测试确认失败**

`go test ./internal/infrastructure/ai/ -run TestDispatcherStream -v`
Expected: FAIL，undefined。

- [ ] **Step 3: 实现**

```go
func (d AnalyzerDispatcher) GenerateTextStream(ctx context.Context, systemPrompt, userPrompt string,
	config domain.AIConfig, onDelta func(string)) (string, error) {
	provider, err := d.pick(config)
	if err != nil {
		return "", err
	}
	// A provider that cannot stream is not broken — it answers all at once. One
	// delta carrying the whole text keeps every caller on a single code path.
	if streamer, ok := provider.(TextStreamer); ok {
		return streamer.GenerateTextStream(ctx, systemPrompt, userPrompt, config, onDelta)
	}
	text, err := provider.GenerateText(ctx, systemPrompt, userPrompt, config)
	if err == nil && text != "" && onDelta != nil {
		onDelta(text)
	}
	return text, err
}
```

顺带抽出 `pick(config) (ProviderAnalyzer, error)`，`GenerateText` / `AnalyzePortfolio` / `GenerateTextStream` 三处共用——现在那个 switch 抄了三遍。

- [ ] **Step 4: 跑测试确认通过**

`go test ./internal/infrastructure/ai/ -count=1`
Expected: ok

- [ ] **Step 5: 提交**

```bash
git add backend/internal/infrastructure/ai/
git commit -m "feat(ai): dispatch streaming text, one delta for providers that cannot"
```

---

### Task 3: AskAnswerer 与 AskService 的流式变体

**Files:**
- Modify: `backend/internal/infrastructure/ai/ask.go`
- Modify: `backend/internal/infrastructure/ai/ask_account.go`
- Modify: `backend/internal/application/ask_service.go`
- Modify: `backend/internal/application/ask_account_service.go`（若存在；否则账户版在 `ask_service.go` 里）
- Test: `backend/internal/application/ask_stream_test.go`（新建）

**Interfaces:**
- Consumes: `AnalyzerDispatcher.GenerateTextStream`（Task 2）
- Produces:
  ```go
  // ai 层
  func (a AskAnswerer) AskStream(ctx context.Context, askCtx domain.AskContext,
      history []domain.AskTurn, question string, config domain.AIConfig,
      onDelta func(string)) (string, error)
  // application 层
  func (s *AskService) AskStream(ctx context.Context, userID string, command AskCommand,
      onDelta func(string)) (AskResult, error)
  func (s *AskAccountService) AskAccountStream(ctx context.Context, userID string,
      command AskCommand, onDelta func(string)) (AskResult, error)
  ```

- [ ] **Step 1: 写失败的测试**

`TestAskServiceStreamPassesDeltasThrough` —— 假 generator 实现流式接口并吐两块，断言 `onDelta` 收到两块、`AskResult.Answer` 是全文、`ContextNotes` 与非流式一致。

`TestAskServiceStreamFallsBackForANonStreamingGenerator` —— 假 generator 只有 `Ask`，断言 `onDelta` 被调用一次（全文），结果不变。这条锁住「现有 fake 不用改」这个前提。

`TestAskServiceAskStillWorks` —— 直接调 `Ask`，断言与改动前行为一致（它现在委托给 `AskStream(..., nil)`）。

- [ ] **Step 2: 跑测试确认失败**

`go test ./internal/application/ -run TestAskServiceStream -v`
Expected: FAIL，undefined。

- [ ] **Step 3: 实现**

`ai.AskAnswerer`：加一个私有可选接口并断言，与 Task 2 同形。

```go
// textStreamer is the optional streaming half of TextGenerator.
type textStreamer interface {
	GenerateTextStream(ctx context.Context, systemPrompt, userPrompt string,
		config domain.AIConfig, onDelta func(string)) (string, error)
}
```

`AskStream` 是现在 `Ask` 的全部内容，只把最后那次 `GenerateText` 换成：能流就流，不能流就 `GenerateText` + 一次 `onDelta`。`Ask` 改成 `return a.AskStream(..., nil)`。

`application.AskService`：`AskStream` 是现在 `Ask` 的全部内容，最后那次 `s.generator.Ask(...)` 换成对 `askStreamer` 的断言：

```go
// askStreamer is the optional streaming half of AskGenerator. A type assertion
// rather than a method on AskGenerator: that interface has fakes in four test
// files, none of which needs streaming.
type askStreamer interface {
	AskStream(ctx context.Context, askCtx domain.AskContext, history []domain.AskTurn,
		question string, config domain.AIConfig, onDelta func(string)) (string, error)
}
```

`Ask` 改成 `return s.AskStream(ctx, userID, command, nil)`。账户版同形。

- [ ] **Step 4: 跑测试确认通过**

`go test ./internal/application/ ./internal/infrastructure/ai/ -count=1`
Expected: ok

- [ ] **Step 5: 提交**

```bash
git add backend/internal/
git commit -m "feat(ask): stream the answer through the ask services"
```

---

### Task 4: AssistantService.TurnStream

**Files:**
- Modify: `backend/internal/application/assistant_service.go`
- Test: `backend/internal/application/assistant_stream_test.go`（新建）

**Interfaces:**
- Consumes: `AskService.AskStream`、`AskAccountService.AskAccountStream`（Task 3）
- Produces:
  ```go
  func (s *AssistantService) TurnStream(ctx context.Context, userID string,
      cmd AssistantTurnCommand, onDelta func(string)) (AssistantTurnResult, error)
  ```

- [ ] **Step 1: 写失败的测试**

`TestTurnStreamStreamsAnAskAnswer` —— 路由判成 `ask`，断言 `onDelta` 收到答案的各块，且 `Result.Reply` 末尾仍然带上 `（…notes…）`（notes 是在全文之后拼的，只出现在 `done` 里，不在 delta 里——这个不对称必须被测到，否则前端会重复渲染）。

`TestTurnStreamDoesNotStreamForAProposalIntent` —— 路由判成 `add_trade`，断言 `onDelta` 一次都没被调用。

`TestTurnDelegatesToTurnStream` —— 调 `Turn`，断言行为与改动前一致。

- [ ] **Step 2: 跑测试确认失败**

`go test ./internal/application/ -run TestTurnStream -v`
Expected: FAIL，undefined。

- [ ] **Step 3: 实现**

`Turn` 的全部内容搬进 `TurnStream(ctx, userID, cmd, onDelta)`；`Turn` 改成 `return s.TurnStream(ctx, userID, cmd, nil)`。

`onDelta` 只透传给 `s.answer(...)` 与 `s.answerAccount(...)`，两者各加一个末位 `onDelta func(string)` 参数。它们内部对 `s.ask` / `s.askAccount` 做可选接口断言：

```go
// assistantAskStreamer / assistantAskAccountStreamer are the optional streaming
// halves of AssistantAsk / AssistantAskAccount.
type assistantAskStreamer interface {
	AskStream(ctx context.Context, userID string, cmd AskCommand, onDelta func(string)) (AskResult, error)
}
type assistantAskAccountStreamer interface {
	AskAccountStream(ctx context.Context, userID string, cmd AskCommand, onDelta func(string)) (AskResult, error)
}
```

**注意 notes 的不对称**：`answer` 现在是 `reply := result.Answer` 然后 `reply += "\n\n（" + notes + "）"`。delta 只覆盖 `result.Answer`，notes 只在 `done.result.Reply` 里。前端在 `done` 时用 `result.reply` 整体替换流式缓冲，所以最终显示是对的。这一点写进代码注释。

- [ ] **Step 4: 跑测试确认通过**

`go test ./internal/application/ -count=1`
Expected: ok

- [ ] **Step 5: 提交**

```bash
git add backend/internal/application/
git commit -m "feat(assistant): stream the answer for the two question intents"
```

---

### Task 5: NDJSON 流式响应辅助

**Files:**
- Create: `backend/internal/interfaces/http/ndjson_stream.go`
- Test: `backend/internal/interfaces/http/ndjson_stream_test.go`

**Interfaces:**
- Produces:
  ```go
  type ndjsonStream struct{ /* … */ }
  func newNDJSONStream(c *gin.Context) *ndjsonStream
  func (s *ndjsonStream) Delta(text string)          // 幂等地提交响应头，然后写一行
  func (s *ndjsonStream) Started() bool              // 是否已经提交过响应头
  func (s *ndjsonStream) Done(result any)            // 写 done 行（必要时先提交响应头）
  func (s *ndjsonStream) Fail(code, message string)  // 写 error 行
  ```

- [ ] **Step 1: 写失败的测试**

用 `httptest.NewRecorder()` + `gin.CreateTestContext`：

- `TestNDJSONStreamWritesDeltasThenDone` —— 两个 delta + done，断言响应体是三行、逐行 `json.Unmarshal` 后的 `type` 依次为 `delta/delta/done`，`done.result` 与传入对象一致。
- `TestNDJSONStreamSetsTheHeadersProxiesNeed` —— 断言 `Content-Type: application/x-ndjson` 与 `X-Accel-Buffering: no`。
- `TestNDJSONStreamStaysUncommittedUntilTheFirstDelta` —— 只 `newNDJSONStream` 不写，断言 `Started() == false` 且 recorder 的 body 为空。**这是「delta 之前出错仍能发真实状态码」的全部依据。**
- `TestNDJSONStreamDoneWithoutAnyDeltaStillWritesNDJSON` —— 直接 `Done(x)`，断言恰好一行 `done`。
- `TestNDJSONStreamSkipsEmptyDeltas` —— `Delta("")` 不提交响应头、不写任何东西。

- [ ] **Step 2: 跑测试确认失败**

`go test ./internal/interfaces/http/ -run TestNDJSONStream -v`
Expected: FAIL，undefined。

- [ ] **Step 3: 实现**

```go
// ndjsonStream writes one JSON object per line, flushing each so the reader gets
// it now rather than at the end.
//
// It stays uncommitted until the first line: a status code can only be sent
// once, before the body, so every failure that lands before the model has
// written anything — bad config, missing portfolio, an agent that will not
// launch, a stall with no output yet — keeps its real 4xx/5xx and the ordinary
// error body. Only a failure after text is already on the wire has to be
// reported in-band.
type ndjsonStream struct {
	c *gin.Context
	// mu guards started and the writer: deltas arrive on the ACP SDK's reader
	// goroutine while the handler goroutine writes the final line.
	mu      sync.Mutex
	started bool
}
```

`commitLocked()` 设两个头 + `c.Status(200)`。`writeLocked(v any)` 做 `json.Marshal` + `Write` + `\n` + `c.Writer.Flush()`。

- [ ] **Step 4: 跑测试确认通过**

`go test ./internal/interfaces/http/ -count=1`
Expected: ok

- [ ] **Step 5: 提交**

```bash
git add backend/internal/interfaces/http/
git commit -m "feat(http): an NDJSON stream that stays uncommitted until the first line"
```

---

### Task 6: 两个 handler 接线

**Files:**
- Modify: `backend/internal/interfaces/http/handlers_ask.go`
- Modify: `backend/internal/interfaces/http/handlers_assistant.go`
- Test: `backend/internal/interfaces/http/handlers_ask_stream_test.go`（新建）
- Test: `backend/internal/interfaces/http/handlers_assistant_stream_test.go`（新建）

**Interfaces:**
- Consumes: `ndjsonStream`（Task 5）、`AskService.AskStream`（Task 3）、`AssistantService.TurnStream`（Task 4）
- Produces: 无（终端）

- [ ] **Step 1: 写失败的测试**

对每个端点各四条：

1. 能流的 use case → 断言 200、`Content-Type: application/x-ndjson`、body 是 delta 行 + done 行，`done.result` 与非流式响应对象逐字段相等。
2. 不能流的 use case（只有 `Ask` / `Turn` 的 fake）→ 断言仍然返回**今天那个 `application/json` 一次性响应**。这条保证现有前端和现有测试不被打断。
3. 第一个 delta 之前报 `repository.ErrNotFound` → 断言 404 + 现有错误 JSON。
4. 第一个 delta 之后报错 → 断言 200 且最后一行是 `{"type":"error",...}`。

- [ ] **Step 2: 跑测试确认失败**

`go test ./internal/interfaces/http/ -run 'Stream' -v`
Expected: FAIL

- [ ] **Step 3: 实现**

两个 handler 各加一个可选接口断言，不改 `AskUseCase` / `AssistantUseCase`：

```go
// askStreamUseCase is the optional streaming half of AskUseCase. Asserted rather
// than added to the interface: AskUseCase has fakes in the handler tests that do
// not need streaming, and a non-streaming use case must keep working.
type askStreamUseCase interface {
	AskStream(ctx context.Context, userID string, command application.AskCommand,
		onDelta func(string)) (application.AskResult, error)
}
```

handler 形状（两处同形）：

```go
streamer, ok := h.useCase.(askStreamUseCase)
if !ok {
	// unchanged JSON path
	...
	return
}
stream := newNDJSONStream(c)
result, err := streamer.AskStream(c.Request.Context(), currentUserID(c), command, stream.Delta)
if err != nil {
	if !stream.Started() {
		// the existing error taxonomy, untouched
		switch { case errors.Is(err, repository.ErrNotFound): ... }
		return
	}
	stream.Fail("INTERNAL", getUserFacingMessage(err))
	return
}
stream.Done(result)
```

`handlers_assistant.go` 只改 JSON 那条分支；`multipart/form-data` 的 `turnWithImage` 一行不动。

- [ ] **Step 4: 跑测试确认通过**

`go test ./... -count=1`（在 `backend/` 下）
Expected: 全 ok

- [ ] **Step 5: 提交**

```bash
git add backend/internal/interfaces/http/
git commit -m "feat(http): stream ask and assistant answers as NDJSON"
```

---

### Task 7: 前端 NDJSON 读取与 abort 识别

**Files:**
- Create: `frontend/src/lib/ndjson.ts`
- Modify: `frontend/src/lib/api.ts`（`isAbortError`）
- Test: `frontend/src/lib/ndjson.test.ts`（新建）
- Test: `frontend/src/lib/api.test.ts`（追加）

**Interfaces:**
- Produces:
  ```ts
  export type NDJSONEvent =
    | { type: 'delta'; text: string }
    | { type: 'done'; result: unknown }
    | { type: 'error'; code?: string; message?: string }
  export async function readNDJSON(res: Response, onEvent: (e: NDJSONEvent) => void): Promise<void>
  export function isAbortError(error: unknown): boolean  // 扩展后
  ```

- [ ] **Step 1: 写失败的测试**

`ndjson.test.ts`：
- 三行一次给全 → `onEvent` 三次，顺序正确。
- **一行被切成两个 chunk** → 断言 `onEvent` 只在整行到齐后触发一次，且不抛 `SyntaxError`。这是这个文件存在的唯一理由。
- 末行没有换行符 → 仍然被交付（`flush` tail）。
- 空行被跳过。

`api.test.ts` 追加：`isAbortError(new DOMException('aborted','AbortError'))` 为 `true`；`isAbortError(new TypeError('Failed to fetch'))` 为 `false`。

- [ ] **Step 2: 跑测试确认失败**

`./node_modules/.bin/vitest run src/lib/ndjson.test.ts src/lib/api.test.ts`
Expected: FAIL

- [ ] **Step 3: 实现**

```ts
// readNDJSON delivers each complete JSON line as it arrives.
//
// The tail buffer is the whole point: a network chunk boundary lands wherever it
// lands, routinely mid-line, and handing half an object to JSON.parse is the one
// failure this file exists to prevent.
export async function readNDJSON(res: Response, onEvent: (e: NDJSONEvent) => void): Promise<void> {
  const reader = res.body?.getReader()
  if (!reader) return
  const decoder = new TextDecoder()
  let tail = ''
  for (;;) {
    const { done, value } = await reader.read()
    if (done) break
    tail += decoder.decode(value, { stream: true })
    const lines = tail.split('\n')
    tail = lines.pop() ?? ''
    for (const line of lines) emit(line, onEvent)
  }
  emit(tail, onEvent)
}
```

`emit` 跳过空行，`JSON.parse` 失败时静默忽略该行（半行只可能出现在 tail，而 tail 只在流结束后 emit 一次）。

`isAbortError` 扩展：

```ts
export function isAbortError(error: unknown): boolean {
  // fetch aborts throw a DOMException named AbortError; axios sets ERR_CANCELED.
  // The streaming paths use fetch, the rest still use axios, so both count.
  if (error instanceof Error && error.name === 'AbortError') return true
  return axios.isAxiosError(error) && error.code === 'ERR_CANCELED'
}
```

`getApiErrorMessage` 已经先查 `isAbortError`，所以「请求已停止」自动覆盖 fetch 那条。

- [ ] **Step 4: 跑测试确认通过**

`./node_modules/.bin/vitest run src/lib/`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add frontend/src/lib/ndjson.ts frontend/src/lib/ndjson.test.ts frontend/src/lib/api.ts frontend/src/lib/api.test.ts
git commit -m "feat(web): read NDJSON streams and recognise a fetch abort"
```

---

### Task 8: 两个 API 客户端接上 onDelta

**Files:**
- Modify: `frontend/src/lib/ask-api.ts`
- Modify: `frontend/src/lib/assistant-api.ts`
- Create: `frontend/src/lib/stream-post.ts`
- Test: `frontend/src/lib/stream-post.test.ts`（新建）

**Interfaces:**
- Consumes: `readNDJSON`（Task 7）
- Produces:
  ```ts
  // stream-post.ts
  export async function streamPostJSON<T>(path: string, body: unknown, opts: {
    signal?: AbortSignal
    onDelta?: (text: string) => void
  }): Promise<T>
  // 两个客户端各加末位可选参数
  askPortfolio(portfolioId, question, history, signal?, onDelta?): Promise<AskResult>
  assistantTurn(body, signal?, onDelta?): Promise<AssistantTurnResult>
  ```

- [ ] **Step 1: 写失败的测试**

`stream-post.test.ts`（mock 全局 `fetch`）：
- NDJSON 响应 → `onDelta` 逐块被调用，promise resolve 成 `done.result`。
- 只有 `done`、零 delta（代理缓冲的情形）→ resolve 成 result，`onDelta` 未被调用。
- 流里有 `error` 行 → promise reject，`getApiErrorMessage` 能拿到 `message`。
- 非 NDJSON 的 `application/json` 响应（服务端走了降级分支）→ 直接解析成 result。**这条保证前后端可以分别部署。**
- 非 2xx → reject，401 触发 `notifyUnauthorized`。

- [ ] **Step 2: 跑测试确认失败**

`./node_modules/.bin/vitest run src/lib/stream-post.test.ts`
Expected: FAIL

- [ ] **Step 3: 实现**

`stream-post.ts` 用裸 `fetch`（照 `task-api.ts` 的既有做法带 `Authorization`、401 时 `notifyUnauthorized`）。按 `Content-Type` 分流：`application/x-ndjson` 走 `readNDJSON`，其余走 `res.json()`。抛错时构造一个带 `message` 的 `Error`，使 `getApiErrorMessage` 的 `error instanceof Error` 分支能给出服务端文案。

两个客户端各加末位 `onDelta?`；**不传就走原来的 axios 路径**，签名向后兼容，现有测试与调用方不受影响。

- [ ] **Step 4: 跑测试确认通过**

`./node_modules/.bin/vitest run src/lib/`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add frontend/src/lib/
git commit -m "feat(web): post and stream the answer back on the same request"
```

---

### Task 9: AskPanel 逐字渲染

**Files:**
- Modify: `frontend/src/components/AskPanel.tsx`
- Test: `frontend/src/components/AskPanel.test.tsx`

**Interfaces:**
- Consumes: `askPortfolio(..., onDelta)`（Task 8）

- [ ] **Step 1: 写失败的测试**

`AskPanel.test.tsx` 追加 `it('renders the answer as it streams in')` —— mock `askPortfolio` 在 resolve 之前先调两次 `onDelta`，断言两段文本先后出现在屏幕上、resolve 之后落成正式 turn 且流式缓冲清空（用 `getAllByText` 断言不重复）。

- [ ] **Step 2: 跑测试确认失败**

`./node_modules/.bin/vitest run src/components/AskPanel.test.tsx`
Expected: FAIL

- [ ] **Step 3: 实现**

加 `const [streaming, setStreaming] = useState('')`。`mutationFn` 里传 `onDelta: (t) => setStreaming((prev) => prev + t)`，`onMutate` 清空，`onSettled` 清空。`isPending && streaming` 时用与正式 turn 相同的 `ReactMarkdown` + `remarkGfm` 渲染那段缓冲，避免出字瞬间版式跳变。

- [ ] **Step 4: 跑测试确认通过**

`./node_modules/.bin/vitest run src/components/AskPanel.test.tsx`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add frontend/src/components/AskPanel.tsx frontend/src/components/AskPanel.test.tsx
git commit -m "feat(web): show the portfolio answer as it is written"
```

---

### Task 10: AssistantDrawer 逐字渲染

**Files:**
- Modify: `frontend/src/components/assistant/AssistantDrawer.tsx`
- Test: `frontend/src/components/assistant/AssistantDrawer.test.tsx`

**Interfaces:**
- Consumes: `assistantTurn(..., onDelta)`（Task 8）

- [ ] **Step 1: 写失败的测试**

追加 `it('renders the reply as it streams in')`，与 Task 9 同形，但断言目标是抽屉里那条 pending 气泡：流式期间它显示缓冲文本而不是「正在想…」，`done` 之后显示 `result.reply`（含末尾的 `（…notes…）`）。

同时追加 `it('still shows 正在想… before the first delta')` —— 锁住空白期的行为不变，这也是设计文档里那条已知局限的回归测试。

- [ ] **Step 2: 跑测试确认失败**

`./node_modules/.bin/vitest run src/components/assistant/AssistantDrawer.test.tsx`
Expected: FAIL

- [ ] **Step 3: 实现**

与 Task 9 同形：一份 `streaming` 局部状态，`AssistantDrawer.tsx:333` 那行 `{turn.isPending && <p …>正在想…</p>}` 改成「有缓冲就渲染缓冲，没有就显示正在想…」。

- [ ] **Step 4: 跑测试确认通过**

`./node_modules/.bin/vitest run src/components/assistant/`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add frontend/src/components/assistant/
git commit -m "feat(web): show the assistant reply as it is written"
```

---

### Task 11: 全量验证与部署

- [ ] **Step 1: 后端全量**

```bash
cd backend && PATH="$HOME/sdk/go1.24.3/bin:$PATH" go build ./... && \
  PATH="$HOME/sdk/go1.24.3/bin:$PATH" go test ./... -count=1
```
Expected: 全 ok。`TestACPPromptSurvivesRunLongerThanTheStallWindow` 偶发超时是已知的环境性 flaky，单跑复验。

- [ ] **Step 2: 前端全量**

```bash
cd frontend && npx tsc -b && ./node_modules/.bin/vitest run --maxWorkers=3
```
Expected: `tsc -b` 静默通过（**不是** `--noEmit`，根 tsconfig 是 references，`--noEmit` 检查零个文件）。vitest 全绿；`DashboardPage` 那条 15s 超时在满并发下偶发，单跑复验。

- [ ] **Step 3: 部署**

按 `.claude/skills/deploy` 走：tar 同步 → 查孤儿文件 → 服务器端 `setsid nohup docker compose up -d --build` → 轮询 `/tmp/deploy.done` 与 `EXIT_0` → `curl` 验活。

- [ ] **Step 4: 线上验证流式真的在流**

在服务器上直接打端点，用 `curl -N`（关缓冲）观察行是否分批到达：

```bash
curl -N -s -o - -w '\n' -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"question":"我这个组合里哪个持仓风险最大？","history":[]}' \
  http://127.0.0.1:8000/api/portfolios/<id>/ask
```

断言：响应头有 `X-Accel-Buffering: no`，多行 `{"type":"delta"...}` 分批到达，最后一行是 `{"type":"done"...}`。

- [ ] **Step 5: 推 origin master**

```bash
https_proxy=http://127.0.0.1:7890 http_proxy=http://127.0.0.1:7890 git push origin master
```

---

## 自查

**Spec 覆盖：** 传输协议 → Task 5/6/7/8；后端可选接口 → Task 1/2/3/4；错误处理分界线 → Task 5 的 `Started()` + Task 6 的两条错误测试；`X-Accel-Buffering` → Task 5；前端 fetch + `isAbortError` → Task 7；两个组件渲染 → Task 9/10；测试清单 → 各 Task 的 Step 1；已知局限的空白期行为 → Task 10 有回归测试锁住。

**与 spec 的一处偏离：** spec 写了 `assistantTurnWithImage` 也加 `onDelta`；本计划不改带图路径——它产出识别任务和卡片，没有长文本可流，改它只会把 multipart + fetch 的复杂度引进来换零收益。已回写 spec。

**类型一致性：** `onDelta func(string)` 在 Go 侧五层同名同签名；TS 侧 `onDelta?: (text: string) => void` 三处一致；`NDJSONEvent` 的 `type` 取值与后端写出的三种字符串一一对应。
