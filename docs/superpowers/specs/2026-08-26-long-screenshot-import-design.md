# 长截图导入：分块上传 + 让 AI 视觉真正跑起来

2026-08-26

## 问题

用户持有 20–50 只基金，习惯用一张长截图（约 1080×15000–30000 px，6–12 屏）一次性导入组合。两件事同时挡着他：

1. **上传被 18MB 上限拒绝。** 报错文案是「截图超过 18MB 上限」，说明原图确实以原始体积到了服务器。
2. **识别准确率低。** 用户以为这是 AI 读图不准，实际是 **AI 视觉从来没有跑过一次**。

### 根因一：压缩静默失败，不是图太大

同一张图转成 JPEG(0.85) 只有 4–9MB，离 18MB 很远。真正的缺陷在 `frontend/src/lib/compress-screenshot.ts`：它要同时持有一个全尺寸 `ImageBitmap`（1080×28800×4 ≈ 124MB）和一个同尺寸 canvas（再 124MB）。手机 WebView 分配不出这 250MB，`toBlob` 返回 null，代码 `return file` **静默**回退到原始 PNG，然后撞上 18MB。

文件顶部的注释写着「this is an optimisation, never a gate」——立意是对的，但它没有预见到「优化失效」本身就等于「门关上了」。

### 根因二：ACP provider 没有图片入口

```go
// portfolio_import_service.go:246
canUseVision := s.vision != nil && aiConfig.NormalizedProvider() == domain.AIProviderOpenAICompatible
```

全仓库只有 `OpenAIAnalyzer` 实现了 `GenerateFromImage`。生产环境用的是 ACP provider（claude-code），因此 `canUseVision` 恒为 false，每一次截图导入走的都是腾讯云 OCR——而 OCR 把表格压成裸文本行，模型只能猜哪个金额属于哪只基金，这正是 2026-07-31 那次改造要摆脱的东西。

### 连带：24 片切片上限会跟着炸

`maxImageSlices = 24`。12 屏的图今天就已经切到 22–24 片，正好卡在上限；引入分块重叠后总片数会超，后面的持仓被**静默丢掉**，只留一句「图片太长，只识别了前 N 段」。

## 目标

- 长截图不再撞 18MB。
- 截图识别始终走 AI 视觉，OCR 退居显式开关后的最后手段。
- 任何一条降级路径都说出来，不静默。
- 桌面端与助手截图那条线行为不变。

## 非目标

- 不改 `quietRows` / `gapCut` 那套按行间空白找切点的逻辑（有测试，是保证「不把一行基金拦腰切断」的核心机制）。
- 不改 `mergeImportDrafts` 的去重口径。
- 不改任务 / 进度 / 预览 / 重试那条链的形状。
- 不需要重新出 APK（改动全在前端 JS 与后端 Go，壳只是个 WebView）。

## 数据流

```
今天:  File(40MB PNG) ──compressScreenshot(失败,静默)──> 原图 ──POST──> ✗ 18MB
                                                             │(成功时)
                                            SliceLongScreenshot(每图 24 片) → 6 路并发 → merge
                                            provider≠openai → 整张图丢给 OCR

改后:  File(40MB PNG) ──sliceScreenshot()──> [chunk1..chunkN] (JPEG, 共 4-9MB)
                                                  │ 一次 POST，多个同名 image part，part 顺序即上下顺序
                                                  ↓
                            每块各自 SliceLongScreenshot（切点逻辑不动）
                                                  ↓
                            切片按块顺序拼接，**总片数**预算 40（原来是每图 24）
                                                  ↓
                            ImageAnalyzerDispatcher 按 provider 选图片通道（openai / acp）
                                                  ↓
                            现有 mergeImportDrafts 按 名字+金额 去重 → 重叠行自动消化
```

## 一、前端：`sliceScreenshot`

新文件 `frontend/src/lib/slice-screenshot.ts`，取代 `compressScreenshot` 成为上传前的入口；`compressScreenshot` 保留为降级路径。

```
sliceScreenshot(file) -> File[]
```

- **≤3MB 原样返回单元素数组**，走今天的路径，零风险。
- 超过就：`createImageBitmap(file)` 解码**一次** → 建**一个可复用的小 canvas**（宽 × 单块高）→ 逐块 `drawImage` 裁剪 → `toBlob('image/jpeg', 0.85)`。

峰值内存从「全尺寸位图 + 全尺寸 canvas ≈ 250MB」降到「全尺寸位图 + 一块 canvas ≈ 158MB」。这是本方案里**必然成立**的那一半，不依赖任何未验证的浏览器行为。

**参数**

| 名字 | 值 | 理由 |
|---|---|---|
| `CHUNK_SLICE_MULTIPLE` | 6 | 单块高 = 6 × 服务端切片高（宽 ×1.2），1080 上约 7800px |
| `CHUNK_OVERLAP_RATIO` | 0.15 | 与服务端 `sliceOverlapRatio` 同值同理由：一行基金被切断时要在某一块里完整存在 |
| `JPEG_QUALITY` | 0.85 | 沿用现值 |
| `MAX_CHUNKS` | 12 | 与后端 `maxImportImages` 对齐，超出说明图长到该被截断预算管了 |

**可选优化（需 spike 才用）**：`createImageBitmap(file, sx, sy, sw, sh)` 的裁剪重载理论上在解码期裁剪，那样连全尺寸位图都不用要。但规范写的是「先解码再裁剪」，若 Chromium 每块都全量解码，N 块就是 N 次全解码，反而更糟。**实测确认更省才启用**，否则用上面那条稳的。

**错误处理**

- 任何一块编码失败 → **整体中止并抛错**，绝不上传部分块。上传 8 块里的 3 块等于静默导入了一部分持仓，正是这个项目一直在打的那类缺陷。
- 分块整体失败 → 退回 `compressScreenshot` → 再失败才传原图。**每一级降级都要写进抛出的错误信息或警告**，不再静默。

## 二、后端：接受一组图

### 2.1 存储层：`ImportStore` 从一张图变成一组图

`Put(userID, img ImportImage)` / `Image(userID, id)` 改成持有 `[]ImportImage`，**只保留 `Images()` 一个读取口**。不留 `Image()` 返回第一张这种便利方法——否则迟早有人在多块导入上调它、静默只读到第一块。`bytes()`（管过期裁剪）改成跨图求和。

`assistant_screenshot_queue.go` 传单元素切片，行为不变。

### 2.2 读取层：宽窄两个口

- `readUploadedImages(c) ([]ImportImage, bool)`：读 `form.File["image"]` 的**全部同名 part**，顺序即上下顺序。
- `readUploadedImage(c) (ImportImage, bool)`：变成「要求恰好一张」的薄包装，助手继续用它。

字段名不变，**旧客户端传单张照样能用**。

新常量 `maxImportImages = 12`：挡的是坏客户端塞几百个碎 part 变成几百个识别任务。

**文案**：现在写死「截图超过 18MB 上限」。多块之后，`http.MaxBytesError` 那条路要说的是整次上传的体积，不是单张；单张超限仍说单张。两句话分开。

### 2.3 切片预算改成整次导入的总数

`SliceLongScreenshot` 现在自己管 24 片上限。改成接收剩余预算：

```go
func SliceLongScreenshot(img ImportImage, budget int) ([]ImportImage, bool, error)
```

worker 按块顺序循环累加，**`maxImageSlices` 24 → 40**。`truncated` 的含义变成「预算用尽」，那句「只识别了前 N 段」照旧成立。

40 是用户明确选的：12 屏的图切完约 26–31 片，40 留余量；代价是最坏情况从 4 波变 7 波。

### 2.4 OCR 回退路径也要按块走

视觉全失败时会回退 `recognizeWithOCR(ctx, img)`，它吃的是**整张图**。多块之后要按块逐个 OCR 再拼接——否则回退路径只读第一块，而且是在「视觉已经失败」这种最不该再丢数据的时刻。

## 三、后端：让 AI 视觉真正跑起来

### 3.0 前置 spike（阻塞项）

`acp-go-sdk v0.13.5` 有 `acp.ImageBlock(data, mimeType)`，`PromptCapabilities.Image` 是 agent 在 initialize 时声明的标准能力。但 SDK 支持 ≠ `@zed-industries/claude-code-acp@0.16.2` 真的实现了。

**spike 要回答两个问题**：agent 是否声明 `PromptCapabilities.Image`；带图 prompt 是否真能拿到抽取结果。

**spike 不通过 → 本节整个换成方案乙**：主 provider 保持 ACP，另配一个 OpenAI 兼容的多模态端点专用于截图识别。其余各节不受影响。

### 3.1 新开窄接口，不动 `ProviderAnalyzer`

`ProviderAnalyzer` 有两个方法、两个实现、若干测试替身。往上加方法会打断全部替身（本仓库第十一批踩过）。另开：

```go
type ProviderImageAnalyzer interface {
    GenerateFromImage(ctx context.Context, systemPrompt, userPrompt string,
                      img application.ImportImage, config domain.AIConfig) (string, error)
}

type ImageAnalyzerDispatcher struct {
    openAICompatible ProviderImageAnalyzer
    acp              ProviderImageAnalyzer
}
```

和 `AnalyzerDispatcher` 同形状、同两个 provider、同 default 分支报错。`NewVisionImportStructurer()` 从写死的 `NewOpenAIAnalyzer()` 改成吃这个 dispatcher。

### 3.2 `ACPAnalyzer.GenerateFromImage`

和 `GenerateText` 完全同一条路（起会话 → 套选项 → 设模型 → Prompt → cleanup），只有 prompt 内容不同：

```go
Prompt: []acp.ContentBlock{
    acp.TextBlock(systemPrompt),
    acp.ImageBlock(base64.StdEncoding.EncodeToString(img.Bytes), img.ContentType),
    acp.TextBlock(userPrompt),
}
```

**顺序是「指令 → 图 → 提问」**，不是把文字全拼在前面：单图抽取时这个顺序对 Claude 的准确率更好，而且现有两段 prompt 一个字都不用改。

### 3.3 能力闸门，不静默降级

`conn.Initialize` 现在把返回值丢了（`if _, err := conn.Initialize(...)`）。改成留下 `AgentCapabilities.PromptCapabilities.Image` 挂在会话句柄上；agent 不支持就返回一个**有类型的错误**（`domain.ErrAIImageUnsupported`），一路传到界面说清楚「当前模型不支持读图」，而不是无声退回 OCR。

### 3.4 删掉 `canUseVision` 里的 provider 判断

```go
- canUseVision := s.vision != nil && aiConfig.NormalizedProvider() == domain.AIProviderOpenAICompatible
+ canUseVision := s.vision != nil
```

能不能读图由 provider 自己回答，不再由调用方猜。**这一行就是「始终用 AI」的开关。**

### 3.5 OCR 降为显式开关后的最后手段

现在视觉全失败会静默回退 OCR，然后把一份低准确率的结果当成功交出去。改成：

- 默认**失败就明确报错并保留重试**（截图仍在服务器上，重试不用重新上传）。
- 只有用户在设置里显式勾选「允许 OCR 兜底」时才回退，且结果上必须带警告说明它来自 OCR。

理由：一份看起来成功、金额却是错的持仓表，比一个明确的失败糟得多。

### 3.6 两个预算做成 provider 相关

`visionSliceTimeout = 90s` 和 `visionBudget = 8min` 是按 OpenAI 端点的延迟定的。ACP **每片都要新起一个 agent 子进程**再跑 Opus 视觉，90 秒很可能不够。两个数按 provider 分档，ACP 走更宽的一档。

## 测试

**前端** `slice-screenshot.test.ts`（jsdom 没有 canvas，桩掉 `createImageBitmap` 与 `HTMLCanvasElement.prototype.toBlob`）：

- ≤3MB 原样透传，且不碰 canvas。
- 块数由尺寸算出，块间确实有重叠。
- **某块编码失败时一个字节都不上传**（抛错，不返回部分数组）。
- 分块失败时降级到 `compressScreenshot`，且降级这件事被说出来。

**后端**：

- `readUploadedImages`：单 part（兼容）、多 part、part 数超限、单张超限与整体超限两句不同的话。
- `ImportStore`：多图存取、`Images()` 是唯一读取口、`bytes()` 跨图求和。
- 切片预算跨图累计；截断时点名的是尾部。
- `ImageAnalyzerDispatcher`：两个 provider 各自分发，未知 provider 报错。
- `ACPAnalyzer.GenerateFromImage`：prompt 里三个块的**顺序**；agent 不声明 image 能力时返回 `ErrAIImageUnsupported` 而不是别的错。
- `recognize`：视觉全失败且未开 OCR 兜底 → 报错而不是回退；开了 → 回退并带警告。
- OCR 回退按块逐个跑并拼接。

**不动**：`image_slice_test.go`（gap-aware 切点）、`import_merge_test.go`。

## 交付顺序

1. spike：ACP 图片能力（阻塞后续 3.x）
2. 后端 3.1–3.4：图片 dispatcher + ACP 图片能力 + 打开 `canUseVision`
3. 后端 3.5–3.6：OCR 兜底开关 + provider 分档预算
4. 后端 2.1–2.4：多图存储 / 读取 / 预算 / OCR 按块
5. 前端一：`sliceScreenshot` + 多 part 上传
6. 全量验证（`tsc -b` → `eslint` → `vitest` → `go vet` → `go test`）

第 2–3 步单独就能解决「准确率低」，不依赖第 4–5 步；第 4–5 步单独就能解决 18MB。两条线互不阻塞，按上面的顺序是因为准确率那条更痛。
