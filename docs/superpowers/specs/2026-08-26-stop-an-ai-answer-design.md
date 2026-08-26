# 停止正在进行的 AI 提问

2026-08-26

## 问题

问 AI 一个问题之后，没有任何办法把它停下来。想换个问法、发现问错了、或者单纯等不下去了，唯一的选择是盯着转圈等到它自己结束——而在 ACP 上一次回答要 40–100 秒起步。

停不下来的是两条**同步请求**：

- `AskPanel`（组合详情页「问一问这个组合」）→ `POST /portfolios/:id/ask`
- 助手抽屉的对话 → `POST /assistant/turn`，含带图那条

两处都是普通 `useMutation` + axios POST，没有停止按钮，也从不传 `AbortSignal`。

任务那几条（截图导入、组合分析、快速分析）不在此列：它们走任务中心，`Registry.Cancel` 已经真的 `cancel()` 掉 context。

## 后端其实已经是对的

这件事的关键发现：**只要前端真的断开连接，后端就已经会连带停止，包括杀掉 Opus 子进程。**

- `handlers_ask.go:41` 和 `handlers_assistant.go:49` 都传 `c.Request.Context()`；
- application 层这两条路上没有任何 `context.Background()` / `WithoutCancel` 脱钩（只有 cleanup 和调度器有，都是有意的）；
- `deploy/nginx/conf.d/market.conf` 没有设 `proxy_ignore_client_abort`，默认 off，客户端中断会关掉上游连接；
- ACP 走 `exec.CommandContext(ctx, ...)`，`defer sess.cleanup()` 里有 `killProcessTree`。

所以这不是一个「后端要新增取消能力」的需求，而是一个「前端从来不断」的缺口。**后端架构不动。**

## 目标

- 两条同步 AI 路径可以手动停止，后端连带停止。
- 停止之后不丢已经打好的问题。
- 「已停止」和「网络断了」「超时」在屏幕上和日志里都分得开。

## 非目标

- 不做跨刷新 / 跨设备的停止（用户明确选了「当前标签页能停就行」）。不把这两条路改成任务。
- 不给 `assistantApply` 停止按钮，理由见下。
- 不动任务中心已有的取消。

## 一、范围，以及一条刻意不加的

加停止：`askPortfolio`、`assistantTurn`、`assistantTurnWithImage`。

**`assistantApply` 不加。** 它是把提案**落账写入**。中途断开一个写请求，服务端可能已经写进去一半——用户以为停住了，流水其实记上了。一个会撒谎的按钮比没有按钮糟。这条路径的正确答案是让它跑完。

## 二、前端机制

**停止按钮**：`isPending` 时，发送按钮**原地变成**停止按钮，而不是并排多一个。手机上那一行已经很挤，而且「发送」和「停止」在同一时刻只有一个是有意义的。

**AbortController**：每个 mutation 一个 `useRef<AbortController | null>`，`mutationFn` 里新建、`onSettled` 清空，`signal` 透传给 axios。

**API 签名**：三个函数各加一个可选的末位 `signal?: AbortSignal`。可选是为了不惊动别的调用方，也因为「不传 = 不可中止」是这里正确的默认。

## 三、「已停止」不能长得像「网络断了」（真缺陷）

`src/lib/api.ts` 的 `getApiErrorMessage` 没有 `ERR_CANCELED` 分支。中止没有 `error.response`，所以会掉进：

```
return '无法连接到服务器，请检查网络后重试'
```

用户点了停止，屏幕告诉他检查网络。

修法：

- 新增 `isAbortError(err)`：`axios.isCancel(err)` 或 `err.code === 'ERR_CANCELED'`。
- `getApiErrorMessage` 加一条分支，返回「已停止」。它在**排在 `!error.response` 之前**，否则永远走不到。
- 超时那条（`ECONNABORTED`）保持不动——两者从此分得开，这正是重点。

**中止不是错误**：组件不把它塞进红色的「AI 没连上」区块，而是气泡下面一行灰字加一个重发按钮。

## 四、停止之后留在屏幕上的东西

**助手抽屉**复用现成的：已经有 `lastAsked` 和一个重试按钮（`AssistantDrawer.tsx:309`，`onClick={() => send(lastAsked)}`）。停止走同一套，只是文案与颜色不同。

**一个必须处理的细节**：`send()` 在发请求**之前**就把用户气泡推进了 `bubbles`，而 history 是从 `bubbles` 现算的。所以停止后直接 `send(lastAsked)` 会把那条问题**既作为 message、又作为 history 的最后一轮**发出去。文件第 84 行的注释正好警告过这个形状。

修法：停止时把那条用户气泡**回滚**（连同 `lastAsked` 一起进一个「已停止」状态），重发时它作为 message 重新入列，history 因此不含它。

**AskPanel** 不用新增状态：`setQuestion('')` 只在 `onSuccess` 里，所以停止后输入框里的问题原样还在，重发就是再点一次发送。

## 五、超时（行为变更）

`askPortfolio` 的 axios 超时是 90 秒，`assistantTurn` 是 120 秒。而 ACP 每次调用要新起 agent 子进程再跑 Opus——实测一次 JSON 抽取就要 40–100 秒。这两个数本来就在超时边缘，**而超时的表现和「卡住」一模一样**。

有了停止按钮之后，「什么时候放弃」应该由人决定。两条路的超时提到 **300 秒**，和 nginx 的 `proxy_read_timeout 300s` 对齐。超时不取消，只是不再比一次正常回答还短。

## 六、后端：两条小改动，不动架构

**① 客户端中断不该记成内部错误。** 今天一个被中止的请求走 `writeInternalError`，于是日志里出现 `internal error: POST /api/portfolios/x/ask: context canceled`，读起来像服务器坏了；同时它还试图往一个已经没了的连接写 500。

新增 `writeCanceled` 分支：识别 `context.Canceled`，记一行说明是客户端停的，回 **499**（nginx 表示 client closed request 的那个码）。响应体没人收得到，但状态码会进访问日志——**这就是「后端真的停了」在线上唯一可验证的证据。**

**② 一条扫描式守卫测试。** 这两个 handler 必须用 `c.Request.Context()`。整个功能的正确性全押在这一行上，而它是那种「改成 `context.Background()` 照样编译、照样跑通、只有账单会知道」的地方——正是这个仓库一贯用扫描测试守住的形状（见 `user_scoping_test.go`、`error_language_test.go`）。

## 测试

**前端**

- 点停止 → 传给 api 的 signal 确实被 abort。
- 停止后：用户气泡被回滚、出现「已停止」和重发按钮、**不**显示成网络错误。
- 重发一次：message 是那句问题，且 history 里**不含**它（防那条重复）。
- `AskPanel`：停止后输入框内容还在。
- `isAbortError` / `getApiErrorMessage`：中止说「已停止」，超时仍说「超时」，两者不混。

**后端**

- `writeCanceled`：`context.Canceled` → 499，且不进 `internal error` 日志。
- 扫描守卫：`handlers_ask.go` / `handlers_assistant.go` 里调用 use case 时必须传 `c.Request.Context()`。

## 交付顺序

1. 后端：`writeCanceled` + 扫描守卫
2. 前端：`isAbortError` + `getApiErrorMessage` 分支
3. 前端：三个 api 加 `signal`，超时提到 300s
4. 前端：`AskPanel` 停止按钮
5. 前端：`AssistantDrawer` 停止按钮 + 回滚 + 重发
6. 全量验证 → 部署 → 推送
