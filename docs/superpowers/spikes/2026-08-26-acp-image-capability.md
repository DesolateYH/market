# Spike：ACP 这条线能不能读图

2026-08-26 · 结论：**能**，方案甲成立。

## 要回答的问题

`acp-go-sdk v0.13.5` 有 `acp.ImageBlock(data, mimeType)`，`PromptCapabilities.Image` 也是协议里的标准能力。但 SDK 支持不等于 agent 实现了。两个问题：

1. `@zed-industries/claude-code-acp@0.16.2` 在 initialize 时是否声明 `promptCapabilities.image`？
2. 它收到 image 内容块之后，是否真的把图递给模型？

## 怎么查的

生产容器里就装着这个包（镜像在构建期 `npm install -g` 到固定版本），直接读它的产物，不猜：

```
docker exec market-backend-1 sh -c 'cd /usr/local/lib/node_modules/@zed-industries/claude-code-acp/dist && ...'
```

## 结果

**一、能力声明**（`acp-agent.js:63`）

```js
protocolVersion: 1,
agentCapabilities: {
    promptCapabilities: {
        image: true,
        embeddedContext: true,
    },
    ...
```

**二、真的递给模型**（`acp-agent.js:1031`）

```js
case "image":
    if (chunk.data) {
        content.push({
            type: "image",
            source: { type: "base64", data: chunk.data, media_type: chunk.mimeType },
        });
    }
    else if (chunk.uri && chunk.uri.startsWith("http")) { ... }
```

即 ACP 的 image 块被转成 Anthropic Messages API 的图片块。base64 内联和 http URI 两条路都认，我们走 base64。

## 对设计的影响

- 设计文档 3.0 的阻塞项解除，**不需要退到方案乙**（另配 OpenAI 兼容视觉端点）。
- 3.3 的能力闸门仍然要做：`image: true` 是**这一个版本这一个 agent** 的答案，codex-acp 或未来版本可能不同。闸门读 initialize 的返回值，不写死。
- `media_type` 直接取自我们传的 `mimeType`，所以 `ImportImage.ContentType` 必须是真实类型（前端分块输出的是 `image/jpeg`）。

## 没有验证的

没有真的发一次带图 prompt 拿回抽取结果——那需要在服务器上消耗一次 Opus 视觉额度，且要挂载的 Claude 登录态。代码路径已经确凿，剩下的由实现阶段的端到端冒烟覆盖。
