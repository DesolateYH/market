# 支付宝持仓长图导入 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把一张 30+ 只基金的支付宝滚动长截图，准确地导入成组合持仓。

**Architecture:** 后端把长图按重叠切片，逐片交给视觉模型直接读出 JSON（不再走「OCR 拍平成文本行 → 文本模型猜配对」），合并去重后匹配基金代码；视觉不可用时回退现有 OCR 链路。另加两道人工可控的保险：用户手抄的持仓总额做合计校验，以及一个不走 AI 的粘贴补录入口。

**Tech Stack:** Go 1.24（标准库 `image` 切片、`sashabaranov/go-openai` v1.41.2 的 `MultiContent` 传图）、Gin、React + TypeScript + Vitest。

## Global Constraints

- 后端命令前缀：`export PATH="$HOME/sdk/go1.24.3/bin:$PATH"`。（`go version` 可能显示 `go1.25.0` 且伴随 `_find_up: command not found` 噪音，这是 gvm 包装造成的，不影响构建与测试。）
- 前端命令前缀：`export PATH="$HOME/.nvm/versions/node/v20.20.0/bin:$PATH"`。非交互 shell 默认 node v10 会直接报错。
- 后端测试风格：标准库 `testing` + 手写 fake struct，**不引入 testify 或任何新测试依赖**。
- 前端测试风格：`vitest` + `@testing-library/react` + `vi.mock` 模块级 mock。
- 分层约定：`domain` 不依赖任何内部包；`application` 只依赖 `domain`；`infrastructure` 可依赖 `application` 与 `domain`（`infrastructure/ocr/tencent.go` 已如此）。
- 用户可见文案一律中文，与现有导入流程的措辞风格一致（如「未识别到可导入的持仓」）。
- 不新增任何 Go module 依赖。切片只用标准库。
- 图片不落盘，仅在请求内处理。

---

### Task 1: 长图切片纯函数

**Files:**
- Create: `backend/internal/application/image_slice.go`
- Test: `backend/internal/application/image_slice_test.go`

**Interfaces:**
- Consumes: 现有 `application.ImportImage`（`portfolio_import_service.go:17-21`，字段 `Filename` / `ContentType` / `Bytes`）
- Produces: `func SliceLongScreenshot(img ImportImage) ([]ImportImage, bool, error)` — 返回切片列表、是否因超过片数上限被截断、错误。常量 `maxImageSlices = 12`。

- [ ] **Step 1: 写失败的测试**

创建 `backend/internal/application/image_slice_test.go`：

```go
package application

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

func testPNGBytes(t *testing.T, width int, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func decodeSize(t *testing.T, data []byte) (int, int) {
	t.Helper()
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Width, cfg.Height
}

func TestSliceLongScreenshotKeepsNormalImageWhole(t *testing.T) {
	img := ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)}
	slices, truncated, err := SliceLongScreenshot(img)
	if err != nil {
		t.Fatal(err)
	}
	if truncated {
		t.Fatal("expected no truncation")
	}
	if len(slices) != 1 {
		t.Fatalf("expected 1 slice, got %d", len(slices))
	}
	if !bytes.Equal(slices[0].Bytes, img.Bytes) {
		t.Fatal("expected the original bytes to pass through untouched")
	}
}

// The cut-off is deliberately exclusive: an image exactly twice as tall as it
// is wide still reads fine, so it must not pay the slicing cost.
func TestSliceLongScreenshotTreatsExactlyTwiceAsTallAsNormal(t *testing.T) {
	img := ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 200)}
	slices, _, err := SliceLongScreenshot(img)
	if err != nil {
		t.Fatal(err)
	}
	if len(slices) != 1 {
		t.Fatalf("expected 1 slice, got %d", len(slices))
	}
}

func TestSliceLongScreenshotCutsTallImageWithOverlap(t *testing.T) {
	img := ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 500)}
	slices, truncated, err := SliceLongScreenshot(img)
	if err != nil {
		t.Fatal(err)
	}
	if truncated {
		t.Fatal("expected no truncation")
	}
	if len(slices) != 5 {
		t.Fatalf("expected 5 slices, got %d", len(slices))
	}
	for i, slice := range slices {
		width, height := decodeSize(t, slice.Bytes)
		if width != 100 || height != 120 {
			t.Fatalf("slice %d: expected 100x120, got %dx%d", i, width, height)
		}
		if slice.ContentType != "image/png" {
			t.Fatalf("slice %d: expected image/png, got %q", i, slice.ContentType)
		}
	}
}

// Truncating in silence would let a partial import look complete.
func TestSliceLongScreenshotReportsTruncation(t *testing.T) {
	img := ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 4000)}
	slices, truncated, err := SliceLongScreenshot(img)
	if err != nil {
		t.Fatal(err)
	}
	if !truncated {
		t.Fatal("expected truncation to be reported")
	}
	if len(slices) != maxImageSlices {
		t.Fatalf("expected %d slices, got %d", maxImageSlices, len(slices))
	}
}

func TestSliceLongScreenshotRejectsUndecodableBytes(t *testing.T) {
	img := ImportImage{ContentType: "image/png", Bytes: []byte("not an image")}
	if _, _, err := SliceLongScreenshot(img); err == nil {
		t.Fatal("expected an error for undecodable bytes")
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/backend && \
export PATH="$HOME/sdk/go1.24.3/bin:$PATH" && \
go test ./internal/application/ -run TestSliceLongScreenshot -count=1
```

Expected: FAIL，`undefined: SliceLongScreenshot`、`undefined: maxImageSlices`

- [ ] **Step 3: 写实现**

创建 `backend/internal/application/image_slice.go`：

```go
package application

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg" // register the JPEG decoder
	"image/png"

	"market-backend/internal/domain"
)

const (
	// A screenshot taller than this multiple of its width is a scrolling
	// capture, not a single screen.
	longImageAspectRatio = 2.0
	// Each slice is kept close to a normal screen shape: a whole scrolling
	// screenshot gets scaled past legibility by both OCR services and vision
	// models, which is the main source of misreads.
	sliceHeightRatio = 1.2
	// Slices overlap because a cut landing mid-row would leave that row half
	// visible in both neighbours, so neither could read it.
	sliceOverlapRatio = 0.15
	maxImageSlices    = 12
)

// SliceLongScreenshot cuts a tall scrolling screenshot into overlapping
// slices. Normal-shaped images pass through untouched. The bool reports
// whether the image was longer than maxImageSlices could cover.
func SliceLongScreenshot(img ImportImage) ([]ImportImage, bool, error) {
	decoded, _, err := image.Decode(bytes.NewReader(img.Bytes))
	if err != nil {
		return nil, false, fmt.Errorf("%w：图片无法解析", domain.ErrInvalidHolding)
	}
	bounds := decoded.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil, false, fmt.Errorf("%w：图片尺寸无效", domain.ErrInvalidHolding)
	}
	if float64(height) <= longImageAspectRatio*float64(width) {
		return []ImportImage{img}, false, nil
	}

	sliceHeight := int(float64(width) * sliceHeightRatio)
	step := sliceHeight - int(float64(sliceHeight)*sliceOverlapRatio)
	if step <= 0 {
		step = sliceHeight
	}

	slices := make([]ImportImage, 0, maxImageSlices)
	truncated := false
	for top := 0; top < height; top += step {
		bottom := top + sliceHeight
		if bottom > height {
			// Anchor the last slice to the bottom so it keeps a full height
			// instead of ending up as a sliver.
			bottom = height
			if height-sliceHeight > 0 {
				top = height - sliceHeight
			} else {
				top = 0
			}
		}
		encoded, err := encodeSlice(decoded, image.Rect(bounds.Min.X, bounds.Min.Y+top, bounds.Max.X, bounds.Min.Y+bottom))
		if err != nil {
			return nil, false, err
		}
		slices = append(slices, ImportImage{
			Filename:    fmt.Sprintf("slice-%d.png", len(slices)+1),
			ContentType: "image/png",
			Bytes:       encoded,
		})
		if bottom >= height {
			break
		}
		if len(slices) >= maxImageSlices {
			truncated = true
			break
		}
	}
	return slices, truncated, nil
}

func encodeSlice(src image.Image, rect image.Rectangle) ([]byte, error) {
	dst := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	draw.Draw(dst, dst.Bounds(), src, rect.Min, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, fmt.Errorf("encode image slice: %w", err)
	}
	return buf.Bytes(), nil
}
```

- [ ] **Step 4: 运行测试确认通过**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/backend && \
export PATH="$HOME/sdk/go1.24.3/bin:$PATH" && \
go test ./internal/application/ -run TestSliceLongScreenshot -count=1 -v 2>&1 | tail -20
```

Expected: 5 个测试全 PASS，最后一行 `ok  market-backend/internal/application`

- [ ] **Step 5: 提交**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market && \
git add backend/internal/application/image_slice.go backend/internal/application/image_slice_test.go && \
git commit -m "feat(import): slice tall scrolling screenshots into overlapping pieces"
```

---

### Task 2: 视觉结构化器与图像请求

**Files:**
- Create: `backend/internal/infrastructure/ai/vision_import_structurer.go`
- Create: `backend/internal/infrastructure/ai/vision_import_structurer_test.go`
- Modify: `backend/internal/infrastructure/ai/openai_analyzer.go`（追加 `GenerateFromImage` 方法）

**Interfaces:**
- Consumes: `application.ImportImage`；`extractJSONPayload(string) string`（已存在于 `ai/json_extract.go`，`import_structurer.go:44` 在用）
- Produces:
  - `type ImageGenerator interface { GenerateFromImage(ctx context.Context, systemPrompt string, userPrompt string, img application.ImportImage, config domain.AIConfig) (string, error) }`
  - `func NewVisionImportStructurer() VisionImportStructurer`
  - `func NewVisionImportStructurerWithGenerator(generator ImageGenerator) VisionImportStructurer`
  - `func (s VisionImportStructurer) StructureImage(ctx context.Context, img application.ImportImage, config domain.AIConfig) ([]domain.ImportedHoldingDraft, error)`
  - `func buildImageDataURL(img application.ImportImage) string`（包私有）

- [ ] **Step 1: 写失败的测试**

创建 `backend/internal/infrastructure/ai/vision_import_structurer_test.go`：

```go
package ai

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type fakeImageGenerator struct {
	report  string
	err     error
	gotURL  string
	gotUser string
}

func (f *fakeImageGenerator) GenerateFromImage(_ context.Context, _ string, userPrompt string, img application.ImportImage, _ domain.AIConfig) (string, error) {
	f.gotURL = buildImageDataURL(img)
	f.gotUser = userPrompt
	return f.report, f.err
}

func TestVisionImportStructurerParsesJSON(t *testing.T) {
	gen := &fakeImageGenerator{report: `[
		{"name":"鹏华新能源汽车主题混合C","amount":1503.04,"yesterday_gain":-26.25,"holding_gain":-169.32},
		{"name":"中欧医疗创新股票C","amount":974.05}
	]`}
	s := NewVisionImportStructurerWithGenerator(gen)
	got, err := s.StructureImage(context.Background(), application.ImportImage{ContentType: "image/png", Bytes: []byte("png")}, domain.AIConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "鹏华新能源汽车主题混合C" || got[0].Amount != 1503.04 {
		t.Fatalf("unexpected drafts: %+v", got)
	}
	if got[1].Amount != 974.05 {
		t.Fatalf("unexpected second draft: %+v", got[1])
	}
}

func TestVisionImportStructurerToleratesCodeFence(t *testing.T) {
	gen := &fakeImageGenerator{report: "```json\n[{\"name\":\"华夏成长混合\",\"amount\":500}]\n```"}
	s := NewVisionImportStructurerWithGenerator(gen)
	got, err := s.StructureImage(context.Background(), application.ImportImage{Bytes: []byte("png")}, domain.AIConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "华夏成长混合" {
		t.Fatalf("unexpected drafts: %+v", got)
	}
}

func TestVisionImportStructurerRejectsNonJSON(t *testing.T) {
	s := NewVisionImportStructurerWithGenerator(&fakeImageGenerator{report: "抱歉，我看不清这张图"})
	if _, err := s.StructureImage(context.Background(), application.ImportImage{Bytes: []byte("png")}, domain.AIConfig{}); err == nil {
		t.Fatal("expected a parse error")
	}
}

func TestVisionImportStructurerPropagatesGeneratorError(t *testing.T) {
	s := NewVisionImportStructurerWithGenerator(&fakeImageGenerator{err: errors.New("boom")})
	if _, err := s.StructureImage(context.Background(), application.ImportImage{Bytes: []byte("png")}, domain.AIConfig{}); err == nil {
		t.Fatal("expected the generator error to propagate")
	}
}

func TestBuildImageDataURLUsesContentTypeAndBase64(t *testing.T) {
	got := buildImageDataURL(application.ImportImage{ContentType: "image/jpeg", Bytes: []byte("hi")})
	if got != "data:image/jpeg;base64,aGk=" {
		t.Fatalf("unexpected data URL: %q", got)
	}
}

func TestBuildImageDataURLDefaultsToPNG(t *testing.T) {
	got := buildImageDataURL(application.ImportImage{Bytes: []byte("hi")})
	if !strings.HasPrefix(got, "data:image/png;base64,") {
		t.Fatalf("unexpected data URL: %q", got)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/backend && \
export PATH="$HOME/sdk/go1.24.3/bin:$PATH" && \
go test ./internal/infrastructure/ai/ -run "TestVisionImportStructurer|TestBuildImageDataURL" -count=1
```

Expected: FAIL，`undefined: NewVisionImportStructurerWithGenerator`、`undefined: buildImageDataURL`

- [ ] **Step 3: 写结构化器**

创建 `backend/internal/infrastructure/ai/vision_import_structurer.go`：

```go
package ai

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

// ImageGenerator sends one image plus a prompt to a multimodal model.
type ImageGenerator interface {
	GenerateFromImage(ctx context.Context, systemPrompt string, userPrompt string, img application.ImportImage, config domain.AIConfig) (string, error)
}

type VisionImportStructurer struct {
	generator ImageGenerator
}

func NewVisionImportStructurer() VisionImportStructurer {
	return NewVisionImportStructurerWithGenerator(NewOpenAIAnalyzer())
}

func NewVisionImportStructurerWithGenerator(generator ImageGenerator) VisionImportStructurer {
	return VisionImportStructurer{generator: generator}
}

const visionImportSystemPrompt = `你是一个严格的信息抽取器。只输出 JSON 数组，不输出 Markdown、解释或代码块。`

const visionImportUserPrompt = `这是基金持仓列表的截图，请逐行提取持仓。
每个元素字段为 name, amount, yesterday_gain, holding_gain。
name 是基金名称；amount 是“金额”（持有市值），不是昨日收益或持有收益。
无法确定的收益字段省略；顶部或底部被截断、看不全的行不要输出。`

// StructureImage reads one image. Slicing and per-slice error handling belong
// to the caller, so a single unreadable slice never sinks the whole import.
func (s VisionImportStructurer) StructureImage(ctx context.Context, img application.ImportImage, config domain.AIConfig) ([]domain.ImportedHoldingDraft, error) {
	if len(img.Bytes) == 0 {
		return []domain.ImportedHoldingDraft{}, nil
	}
	report, err := s.generator.GenerateFromImage(ctx, visionImportSystemPrompt, visionImportUserPrompt, img, config)
	if err != nil {
		return nil, err
	}
	var drafts []domain.ImportedHoldingDraft
	if err := json.Unmarshal([]byte(extractJSONPayload(report)), &drafts); err != nil {
		return nil, fmt.Errorf("parse vision import JSON: %w", err)
	}
	return drafts, nil
}

func buildImageDataURL(img application.ImportImage) string {
	contentType := img.ContentType
	if contentType == "" {
		contentType = "image/png"
	}
	return "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(img.Bytes)
}
```

- [ ] **Step 4: 在 OpenAIAnalyzer 上实现 GenerateFromImage**

修改 `backend/internal/infrastructure/ai/openai_analyzer.go`。把 import 块改为：

```go
import (
	"context"
	"fmt"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	openai "github.com/sashabaranov/go-openai"
)
```

在文件末尾追加：

```go
// A 30-holding screenshot slice produces more JSON than GenerateText's 1600
// token ceiling allows; a truncated response surfaces as an opaque JSON parse
// error, so the vision path gets its own headroom.
const visionMaxTokens = 4000

func (a OpenAIAnalyzer) GenerateFromImage(ctx context.Context, systemPrompt string, userPrompt string, img application.ImportImage, config domain.AIConfig) (string, error) {
	clientConfig := openai.DefaultConfig(config.APIKey)
	if config.BaseURL != "" {
		clientConfig.BaseURL = config.BaseURL
	}
	modelName := config.ModelName
	if modelName == "" {
		modelName = openai.GPT4o
	}

	client := openai.NewClientWithConfig(clientConfig)
	resp, err := client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model: modelName,
		Messages: []openai.ChatCompletionMessage{
			{
				Role:    openai.ChatMessageRoleSystem,
				Content: systemPrompt,
			},
			{
				Role: openai.ChatMessageRoleUser,
				MultiContent: []openai.ChatMessagePart{
					{Type: openai.ChatMessagePartTypeText, Text: userPrompt},
					{
						Type: openai.ChatMessagePartTypeImageURL,
						ImageURL: &openai.ChatMessageImageURL{
							URL:    buildImageDataURL(img),
							Detail: openai.ImageURLDetailHigh,
						},
					},
				},
			},
		},
		Temperature: 0.1,
		MaxTokens:   visionMaxTokens,
	})
	if err != nil {
		return "", fmt.Errorf("AI vision request failed: %w", err)
	}
	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("AI vision request returned no choices")
	}

	return resp.Choices[0].Message.Content, nil
}
```

- [ ] **Step 5: 运行测试确认通过**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/backend && \
export PATH="$HOME/sdk/go1.24.3/bin:$PATH" && \
go test ./internal/infrastructure/ai/ -count=1
```

Expected: PASS（包括原有的 ai 包测试，确认新 import 没破坏 dispatcher）

- [ ] **Step 6: 提交**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market && \
git add backend/internal/infrastructure/ai/vision_import_structurer.go \
        backend/internal/infrastructure/ai/vision_import_structurer_test.go \
        backend/internal/infrastructure/ai/openai_analyzer.go && \
git commit -m "feat(import): read holdings straight from images with a vision model"
```

---

### Task 3: 切片结果合并去重

**Files:**
- Create: `backend/internal/application/import_merge.go`
- Test: `backend/internal/application/import_merge_test.go`

**Interfaces:**
- Consumes: `domain.ImportedHoldingDraft`
- Produces: `func mergeImportDrafts(drafts []domain.ImportedHoldingDraft) ([]domain.ImportedHoldingDraft, []string)` — 返回合并后的草稿与 warning 列表（包私有，供 Task 4 的 service 调用）

- [ ] **Step 1: 写失败的测试**

创建 `backend/internal/application/import_merge_test.go`：

```go
package application

import (
	"strings"
	"testing"

	"market-backend/internal/domain"
)

// Overlapping slices re-read the same rows by design; identical rows are the
// expected noise, not a finding worth showing the user.
func TestMergeImportDraftsDropsIdenticalDuplicates(t *testing.T) {
	got, warnings := mergeImportDrafts([]domain.ImportedHoldingDraft{
		{Name: "中欧医疗创新股票C", Amount: 974.05},
		{Name: "中欧医疗创新股票C", Amount: 974.05},
		{Name: "华夏成长混合", Amount: 500},
	})
	if len(got) != 2 {
		t.Fatalf("expected 2 drafts, got %d: %+v", len(got), got)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected no warnings, got %v", warnings)
	}
}

func TestMergeImportDraftsNormalizesNameBeforeComparing(t *testing.T) {
	got, _ := mergeImportDrafts([]domain.ImportedHoldingDraft{
		{Name: "中欧医疗创新股票C", Amount: 974.05},
		{Name: " 中欧医疗创新股票C ", Amount: 974.05},
	})
	if len(got) != 1 {
		t.Fatalf("expected 1 draft, got %d: %+v", len(got), got)
	}
}

// Same fund, different amount means a cut damaged one of the readings — or the
// user really holds two share classes with the same name. Guessing between
// those would silently corrupt the number, so both rows survive and the user
// is told to pick.
func TestMergeImportDraftsKeepsConflictingAmountsAndWarns(t *testing.T) {
	got, warnings := mergeImportDrafts([]domain.ImportedHoldingDraft{
		{Name: "易方达蓝筹精选混合", Amount: 1200},
		{Name: "易方达蓝筹精选混合", Amount: 120},
	})
	if len(got) != 2 {
		t.Fatalf("expected both rows kept, got %d: %+v", len(got), got)
	}
	if len(warnings) != 1 {
		t.Fatalf("expected 1 warning, got %v", warnings)
	}
	if !strings.Contains(warnings[0], "易方达蓝筹精选混合") {
		t.Fatalf("warning should name the fund, got %q", warnings[0])
	}
}

func TestMergeImportDraftsWarnsOncePerFund(t *testing.T) {
	_, warnings := mergeImportDrafts([]domain.ImportedHoldingDraft{
		{Name: "易方达蓝筹精选混合", Amount: 1200},
		{Name: "易方达蓝筹精选混合", Amount: 120},
		{Name: "易方达蓝筹精选混合", Amount: 12},
	})
	if len(warnings) != 1 {
		t.Fatalf("expected 1 warning, got %v", warnings)
	}
}

// Nameless rows are counted and reported by the caller; swallowing them here
// would make that count wrong.
func TestMergeImportDraftsPassesNamelessRowsThrough(t *testing.T) {
	got, _ := mergeImportDrafts([]domain.ImportedHoldingDraft{
		{Name: "", Amount: 100},
		{Name: "", Amount: 200},
	})
	if len(got) != 2 {
		t.Fatalf("expected nameless rows preserved, got %+v", got)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/backend && \
export PATH="$HOME/sdk/go1.24.3/bin:$PATH" && \
go test ./internal/application/ -run TestMergeImportDrafts -count=1
```

Expected: FAIL，`undefined: mergeImportDrafts`

- [ ] **Step 3: 写实现**

创建 `backend/internal/application/import_merge.go`：

```go
package application

import (
	"fmt"
	"strconv"
	"strings"

	"market-backend/internal/domain"
)

// mergeImportDrafts folds the per-slice readings into one list. Overlapping
// slices are guaranteed to re-read rows, so exact repeats are dropped; a name
// read with two different amounts is kept in full because picking one would
// silently corrupt the number.
func mergeImportDrafts(drafts []domain.ImportedHoldingDraft) ([]domain.ImportedHoldingDraft, []string) {
	merged := make([]domain.ImportedHoldingDraft, 0, len(drafts))
	warnings := []string{}
	seen := make(map[string]bool, len(drafts))
	firstAmount := make(map[string]float64, len(drafts))
	warned := make(map[string]bool, len(drafts))

	for _, draft := range drafts {
		name := strings.TrimSpace(draft.Name)
		if name == "" {
			merged = append(merged, draft)
			continue
		}
		key := normalizeImportName(name)
		dedupeKey := key + "|" + strconv.FormatFloat(draft.Amount, 'f', 2, 64)
		if seen[dedupeKey] {
			continue
		}
		seen[dedupeKey] = true

		if previous, ok := firstAmount[key]; ok {
			if !warned[key] {
				warnings = append(warnings, fmt.Sprintf(
					"%s 在不同切片里读出了不同金额（%.2f / %.2f），请核对后删掉多余的一条",
					name, previous, draft.Amount))
				warned[key] = true
			}
		} else {
			firstAmount[key] = draft.Amount
		}
		merged = append(merged, draft)
	}
	return merged, warnings
}

func normalizeImportName(value string) string {
	replacer := strings.NewReplacer(" ", "", "　", "", "-", "", "_", "")
	return strings.ToUpper(replacer.Replace(strings.TrimSpace(value)))
}
```

- [ ] **Step 4: 运行测试确认通过**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/backend && \
export PATH="$HOME/sdk/go1.24.3/bin:$PATH" && \
go test ./internal/application/ -run TestMergeImportDrafts -count=1 -v 2>&1 | tail -15
```

Expected: 5 个测试全 PASS

- [ ] **Step 5: 提交**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market && \
git add backend/internal/application/import_merge.go backend/internal/application/import_merge_test.go && \
git commit -m "feat(import): merge overlapping slice readings and flag amount conflicts"
```

---

### Task 4: 服务编排 —— 视觉主路径与 OCR 回退

**Files:**
- Modify: `backend/internal/domain/import.go`（新增 engine 常量与 `PortfolioImportPreview.Engine` 字段）
- Modify: `backend/internal/application/portfolio_import_service.go`（重写 `ImportScreenshot`）
- Modify: `backend/internal/application/portfolio_import_service_test.go`（既有测试需跟随行为变化）
- Modify: `backend/main.go:88-93`（接线 Vision）

**Interfaces:**
- Consumes: `SliceLongScreenshot`（Task 1）、`mergeImportDrafts`（Task 3）、`ai.VisionImportStructurer.StructureImage`（Task 2）
- Produces:
  - `type VisionStructurer interface { StructureImage(ctx context.Context, img ImportImage, config domain.AIConfig) ([]domain.ImportedHoldingDraft, error) }`
  - `PortfolioImportServiceArgs` 新增字段 `Vision VisionStructurer`
  - `domain.ImportEngineVision = "vision"` / `domain.ImportEngineOCR = "tencent_cloud"`
  - `PortfolioImportPreview.Engine string \`json:"engine"\``

- [ ] **Step 1: 先读既有测试，确认哪些会因行为变化而失败**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/backend && \
grep -n "func Test\|GetOCRConfig\|ErrInvalidOCRConfig" internal/application/portfolio_import_service_test.go
```

关键行为变化：**OCR 配置校验从「进函数就校验」挪到「只有走 OCR 路径才校验」**。原来未配 OCR 必然报错，现在配了视觉模型就不需要 OCR 配置。断言「未配 OCR 就报错」的既有测试要改成「未配 OCR **且** 无视觉能力时才报错」。

- [ ] **Step 2: 写失败的测试**

在 `backend/internal/application/portfolio_import_service_test.go` 末尾追加（fake 类型名若与既有冲突，沿用既有的即可）：

```go
type fakeVisionStructurer struct {
	perCall [][]domain.ImportedHoldingDraft
	errs    []error
	calls   int
}

func (f *fakeVisionStructurer) StructureImage(_ context.Context, _ ImportImage, _ domain.AIConfig) ([]domain.ImportedHoldingDraft, error) {
	idx := f.calls
	f.calls++
	if idx < len(f.errs) && f.errs[idx] != nil {
		return nil, f.errs[idx]
	}
	if idx < len(f.perCall) {
		return f.perCall[idx], nil
	}
	return []domain.ImportedHoldingDraft{}, nil
}

func TestImportScreenshotUsesVisionForOpenAICompatibleProvider(t *testing.T) {
	vision := &fakeVisionStructurer{perCall: [][]domain.ImportedHoldingDraft{{
		{Name: "华夏成长混合", Amount: 500},
	}}}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  vision,
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image: ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if preview.Engine != domain.ImportEngineVision {
		t.Fatalf("expected vision engine, got %q", preview.Engine)
	}
	if len(preview.Items) != 1 || preview.Items[0].Name != "华夏成长混合" {
		t.Fatalf("unexpected items: %+v", preview.Items)
	}
	if vision.calls != 1 {
		t.Fatalf("expected 1 vision call for a normal-shaped image, got %d", vision.calls)
	}
}

func TestImportScreenshotCallsVisionOncePerSlice(t *testing.T) {
	vision := &fakeVisionStructurer{}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  vision,
		Matcher: fakeFundMatcher{},
	})
	if _, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image: ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 500)},
	}); err != nil {
		t.Fatal(err)
	}
	if vision.calls != 5 {
		t.Fatalf("expected 5 vision calls for a 100x500 image, got %d", vision.calls)
	}
}

// One unreadable slice must not sink the rest of the import.
func TestImportScreenshotSurvivesSingleSliceFailure(t *testing.T) {
	vision := &fakeVisionStructurer{
		errs: []error{nil, errors.New("rate limited")},
		perCall: [][]domain.ImportedHoldingDraft{
			{{Name: "华夏成长混合", Amount: 500}},
		},
	}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  vision,
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image: ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 500)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Items) != 1 {
		t.Fatalf("expected the readable slice to survive, got %+v", preview.Items)
	}
	joined := strings.Join(preview.Warnings, " ")
	if !strings.Contains(joined, "第 2 段") {
		t.Fatalf("expected a warning naming the failed slice, got %v", preview.Warnings)
	}
}

// ACP is a stdio protocol; it cannot carry an image, so that provider must go
// straight to OCR rather than failing.
func TestImportScreenshotUsesOCRForACPProvider(t *testing.T) {
	vision := &fakeVisionStructurer{}
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:     fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderACP}, ocr: validImportOCRConfig()},
		Vision:     vision,
		OCR:        fakeOCRRecognizer{lines: []string{"华夏成长混合 500"}},
		Structurer: fakeImportStructurer{drafts: []domain.ImportedHoldingDraft{{Name: "华夏成长混合", Amount: 500}}},
		Matcher:    fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image: ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if vision.calls != 0 {
		t.Fatalf("expected no vision calls for ACP, got %d", vision.calls)
	}
	if preview.Engine != domain.ImportEngineOCR {
		t.Fatalf("expected OCR engine, got %q", preview.Engine)
	}
}

func TestImportScreenshotFallsBackToOCRWhenVisionFails(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:     fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}, ocr: validImportOCRConfig()},
		Vision:     &fakeVisionStructurer{errs: []error{errors.New("no vision support")}},
		OCR:        fakeOCRRecognizer{lines: []string{"华夏成长混合 500"}},
		Structurer: fakeImportStructurer{drafts: []domain.ImportedHoldingDraft{{Name: "华夏成长混合", Amount: 500}}},
		Matcher:    fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image: ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if preview.Engine != domain.ImportEngineOCR {
		t.Fatalf("expected OCR engine after fallback, got %q", preview.Engine)
	}
	if len(preview.Items) != 1 {
		t.Fatalf("expected the OCR result, got %+v", preview.Items)
	}
}

func TestImportScreenshotReportsBothFailuresWhenNeitherPathWorks(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision:  &fakeVisionStructurer{errs: []error{errors.New("no vision support")}},
		Matcher: fakeFundMatcher{},
	})
	_, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image: ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)},
	})
	if err == nil {
		t.Fatal("expected an error when neither vision nor OCR can run")
	}
	if !strings.Contains(err.Error(), "OCR") {
		t.Fatalf("error should mention the OCR fallback, got %v", err)
	}
}
```

`fakeOCRConfigSource` / `fakeOCRRecognizer` / `fakeImportStructurer` / `fakeFundMatcher` 都是该文件
`:13-53` 已有的 fake，直接复用，不要新建重复的。只需在文件里补一个小 helper：

```go
func validImportOCRConfig() domain.OCRConfig {
	return domain.OCRConfig{Provider: domain.OCRProviderTencentCloud, SecretID: "sid", SecretKey: "skey", Region: "ap-guangzhou"}
}
```

**既有 5 个测试不需要改动**，原因值得记住：它们都不设 `Vision` 字段，于是 `s.vision == nil`
使 `canUseVision` 为 false，全部照旧走 OCR 路径——既不切片也不解码，所以它们传的假字节
`[]byte("png")` 仍然成立。若运行后发现有测试失败，说明路径选择逻辑写错了，应该改实现而不是改测试。

- [ ] **Step 3: 运行测试确认失败**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/backend && \
export PATH="$HOME/sdk/go1.24.3/bin:$PATH" && \
go test ./internal/application/ -run TestImportScreenshot -count=1
```

Expected: FAIL，`unknown field Vision in struct literal`、`preview.Engine undefined`

- [ ] **Step 4: 加 domain 字段与常量**

修改 `backend/internal/domain/import.go`，在 `PortfolioImportPreview` 定义之前加常量：

```go
// Which recognition path produced a preview.
const (
	ImportEngineVision = "vision"
	ImportEngineOCR    = "tencent_cloud"
)
```

并把 `PortfolioImportPreview` 改为：

```go
type PortfolioImportPreview struct {
	ID          string                   `json:"id"`
	Items       []ImportedHoldingPreview `json:"items"`
	Warnings    []string                 `json:"warnings"`
	Engine      string                   `json:"engine"`
	OCRProvider string                   `json:"ocr_provider"`
	GeneratedAt time.Time                `json:"generated_at"`
}
```

- [ ] **Step 5: 重写 service**

修改 `backend/internal/application/portfolio_import_service.go`。在 `ImportStructurer` 接口后新增：

```go
type VisionStructurer interface {
	StructureImage(ctx context.Context, img ImportImage, config domain.AIConfig) ([]domain.ImportedHoldingDraft, error)
}
```

`PortfolioImportServiceArgs` 与 `PortfolioImportService` 各加一个 `Vision VisionStructurer` / `vision VisionStructurer` 字段，并在 `NewPortfolioImportService` 里赋值 `vision: args.Vision`。

把 `ImportScreenshot` 整个替换为：

```go
func (s PortfolioImportService) ImportScreenshot(ctx context.Context, args ImportPortfolioScreenshotArgs) (domain.PortfolioImportPreview, error) {
	if err := validateImportImage(args.Image); err != nil {
		return domain.PortfolioImportPreview{}, err
	}
	if s.config == nil || s.matcher == nil {
		return domain.PortfolioImportPreview{}, fmt.Errorf("portfolio import service is not configured")
	}
	aiConfig, err := s.config.GetAIConfig(ctx, args.UserID)
	if err != nil {
		return domain.PortfolioImportPreview{}, err
	}

	drafts, engine, warnings, err := s.recognize(ctx, args.Image, aiConfig)
	if err != nil {
		return domain.PortfolioImportPreview{}, err
	}
	merged, mergeWarnings := mergeImportDrafts(drafts)
	warnings = append(warnings, mergeWarnings...)
	return s.buildPreview(ctx, merged, warnings, engine), nil
}

// recognize picks the reading path. Vision reads the layout directly, which is
// why it is preferred; OCR flattens the table into bare text lines and leaves
// the model guessing which amount belongs to which fund.
func (s PortfolioImportService) recognize(ctx context.Context, img ImportImage, aiConfig domain.AIConfig) ([]domain.ImportedHoldingDraft, string, []string, error) {
	warnings := []string{}
	canUseVision := s.vision != nil && aiConfig.NormalizedProvider() == domain.AIProviderOpenAICompatible
	if !canUseVision {
		drafts, err := s.recognizeWithOCR(ctx, img, aiConfig)
		if err != nil {
			return nil, "", nil, err
		}
		return drafts, domain.ImportEngineOCR, warnings, nil
	}

	slices, truncated, err := SliceLongScreenshot(img)
	if err != nil {
		return nil, "", nil, err
	}
	if truncated {
		warnings = append(warnings, fmt.Sprintf("图片太长，只识别了前 %d 段，剩余部分请再传一次", maxImageSlices))
	}

	drafts := []domain.ImportedHoldingDraft{}
	failed := 0
	var lastErr error
	for i, slice := range slices {
		got, err := s.vision.StructureImage(ctx, slice, aiConfig)
		if err != nil {
			failed++
			lastErr = err
			warnings = append(warnings, fmt.Sprintf("第 %d 段识别失败：%v", i+1, err))
			continue
		}
		drafts = append(drafts, got...)
	}
	if failed < len(slices) {
		return drafts, domain.ImportEngineVision, warnings, nil
	}

	ocrDrafts, ocrErr := s.recognizeWithOCR(ctx, img, aiConfig)
	if ocrErr != nil {
		return nil, "", nil, fmt.Errorf("视觉识别失败（%v）；OCR 回退也失败：%w", lastErr, ocrErr)
	}
	return ocrDrafts, domain.ImportEngineOCR, append(warnings, "视觉识别失败，已回退到 OCR"), nil
}

func (s PortfolioImportService) recognizeWithOCR(ctx context.Context, img ImportImage, aiConfig domain.AIConfig) ([]domain.ImportedHoldingDraft, error) {
	if s.ocr == nil || s.structurer == nil {
		return nil, fmt.Errorf("%w：当前 AI 模型无法读图，请配置腾讯云 OCR", domain.ErrInvalidOCRConfig)
	}
	ocrConfig, err := s.config.GetOCRConfig(ctx)
	if err != nil {
		return nil, err
	}
	if err := ocrConfig.Validate(); err != nil {
		return nil, err
	}
	lines, err := s.ocr.Recognize(ctx, RecognizeImageArgs{Image: img, Config: ocrConfig})
	if err != nil {
		return nil, fmt.Errorf("ocr recognize: %w", err)
	}
	drafts, err := s.structurer.Structure(ctx, strings.Join(lines, "\n"), aiConfig)
	if err != nil {
		return nil, fmt.Errorf("structure import text: %w", err)
	}
	return drafts, nil
}

func (s PortfolioImportService) buildPreview(ctx context.Context, drafts []domain.ImportedHoldingDraft, warnings []string, engine string) domain.PortfolioImportPreview {
	preview := domain.PortfolioImportPreview{
		ID:          uuid.NewString(),
		Items:       []domain.ImportedHoldingPreview{},
		Warnings:    append([]string{}, warnings...),
		Engine:      engine,
		OCRProvider: engine,
		GeneratedAt: s.now(),
	}
	nameless := 0
	for _, draft := range drafts {
		name := strings.TrimSpace(draft.Name)
		if name == "" {
			// An amount with no name is what a misread produces when it misses
			// the name column; dropping it in silence made the preview look
			// complete when it wasn't.
			nameless++
			continue
		}
		if draft.Amount <= 0 || math.IsNaN(draft.Amount) || math.IsInf(draft.Amount, 0) {
			preview.Warnings = append(preview.Warnings, fmt.Sprintf("%s 金额无效，已忽略", name))
			continue
		}
		item := domain.ImportedHoldingPreview{
			Name:          name,
			Amount:        draft.Amount,
			YesterdayGain: draft.YesterdayGain,
			HoldingGain:   draft.HoldingGain,
			Candidates:    []domain.FundMatchCandidate{},
			Warnings:      []string{},
		}
		candidates, err := s.matcher.Match(ctx, name)
		if err != nil {
			item.Warnings = append(item.Warnings, fmt.Sprintf("基金代码匹配失败: %v", err))
		} else {
			item.Candidates = candidates
			if len(candidates) > 0 {
				item.RecommendedCode = candidates[0].Code
				item.MatchConfidence = candidates[0].Confidence
			}
		}
		preview.Items = append(preview.Items, item)
	}
	if nameless > 0 {
		preview.Warnings = append(preview.Warnings, fmt.Sprintf("有 %d 行未识别到名称，已忽略", nameless))
	}
	if len(preview.Items) == 0 {
		preview.Warnings = append(preview.Warnings, "未识别到可导入的持仓")
	}
	return preview
}
```

`OCRProvider` 沿用 engine 值以保持旧字段的兼容语义（视觉路径下它会是 `vision`，前端已改为读 `engine`，旧值只为不破坏既有反序列化）。

- [ ] **Step 6: 接线 main.go**

修改 `backend/main.go:88-93`：

```go
	importService := application.NewPortfolioImportService(application.PortfolioImportServiceArgs{
		Config:     settingsService,
		OCR:        ocrinfra.NewTencentRecognizer(),
		Structurer: ai.NewImportStructurer(),
		Vision:     ai.NewVisionImportStructurer(),
		Matcher:    marketdata.NewFundSearcher(10 * time.Second),
	})
```

- [ ] **Step 7: 运行全部后端测试**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/backend && \
export PATH="$HOME/sdk/go1.24.3/bin:$PATH" && \
go build ./... && go test ./... -count=1 2>&1 | grep -v "^ok" | head -20
```

Expected: 无输出（全部包 ok）。若既有导入测试因「OCR 配置校验时机变化」而失败，按 Step 1 的说明更新那些断言 —— 未配 OCR 但配了视觉模型现在是合法状态。

- [ ] **Step 8: 提交**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market && \
git add backend/internal/domain/import.go \
        backend/internal/application/portfolio_import_service.go \
        backend/internal/application/portfolio_import_service_test.go \
        backend/main.go && \
git commit -m "feat(import): prefer vision reading per slice, fall back to OCR"
```

---

### Task 5: 合计校验

**Files:**
- Modify: `backend/internal/domain/import.go`（Preview 增三个字段）
- Modify: `backend/internal/application/portfolio_import_service.go`（args 增 `TotalAmount`，`buildPreview` 增校验）
- Modify: `backend/internal/application/portfolio_import_service_test.go`
- Modify: `backend/internal/interfaces/http/handlers_portfolio_import.go`（读表单字段）
- Modify: `backend/internal/interfaces/http/handlers_portfolio_import_test.go`

**Interfaces:**
- Consumes: Task 4 的 `buildPreview`
- Produces: `ImportPortfolioScreenshotArgs.TotalAmount float64`；Preview 新增 `DeclaredTotal` / `ItemsTotal` / `TotalDiff`；表单字段名 `total_amount`

- [ ] **Step 1: 写失败的测试**

在 `backend/internal/application/portfolio_import_service_test.go` 追加：

```go
func TestImportScreenshotFlagsTotalMismatch(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config: fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision: &fakeVisionStructurer{perCall: [][]domain.ImportedHoldingDraft{{
			{Name: "华夏成长混合", Amount: 500},
			{Name: "中欧医疗创新股票C", Amount: 300},
		}}},
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image:       ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)},
		TotalAmount: 1200,
	})
	if err != nil {
		t.Fatal(err)
	}
	if preview.ItemsTotal != 800 {
		t.Fatalf("expected items total 800, got %v", preview.ItemsTotal)
	}
	if preview.DeclaredTotal != 1200 {
		t.Fatalf("expected declared total 1200, got %v", preview.DeclaredTotal)
	}
	if preview.TotalDiff != -400 {
		t.Fatalf("expected diff -400, got %v", preview.TotalDiff)
	}
	if !strings.Contains(strings.Join(preview.Warnings, " "), "合计") {
		t.Fatalf("expected a total mismatch warning, got %v", preview.Warnings)
	}
}

func TestImportScreenshotAcceptsTotalWithinTolerance(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config: fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision: &fakeVisionStructurer{perCall: [][]domain.ImportedHoldingDraft{{
			{Name: "华夏成长混合", Amount: 800},
		}}},
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image:       ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)},
		TotalAmount: 800.5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(preview.Warnings, " "), "合计") {
		t.Fatalf("rounding-level gaps should not warn, got %v", preview.Warnings)
	}
}

func TestImportScreenshotSkipsTotalCheckWhenNotProvided(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config: fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Vision: &fakeVisionStructurer{perCall: [][]domain.ImportedHoldingDraft{{
			{Name: "华夏成长混合", Amount: 800},
		}}},
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportScreenshot(context.Background(), ImportPortfolioScreenshotArgs{
		Image: ImportImage{ContentType: "image/png", Bytes: testPNGBytes(t, 100, 150)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if preview.DeclaredTotal != 0 || preview.TotalDiff != 0 {
		t.Fatalf("expected no total check, got declared=%v diff=%v", preview.DeclaredTotal, preview.TotalDiff)
	}
	if preview.ItemsTotal != 800 {
		t.Fatalf("items total should still be reported, got %v", preview.ItemsTotal)
	}
}
```

在 `backend/internal/interfaces/http/handlers_portfolio_import_test.go` 追加：

```go
func TestPortfolioImportHandlerRejectsUnparsableTotal(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler := NewPortfolioImportHandler(&fakePortfolioImporter{})
	router.POST("/api/portfolio-imports/screenshot", handler.UploadScreenshot)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("image", "holdings.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("png-bytes"))
	_ = writer.WriteField("total_amount", "一万二")
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/portfolio-imports/screenshot", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for an unparsable total, got %d", rec.Code)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/backend && \
export PATH="$HOME/sdk/go1.24.3/bin:$PATH" && \
go test ./internal/application/ ./internal/interfaces/http/ -run "Total" -count=1
```

Expected: FAIL，`unknown field TotalAmount`、`preview.ItemsTotal undefined`

- [ ] **Step 3: 加 domain 字段**

修改 `backend/internal/domain/import.go` 的 `PortfolioImportPreview`：

```go
type PortfolioImportPreview struct {
	ID            string                   `json:"id"`
	Items         []ImportedHoldingPreview `json:"items"`
	Warnings      []string                 `json:"warnings"`
	Engine        string                   `json:"engine"`
	OCRProvider   string                   `json:"ocr_provider"`
	DeclaredTotal float64                  `json:"declared_total,omitempty"`
	ItemsTotal    float64                  `json:"items_total"`
	TotalDiff     float64                  `json:"total_diff,omitempty"`
	GeneratedAt   time.Time                `json:"generated_at"`
}
```

- [ ] **Step 4: service 增校验**

修改 `backend/internal/application/portfolio_import_service.go`：

`ImportPortfolioScreenshotArgs` 加字段：

```go
type ImportPortfolioScreenshotArgs struct {
	UserID string
	Image  ImportImage
	// TotalAmount is the total the user copied off the Alipay screen. It must
	// come from the user, not from the same image the numbers were read from:
	// a total read by the same model on the same picture fails together with
	// the rows it is meant to check.
	TotalAmount float64
}
```

`ImportScreenshot` 里把 `s.buildPreview(ctx, merged, warnings, engine)` 改为 `s.buildPreview(ctx, merged, warnings, engine, args.TotalAmount)`。

`buildPreview` 签名加 `declaredTotal float64`，并在 `return preview` 之前插入：

```go
	itemsTotal := 0.0
	for _, item := range preview.Items {
		itemsTotal += item.Amount
	}
	preview.ItemsTotal = math.Round(itemsTotal*100) / 100
	if declaredTotal > 0 {
		preview.DeclaredTotal = declaredTotal
		preview.TotalDiff = math.Round((preview.ItemsTotal-declaredTotal)*100) / 100
		tolerance := math.Max(1, declaredTotal*0.005)
		if math.Abs(preview.TotalDiff) > tolerance {
			preview.Warnings = append(preview.Warnings, fmt.Sprintf(
				"识别出的合计 %.2f 与你填写的 %.2f 相差 %.2f，可能有漏读或读错，请逐行核对",
				preview.ItemsTotal, declaredTotal, preview.TotalDiff))
		}
	}
```

- [ ] **Step 5: handler 读表单字段**

修改 `backend/internal/interfaces/http/handlers_portfolio_import.go`，在构造 `ImportPortfolioScreenshotArgs` 之前插入：

```go
	totalAmount := 0.0
	if raw := strings.TrimSpace(c.PostForm("total_amount")); raw != "" {
		parsed, parseErr := strconv.ParseFloat(raw, 64)
		if parseErr != nil || parsed < 0 {
			writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "total_amount must be a non-negative number")
			return
		}
		totalAmount = parsed
	}
```

并把调用改为：

```go
	preview, err := h.importer.ImportScreenshot(c.Request.Context(), application.ImportPortfolioScreenshotArgs{
		UserID:      currentUserID(c),
		Image:       application.ImportImage{Filename: file.Filename, ContentType: contentType, Bytes: bytes},
		TotalAmount: totalAmount,
	})
```

import 块加 `"strconv"`（`"strings"` 已存在）。

- [ ] **Step 6: 运行测试确认通过**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/backend && \
export PATH="$HOME/sdk/go1.24.3/bin:$PATH" && \
go build ./... && go test ./internal/application/ ./internal/interfaces/http/ -count=1
```

Expected: 两个包都 `ok`

- [ ] **Step 7: 提交**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market && \
git add backend/internal/domain/import.go \
        backend/internal/application/portfolio_import_service.go \
        backend/internal/application/portfolio_import_service_test.go \
        backend/internal/interfaces/http/handlers_portfolio_import.go \
        backend/internal/interfaces/http/handlers_portfolio_import_test.go && \
git commit -m "feat(import): check the recognized total against a user-supplied one"
```

---

### Task 6: 粘贴文本补录

**Files:**
- Create: `backend/internal/application/holdings_text.go`
- Test: `backend/internal/application/holdings_text_test.go`
- Modify: `backend/internal/application/portfolio_import_service.go`（新增 `ImportText`；`buildPreview` 里加 6 位代码直通）
- Modify: `backend/internal/interfaces/http/handlers_portfolio_import.go`（新增 `ImportText` handler）
- Modify: `backend/internal/interfaces/http/handlers_portfolio_import_test.go`
- Modify: `backend/internal/interfaces/http/router.go:123` 附近（注册路由）

**Interfaces:**
- Consumes: Task 4/5 的 `buildPreview(ctx, drafts, warnings, engine, declaredTotal)`
- Produces:
  - `func ParseHoldingsText(text string) ([]domain.ImportedHoldingDraft, []string)` — 返回草稿与逐行错误
  - `func (s PortfolioImportService) ImportText(ctx context.Context, args ImportPortfolioTextArgs) (domain.PortfolioImportPreview, error)`
  - `type ImportPortfolioTextArgs struct { UserID string; Text string; TotalAmount float64 }`
  - `domain.ImportEngineText = "text"`
  - 路由 `POST /api/portfolio-imports/text`

- [ ] **Step 1: 写失败的解析测试**

创建 `backend/internal/application/holdings_text_test.go`：

```go
package application

import (
	"strings"
	"testing"
)

func TestParseHoldingsTextAcceptsCommonSeparators(t *testing.T) {
	drafts, problems := ParseHoldingsText("华夏成长混合\t500\n中欧医疗创新股票C,974.05\n易方达蓝筹精选混合   1200")
	if len(problems) != 0 {
		t.Fatalf("expected no problems, got %v", problems)
	}
	if len(drafts) != 3 {
		t.Fatalf("expected 3 drafts, got %+v", drafts)
	}
	if drafts[0].Name != "华夏成长混合" || drafts[0].Amount != 500 {
		t.Fatalf("unexpected first draft: %+v", drafts[0])
	}
	if drafts[1].Amount != 974.05 {
		t.Fatalf("unexpected second amount: %+v", drafts[1])
	}
	if drafts[2].Name != "易方达蓝筹精选混合" || drafts[2].Amount != 1200 {
		t.Fatalf("unexpected third draft: %+v", drafts[2])
	}
}

func TestParseHoldingsTextStripsCurrencyAndThousandSeparators(t *testing.T) {
	drafts, problems := ParseHoldingsText("华夏成长混合 ¥12,345.67")
	if len(problems) != 0 {
		t.Fatalf("expected no problems, got %v", problems)
	}
	if len(drafts) != 1 || drafts[0].Amount != 12345.67 {
		t.Fatalf("unexpected drafts: %+v", drafts)
	}
}

func TestParseHoldingsTextKeepsNamesContainingSpaces(t *testing.T) {
	drafts, _ := ParseHoldingsText("易方达 蓝筹 精选混合 1200")
	if len(drafts) != 1 || drafts[0].Name != "易方达 蓝筹 精选混合" {
		t.Fatalf("unexpected drafts: %+v", drafts)
	}
}

func TestParseHoldingsTextSkipsBlankLines(t *testing.T) {
	drafts, problems := ParseHoldingsText("\n华夏成长混合 500\n\n  \n")
	if len(drafts) != 1 || len(problems) != 0 {
		t.Fatalf("unexpected result: %+v / %v", drafts, problems)
	}
}

// Reporting the line number is what makes a paste fixable; dropping bad lines
// in silence would let a short import look complete.
func TestParseHoldingsTextReportsBadLinesWithLineNumbers(t *testing.T) {
	drafts, problems := ParseHoldingsText("华夏成长混合 500\n没有金额的一行\n中欧医疗 abc")
	if len(drafts) != 1 {
		t.Fatalf("expected 1 usable draft, got %+v", drafts)
	}
	if len(problems) != 2 {
		t.Fatalf("expected 2 problems, got %v", problems)
	}
	if !strings.Contains(problems[0], "第 2 行") {
		t.Fatalf("expected the line number in the message, got %q", problems[0])
	}
	if !strings.Contains(problems[1], "第 3 行") {
		t.Fatalf("expected the line number in the message, got %q", problems[1])
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/backend && \
export PATH="$HOME/sdk/go1.24.3/bin:$PATH" && \
go test ./internal/application/ -run TestParseHoldingsText -count=1
```

Expected: FAIL，`undefined: ParseHoldingsText`

- [ ] **Step 3: 写解析实现**

创建 `backend/internal/application/holdings_text.go`：

```go
package application

import (
	"fmt"
	"strconv"
	"strings"

	"market-backend/internal/domain"
)

// ParseHoldingsText reads pasted "name amount" lines. Two columns do not need
// a language model, and routing them through one would only add a way to be
// wrong. Unparsable lines are reported with their line number rather than
// dropped.
func ParseHoldingsText(text string) ([]domain.ImportedHoldingDraft, []string) {
	drafts := []domain.ImportedHoldingDraft{}
	problems := []string{}
	for i, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.ReplaceAll(rawLine, "\r", ""))
		if line == "" {
			continue
		}
		name, amount, err := parseHoldingLine(line)
		if err != nil {
			problems = append(problems, fmt.Sprintf("第 %d 行无法解析（%s）：%v", i+1, line, err))
			continue
		}
		drafts = append(drafts, domain.ImportedHoldingDraft{Name: name, Amount: amount, RawText: line})
	}
	return drafts, problems
}

func parseHoldingLine(line string) (string, float64, error) {
	normalized := strings.NewReplacer("\t", " ", ",", " ", "，", " ").Replace(line)
	fields := strings.Fields(normalized)
	if len(fields) < 2 {
		return "", 0, fmt.Errorf("需要“名称 金额”两列")
	}

	// A thousands separator turns one number into several fields; glue the
	// trailing numeric fields back together before parsing.
	amountStart := len(fields) - 1
	for amountStart > 1 && isAmountFragment(fields[amountStart-1]) {
		amountStart--
	}
	amountText := strings.Join(fields[amountStart:], "")
	amount, err := parseAmountText(amountText)
	if err != nil {
		return "", 0, err
	}

	name := strings.TrimSpace(strings.Join(fields[:amountStart], " "))
	if name == "" {
		return "", 0, fmt.Errorf("缺少名称")
	}
	return name, amount, nil
}

func isAmountFragment(field string) bool {
	if field == "" {
		return false
	}
	for _, r := range field {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func parseAmountText(value string) (float64, error) {
	cleaned := strings.NewReplacer("¥", "", "￥", "", "元", "", " ", "").Replace(value)
	if cleaned == "" {
		return 0, fmt.Errorf("缺少金额")
	}
	amount, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return 0, fmt.Errorf("金额 %q 不是数字", value)
	}
	if amount <= 0 {
		return 0, fmt.Errorf("金额必须大于 0")
	}
	return amount, nil
}
```

- [ ] **Step 4: 运行解析测试确认通过**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/backend && \
export PATH="$HOME/sdk/go1.24.3/bin:$PATH" && \
go test ./internal/application/ -run TestParseHoldingsText -count=1 -v 2>&1 | tail -15
```

Expected: 5 个测试全 PASS

- [ ] **Step 5: 写 service 层测试**

在 `backend/internal/application/portfolio_import_service_test.go` 追加：

```go
func TestImportTextBuildsPreviewWithoutAI(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportText(context.Background(), ImportPortfolioTextArgs{Text: "华夏成长混合 500"})
	if err != nil {
		t.Fatal(err)
	}
	if preview.Engine != domain.ImportEngineText {
		t.Fatalf("expected text engine, got %q", preview.Engine)
	}
	if len(preview.Items) != 1 || preview.Items[0].Amount != 500 {
		t.Fatalf("unexpected items: %+v", preview.Items)
	}
}

// A six-digit fund code needs no fuzzy matching, and sending it through the
// name matcher would risk swapping it for a similarly named fund.
func TestImportTextUsesSixDigitCodeDirectly(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportText(context.Background(), ImportPortfolioTextArgs{Text: "016067 1503.04"})
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Items) != 1 {
		t.Fatalf("unexpected items: %+v", preview.Items)
	}
	if preview.Items[0].RecommendedCode != "016067" || preview.Items[0].MatchConfidence != 1 {
		t.Fatalf("expected the code used as-is, got %+v", preview.Items[0])
	}
}

func TestImportTextSurfacesBadLines(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{ai: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible}},
		Matcher: fakeFundMatcher{},
	})
	preview, err := svc.ImportText(context.Background(), ImportPortfolioTextArgs{Text: "华夏成长混合 500\n坏行"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(preview.Warnings, " "), "第 2 行") {
		t.Fatalf("expected the bad line reported, got %v", preview.Warnings)
	}
}

func TestImportTextRejectsEmptyInput(t *testing.T) {
	svc := NewPortfolioImportService(PortfolioImportServiceArgs{
		Config:  fakeOCRConfigSource{},
		Matcher: fakeFundMatcher{},
	})
	if _, err := svc.ImportText(context.Background(), ImportPortfolioTextArgs{Text: "   "}); err == nil {
		t.Fatal("expected an error for empty text")
	}
}
```

- [ ] **Step 6: 实现 ImportText 与代码直通**

修改 `backend/internal/domain/import.go`，在 engine 常量组里加一行：

```go
	ImportEngineText   = "text"
```

修改 `backend/internal/application/portfolio_import_service.go`：

顶部 import 加 `"regexp"`。文件内新增：

```go
var pureFundCodePattern = regexp.MustCompile(`^\d{6}$`)

type ImportPortfolioTextArgs struct {
	UserID      string
	Text        string
	TotalAmount float64
}

// ImportText is the manual fallback: recognition will always leave a few rows
// unmatched, and retyping them must not mean re-uploading the screenshot.
func (s PortfolioImportService) ImportText(ctx context.Context, args ImportPortfolioTextArgs) (domain.PortfolioImportPreview, error) {
	if strings.TrimSpace(args.Text) == "" {
		return domain.PortfolioImportPreview{}, fmt.Errorf("%w：请粘贴至少一行持仓", domain.ErrInvalidHolding)
	}
	if s.matcher == nil {
		return domain.PortfolioImportPreview{}, fmt.Errorf("portfolio import service is not configured")
	}
	drafts, problems := ParseHoldingsText(args.Text)
	return s.buildPreview(ctx, drafts, problems, domain.ImportEngineText, args.TotalAmount), nil
}
```

在 `buildPreview` 里，把 `candidates, err := s.matcher.Match(ctx, name)` 那一段替换为：

```go
		candidates, err := s.resolveCandidates(ctx, name)
```

并新增方法：

```go
func (s PortfolioImportService) resolveCandidates(ctx context.Context, name string) ([]domain.FundMatchCandidate, error) {
	if pureFundCodePattern.MatchString(name) {
		return []domain.FundMatchCandidate{{Code: name, Name: name, Source: "input", Confidence: 1}}, nil
	}
	return s.matcher.Match(ctx, name)
}
```

- [ ] **Step 7: 加 handler 与路由**

修改 `backend/internal/interfaces/http/handlers_portfolio_import.go`。`PortfolioImportUseCase` 接口加一个方法：

```go
type PortfolioImportUseCase interface {
	ImportScreenshot(ctx context.Context, args application.ImportPortfolioScreenshotArgs) (domain.PortfolioImportPreview, error)
	ImportText(ctx context.Context, args application.ImportPortfolioTextArgs) (domain.PortfolioImportPreview, error)
}
```

追加 handler：

```go
type importTextRequest struct {
	Text        string  `json:"text"`
	TotalAmount float64 `json:"total_amount"`
}

func (h PortfolioImportHandler) ImportText(c *gin.Context) {
	var req importTextRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if req.TotalAmount < 0 {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "total_amount must be a non-negative number")
		return
	}
	preview, err := h.importer.ImportText(c.Request.Context(), application.ImportPortfolioTextArgs{
		UserID:      currentUserID(c),
		Text:        req.Text,
		TotalAmount: req.TotalAmount,
	})
	if err != nil {
		writePortfolioImportError(c, err)
		return
	}
	c.JSON(http.StatusOK, preview)
}
```

修改 `backend/internal/interfaces/http/router.go`，在第 123 行的截图路由下方加：

```go
		api.POST("/portfolio-imports/text", args.PortfolioImportHandler.ImportText)
```

既有的 `fakePortfolioImporter`（`handlers_portfolio_import_test.go:17`）需补上 `ImportText` 方法才能满足接口：

```go
func (f *fakePortfolioImporter) ImportText(_ context.Context, args application.ImportPortfolioTextArgs) (domain.PortfolioImportPreview, error) {
	f.gotText = args.Text
	return domain.PortfolioImportPreview{ID: "preview-text", Engine: domain.ImportEngineText}, nil
}
```

同时给该 struct 加字段 `gotText string`，并追加路由测试：

```go
func TestPortfolioImportHandlerImportText(t *testing.T) {
	gin.SetMode(gin.TestMode)
	importer := &fakePortfolioImporter{}
	router := gin.New()
	handler := NewPortfolioImportHandler(importer)
	router.POST("/api/portfolio-imports/text", handler.ImportText)

	req := httptest.NewRequest(http.MethodPost, "/api/portfolio-imports/text",
		strings.NewReader(`{"text":"华夏成长混合 500"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if importer.gotText != "华夏成长混合 500" {
		t.Fatalf("unexpected text passed through: %q", importer.gotText)
	}
}
```

测试文件 import 块补 `"strings"`。

- [ ] **Step 8: 运行全部后端测试**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/backend && \
export PATH="$HOME/sdk/go1.24.3/bin:$PATH" && \
go build ./... && go test ./... -count=1 2>&1 | grep -v "^ok" | head -20
```

Expected: 无输出

- [ ] **Step 9: 提交**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market && \
git add backend/internal/application/holdings_text.go \
        backend/internal/application/holdings_text_test.go \
        backend/internal/application/portfolio_import_service.go \
        backend/internal/application/portfolio_import_service_test.go \
        backend/internal/domain/import.go \
        backend/internal/interfaces/http/handlers_portfolio_import.go \
        backend/internal/interfaces/http/handlers_portfolio_import_test.go \
        backend/internal/interfaces/http/router.go && \
git commit -m "feat(import): add a paste-a-list fallback that skips the model"
```

---

### Task 7: 前端 —— 总额、差额提示、粘贴补录

**Files:**
- Modify: `frontend/src/lib/portfolio-import-api.ts`
- Modify: `frontend/src/components/PortfolioScreenshotImport.tsx`
- Modify: `frontend/src/components/PortfolioScreenshotImport.test.tsx`

**Interfaces:**
- Consumes: `POST /api/portfolio-imports/screenshot`（新增可选表单字段 `total_amount`）、`POST /api/portfolio-imports/text`（JSON `{text, total_amount}`）；Preview 新增 `engine` / `items_total` / `declared_total` / `total_diff`
- Produces: `importPortfolioScreenshot(file: File, totalAmount?: number)`、`importPortfolioText(text: string, totalAmount?: number)`

- [ ] **Step 1: 写失败的测试**

修改 `frontend/src/components/PortfolioScreenshotImport.test.tsx`，把顶部的 `vi.mock` 替换为可分别控制两个接口的版本：

```tsx
import { describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { PortfolioScreenshotImport } from './PortfolioScreenshotImport'
import { importPortfolioScreenshot, importPortfolioText } from '@/lib/portfolio-import-api'

vi.mock('@/lib/portfolio-import-api', () => ({
  importPortfolioScreenshot: vi.fn(),
  importPortfolioText: vi.fn(),
}))

const screenshotPreview = {
  id: 'preview-1',
  items: [
    {
      name: '鹏华新能源汽车主题混合C',
      amount: 1503.04,
      recommended_code: '016067',
      match_confidence: 0.93,
      candidates: [],
      warnings: [],
      yesterday_gain: -26.25,
      holding_gain: -169.32,
    },
    {
      name: '中欧医疗创新股票C',
      amount: 974.05,
      recommended_code: '',
      match_confidence: 0,
      candidates: [],
      warnings: ['未匹配到代码'],
    },
  ],
  warnings: [],
  engine: 'vision',
  ocr_provider: 'vision',
  items_total: 2477.09,
}
```

并在 `describe` 内追加（既有的两个测试保留，只需在各自开头补 `vi.mocked(importPortfolioScreenshot).mockResolvedValue(screenshotPreview)`）：

```tsx
  it('sends the declared total with the screenshot', async () => {
    vi.mocked(importPortfolioScreenshot).mockResolvedValue(screenshotPreview)
    const user = userEvent.setup()
    render(<PortfolioScreenshotImport mode="create" onApply={vi.fn()} />)

    await user.type(screen.getByLabelText('持仓总金额'), '2477.09')
    const file = new File(['png'], 'holdings.png', { type: 'image/png' })
    await user.upload(screen.getByLabelText('上传截图'), file)

    expect(importPortfolioScreenshot).toHaveBeenCalledWith(file, 2477.09)
  })

  it('highlights a mismatch between the recognized total and the declared one', async () => {
    vi.mocked(importPortfolioScreenshot).mockResolvedValue({
      ...screenshotPreview,
      declared_total: 3000,
      items_total: 2477.09,
      total_diff: -522.91,
      warnings: ['识别出的合计 2477.09 与你填写的 3000.00 相差 -522.91，可能有漏读或读错，请逐行核对'],
    })
    const user = userEvent.setup()
    render(<PortfolioScreenshotImport mode="create" onApply={vi.fn()} />)

    const file = new File(['png'], 'holdings.png', { type: 'image/png' })
    await user.upload(screen.getByLabelText('上传截图'), file)

    expect(await screen.findByText(/相差/)).toBeInTheDocument()
    expect(screen.getByText(/-522\.91/)).toBeInTheDocument()
  })

  it('appends pasted rows to the existing preview instead of replacing them', async () => {
    vi.mocked(importPortfolioScreenshot).mockResolvedValue(screenshotPreview)
    vi.mocked(importPortfolioText).mockResolvedValue({
      id: 'preview-text',
      items: [{
        name: '华夏成长混合',
        amount: 500,
        recommended_code: '000001',
        match_confidence: 1,
        candidates: [],
        warnings: [],
      }],
      warnings: [],
      engine: 'text',
      ocr_provider: 'text',
      items_total: 500,
    })
    const user = userEvent.setup()
    render(<PortfolioScreenshotImport mode="create" onApply={vi.fn()} />)

    const file = new File(['png'], 'holdings.png', { type: 'image/png' })
    await user.upload(screen.getByLabelText('上传截图'), file)
    await screen.findByLabelText('鹏华新能源汽车主题混合C 代码')

    await user.type(screen.getByLabelText('粘贴补录'), '华夏成长混合 500')
    await user.click(screen.getByRole('button', { name: '解析并追加' }))

    expect(await screen.findByLabelText('华夏成长混合 代码')).toBeInTheDocument()
    expect(screen.getByLabelText('鹏华新能源汽车主题混合C 代码')).toBeInTheDocument()
  })
```

- [ ] **Step 2: 运行测试确认失败**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/frontend && \
export PATH="$HOME/.nvm/versions/node/v20.20.0/bin:$PATH" && \
npx vitest run src/components/PortfolioScreenshotImport.test.tsx
```

Expected: FAIL，`importPortfolioText is not exported`、找不到「持仓总金额」输入

- [ ] **Step 3: 扩展 api 客户端**

修改 `frontend/src/lib/portfolio-import-api.ts`，`PortfolioImportPreview` 类型加字段，并新增文本导入函数：

```ts
export type PortfolioImportPreview = {
  id: string
  items: ImportedHoldingPreview[]
  warnings: string[]
  engine: string
  ocr_provider: string
  items_total?: number
  declared_total?: number
  total_diff?: number
  generated_at?: string
}

export async function importPortfolioScreenshot(file: File, totalAmount?: number): Promise<PortfolioImportPreview> {
  const form = new FormData()
  form.append('image', file)
  if (totalAmount !== undefined) {
    form.append('total_amount', String(totalAmount))
  }
  return (await client.post<PortfolioImportPreview>('/portfolio-imports/screenshot', form, {
    headers: { 'Content-Type': 'multipart/form-data' },
  })).data
}

export async function importPortfolioText(text: string, totalAmount?: number): Promise<PortfolioImportPreview> {
  return (await client.post<PortfolioImportPreview>('/portfolio-imports/text', {
    text,
    total_amount: totalAmount ?? 0,
  })).data
}
```

- [ ] **Step 4: 改组件**

修改 `frontend/src/components/PortfolioScreenshotImport.tsx`：

import 行改为：

```tsx
import { importPortfolioScreenshot, importPortfolioText, type ImportedHoldingPreview, type PortfolioImportPreview } from '@/lib/portfolio-import-api'
```

在 `const [isUploading, setIsUploading] = useState(false)` 之后加状态：

```tsx
  const [totalText, setTotalText] = useState('')
  const [pasteText, setPasteText] = useState('')
  const [isPasting, setIsPasting] = useState(false)
  const [totals, setTotals] = useState<{ items?: number; declared?: number; diff?: number }>({})
  const [engine, setEngine] = useState('')
```

把 `upload` 改为携带总额、并抽出一个共用的结果落地函数：

```tsx
  const applyPreview = (preview: PortfolioImportPreview, mode: 'replace' | 'append') => {
    const incoming = preview.items.map((item) => ({
      ...item,
      code: item.recommended_code ?? '',
      amountText: String(item.amount),
    }))
    setRows((current) => (mode === 'append' ? [...current, ...incoming] : incoming))
    setWarnings(preview.warnings ?? [])
    setEngine(preview.engine ?? '')
    setTotals({ items: preview.items_total, declared: preview.declared_total, diff: preview.total_diff })
  }

  const upload = async (file: File | undefined) => {
    if (!file) return
    setError('')
    setIsUploading(true)
    try {
      const declared = Number(totalText)
      const preview = await importPortfolioScreenshot(
        file,
        totalText.trim() !== '' && Number.isFinite(declared) ? declared : undefined,
      )
      applyPreview(preview, 'replace')
    } catch (err) {
      setError(getApiErrorMessage(err))
    } finally {
      setIsUploading(false)
    }
  }

  const appendPasted = async () => {
    if (pasteText.trim() === '') return
    setError('')
    setIsPasting(true)
    try {
      const preview = await importPortfolioText(pasteText)
      applyPreview(preview, 'append')
      setPasteText('')
    } catch (err) {
      setError(getApiErrorMessage(err))
    } finally {
      setIsPasting(false)
    }
  }
```

注意 `applyPreview` 在 append 模式下会用后一次的 warnings 覆盖前一次 —— 这是刻意的，粘贴补录的问题行提示应当替换掉上一批已处理完的提示。

在标题块下方（`<label>上传截图` 所在的 flex 容器之后）加总额输入与差额显示：

```tsx
      <div className="flex flex-wrap items-center gap-3">
        <label className="text-xs text-muted-foreground" htmlFor="import-total">
          持仓总金额
        </label>
        <Input
          id="import-total"
          aria-label="持仓总金额"
          className="w-40"
          inputMode="decimal"
          placeholder="选填，用于核对"
          value={totalText}
          onChange={(event) => setTotalText(event.target.value)}
        />
        {totals.items !== undefined && (
          <span className="text-xs text-muted-foreground">
            识别合计 {totals.items.toFixed(2)}
            {totals.declared ? ` · 你填写 ${totals.declared.toFixed(2)}` : ''}
            {totals.diff ? <span className="ml-1 font-medium text-destructive">相差 {totals.diff.toFixed(2)}</span> : ''}
          </span>
        )}
        {engine && <span className="text-xs text-muted-foreground">识别方式：{engine === 'vision' ? '视觉模型' : engine === 'text' ? '手工粘贴' : '腾讯云 OCR'}</span>}
      </div>
```

在 `rows.length > 0` 区块内、应用按钮之前加粘贴补录：

```tsx
          <div className="space-y-2 rounded-md border border-dashed border-border p-3">
            <label className="text-xs text-muted-foreground" htmlFor="import-paste">
              没识别出来的，一行一只贴在这里：名称 金额
            </label>
            <textarea
              id="import-paste"
              aria-label="粘贴补录"
              className="min-h-20 w-full rounded-md border border-input bg-transparent p-2 text-sm"
              value={pasteText}
              onChange={(event) => setPasteText(event.target.value)}
            />
            <Button type="button" variant="outline" size="sm" disabled={isPasting} onClick={() => void appendPasted()}>
              解析并追加
            </Button>
          </div>
```

- [ ] **Step 5: 运行前端测试**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/frontend && \
export PATH="$HOME/.nvm/versions/node/v20.20.0/bin:$PATH" && \
npx vitest run src/components/PortfolioScreenshotImport.test.tsx
```

Expected: 全部 PASS（含原有两个测试）

- [ ] **Step 6: 全量校验**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/frontend && \
export PATH="$HOME/.nvm/versions/node/v20.20.0/bin:$PATH" && \
npm run test && npm run lint && npm run build
```

Expected: 三个命令均成功

- [ ] **Step 7: 提交**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market && \
git add frontend/src/lib/portfolio-import-api.ts \
        frontend/src/components/PortfolioScreenshotImport.tsx \
        frontend/src/components/PortfolioScreenshotImport.test.tsx && \
git commit -m "feat(import): show total check and add paste-to-append in the import panel"
```

---

### Task 8: 用真实长图校准切片参数并更新文档

**Files:**
- Modify: `backend/internal/application/image_slice.go`（仅在校准结论要求时调整常量）
- Modify: `docs/superpowers/specs/2026-07-31-alipay-holdings-long-screenshot-import-design.md`（回填校准结论）
- Modify: `README.md`（「OCR 截图导入」小节）

**Interfaces:**
- Consumes: Task 1 的 `SliceLongScreenshot`、Task 7 的完整界面
- Produces: 校准后的 `sliceHeightRatio` / `sliceOverlapRatio` 取值与结论记录

- [ ] **Step 1: 拿真实长图跑一次切片**

向用户要一张真实的支付宝持仓长截图，放到 `/tmp/holdings.png`（**不要提交进仓库**）。写一个临时校准测试 `backend/internal/application/image_slice_calibration_test.go`：

```go
package application

import (
	"bytes"
	"image"
	"os"
	"testing"
)

// Calibration harness: skipped unless a real screenshot is provided.
func TestSliceCalibrationWithRealScreenshot(t *testing.T) {
	data, err := os.ReadFile("/tmp/holdings.png")
	if err != nil {
		t.Skip("no calibration screenshot at /tmp/holdings.png")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	slices, truncated, err := SliceLongScreenshot(ImportImage{ContentType: "image/png", Bytes: data})
	if err != nil {
		t.Fatal(err)
	}
	overlapPx := int(float64(int(float64(cfg.Width)*sliceHeightRatio)) * sliceOverlapRatio)
	t.Logf("source %dx%d → %d slices (truncated=%v), slice height %d, overlap %dpx",
		cfg.Width, cfg.Height, len(slices), truncated,
		int(float64(cfg.Width)*sliceHeightRatio), overlapPx)
	for i, slice := range slices {
		if err := os.WriteFile("/tmp/slice-"+string(rune('a'+i))+".png", slice.Bytes, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
```

运行：

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/backend && \
export PATH="$HOME/sdk/go1.24.3/bin:$PATH" && \
go test ./internal/application/ -run TestSliceCalibration -count=1 -v
```

- [ ] **Step 2: 目视检查切片并判定**

打开 `/tmp/slice-*.png`，逐项检查：

1. 每片的文字是否清晰、行是否完整。
2. **重叠带高度是否至少容纳两整行持仓** —— 这是判据。若某一行在相邻两片里都只有半截，说明重叠不够，把 `sliceOverlapRatio` 调到 0.2 后重跑。
3. 片数是否超过 `maxImageSlices`（触发了截断说明片高偏小，把 `sliceHeightRatio` 调到 1.5 后重跑）。

调整常量后重新运行 Task 1 的测试 —— 注意 `TestSliceLongScreenshotCutsTallImageWithOverlap` 里的期望片数与片高是按 1.2 / 0.15 算的，改常量必须同步更新该测试的期望值（100 宽、500 高、比例 r 与重叠 o 下：片高 = `int(100r)`，步长 = 片高 − `int(片高·o)`）。

- [ ] **Step 3: 删除校准测试，把结论写回 spec**

```bash
rm /Users/ws.qiu/GolandProjects/personal/market/backend/internal/application/image_slice_calibration_test.go
```

在 spec 的「A. 长图切片」小节的「校准」条目下，把初值那句替换为实测结论，格式如：

```markdown
- **校准结论（2026-07-31）**：以 1080×N 的真实截图实测，片高比例 X、重叠比例 Y 时每片文字清晰、
  重叠带可容纳 Z 整行；片数 N 片未触发上限。
```

- [ ] **Step 4: 更新 README**

修改 `README.md` 的「OCR 截图导入」小节，替换为：

```markdown
截图导入：

- 优先用配置的多模态 AI 模型直接读图；长截图会在后端按重叠切片后逐片识别，再合并去重。
- AI provider 为 ACP，或视觉识别失败时，回退到腾讯云 OCR（需在「设置」页填 Secret ID、Secret Key 和 Region，默认 `ap-guangzhou`）。预览会标出本次实际用的是哪条路径。
- 可选填「持仓总金额」：系统会拿识别出的合计与之核对，差额超过阈值时告警。这个数要从 App 上手抄，不能由识别得出——同一张图上识别出的合计会和被它校验的行一起错。
- 预览下方可「粘贴补录」，一行一只 `名称 金额`（也认基金代码），不走 AI，用于补齐没识别到的持仓。
- OCR 密钥与 AI Key 一样保存在后端 SQLite 中，读取时脱敏。
- 上传图片只在请求内处理，不保存原图；截图中的昨日收益和持有收益只用于导入确认，不写入组合持仓。
```

- [ ] **Step 5: 全量验证**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/backend && \
export PATH="$HOME/sdk/go1.24.3/bin:$PATH" && \
go build ./... && go test ./... -count=1 2>&1 | grep -v "^ok" | head -20
```

Expected: 无输出

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/frontend && \
export PATH="$HOME/.nvm/versions/node/v20.20.0/bin:$PATH" && \
npm run test && npm run lint && npm run build
```

Expected: 三个命令均成功

- [ ] **Step 6: 提交**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market && \
git add README.md docs/superpowers/specs/2026-07-31-alipay-holdings-long-screenshot-import-design.md backend/internal/application/ && \
git commit -m "docs(import): record slice calibration and document the new import paths"
```
