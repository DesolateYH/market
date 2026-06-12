# 设计：根据截图导入资产组合

## 背景

现有系统支持创建和编辑组合，组合持仓模型为 `code + amount`。用户希望上传类似理财 App 持仓页的截图，自动导入资产组合。截图通常包含基金名称、金额、昨日收益、持有收益，但不一定包含基金代码。

本设计采用“云 OCR + AI 结构化 + 基金名称匹配 + 用户确认”的流程。第一版不做本地 OCR，只支持国内可访问的云 OCR Provider，默认实现腾讯云 OCR。

## 目标

- 在新建组合和编辑组合页支持上传持仓截图。
- 从截图识别基金名称和金额，并自动按名称匹配基金代码。
- 识别结果先进入确认态，用户可修正代码和金额后再应用到表单。
- 编辑组合时支持追加或覆盖当前持仓。
- 截图中的昨日收益、持有收益只用于预览核对，不写入组合模型。
- OCR 密钥保存在后端 SQLite，读取时脱敏，沿用现有 settings 风格。

## 非目标

- 不保存原始截图。
- 不保存导入历史或导入预览。
- 不扩展组合持仓模型保存收益数据。
- 不实现本地 OCR。
- 第一版不同时实现百度、阿里等其他云 OCR，仅保留 Provider 扩展边界。

## 用户流程

1. 用户进入新建组合或编辑组合页。
2. 点击“上传截图”，选择 `png` 或 `jpeg` 图片。
3. 前端调用 `POST /api/portfolio-imports/screenshot` 上传图片。
4. 后端返回导入预览：识别名称、金额、收益核对字段、推荐代码、候选代码、warnings。
5. 前端展示确认表格，用户可修改代码/金额、删除误识别行。
6. 新建组合时，用户将确认后的行应用到表单。
7. 编辑组合时，用户选择“追加到当前持仓”或“覆盖当前持仓”。
8. 用户点击保存，前端继续复用现有 `createPortfolio` 或 `updatePortfolio`。

## 架构

截图导入是组合管理的辅助应用服务，不直接创建或更新组合。后端只负责生成“可确认的导入预览”，最终持久化仍走现有组合 CRUD。

新增后端模块：

- `domain/import.go`：导入预览、导入条目、基金匹配候选、OCR 配置等领域对象。
- `application/portfolio_import_service.go`：编排 OCR、AI 结构化、基金匹配。
- `infrastructure/ocr/tencent.go`：腾讯云 OCR 适配器。
- `infrastructure/marketdata/fund_searcher.go`：基金名称搜索和候选返回。
- `interfaces/http/handlers_portfolio_import.go`：截图上传接口。

新增前端模块：

- `frontend/src/lib/portfolio-import-api.ts`：上传截图 API。
- `frontend/src/components/PortfolioScreenshotImport.tsx`：上传和确认面板。
- `PortfolioFormPage.tsx` 集成上传入口和应用逻辑。

## 领域模型

```go
type OCRProvider string

const OCRProviderTencentCloud OCRProvider = "tencent_cloud"

type OCRConfig struct {
	Provider  OCRProvider `json:"provider"`
	SecretID  string      `json:"secret_id"`
	SecretKey string      `json:"secret_key"`
	Region    string      `json:"region"`
}

type ImportedHoldingDraft struct {
	Name          string  `json:"name"`
	Amount        float64 `json:"amount"`
	YesterdayGain float64 `json:"yesterday_gain,omitempty"`
	HoldingGain   float64 `json:"holding_gain,omitempty"`
	RawText       string  `json:"raw_text,omitempty"`
}

type FundMatchCandidate struct {
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	Source     string  `json:"source"`
	Confidence float64 `json:"confidence"`
}

type ImportedHoldingPreview struct {
	Name            string               `json:"name"`
	Amount          float64              `json:"amount"`
	YesterdayGain   float64              `json:"yesterday_gain,omitempty"`
	HoldingGain     float64              `json:"holding_gain,omitempty"`
	RecommendedCode string               `json:"recommended_code,omitempty"`
	MatchConfidence float64              `json:"match_confidence,omitempty"`
	Candidates       []FundMatchCandidate `json:"candidates"`
	Warnings         []string             `json:"warnings"`
}

type PortfolioImportPreview struct {
	ID          string                   `json:"id"`
	Items       []ImportedHoldingPreview `json:"items"`
	Warnings    []string                 `json:"warnings"`
	OCRProvider string                   `json:"ocr_provider"`
	GeneratedAt time.Time                `json:"generated_at"`
}
```

接口 response body 中资源 ID 字段使用 `id`，不使用 `import_id`。

## 后端端口

```go
type RecognizeImageArgs struct {
	Image  ImportImage
	Config domain.OCRConfig
}

type OCRRecognizer interface {
	Recognize(ctx context.Context, args RecognizeImageArgs) ([]string, error)
}

type ImportStructurer interface {
	Structure(ctx context.Context, ocrText string, config domain.AIConfig) ([]domain.ImportedHoldingDraft, error)
}

type FundMatcher interface {
	Match(ctx context.Context, name string) ([]domain.FundMatchCandidate, error)
}
```

`ImportImage` 包含文件名、content type、二进制内容。OCR 识别方法用 `RecognizeImageArgs` 封装图片输入和配置，后续如果腾讯云 adapter 需要更多请求参数，也不会把方法参数扩散到 3 个以上。其他小结构体按项目约束避免不必要指针入参。

应用服务：

```go
type ImportPortfolioScreenshotArgs struct {
	Image ImportImage
}

func (s PortfolioImportService) ImportScreenshot(ctx context.Context, args ImportPortfolioScreenshotArgs) (domain.PortfolioImportPreview, error)
```

## API 设计

### Settings 扩展

`GET /api/settings` 增加：

```json
{
  "ocr_config": {
    "provider": "tencent_cloud",
    "secret_id": "",
    "secret_id_set": true,
    "secret_key": "",
    "secret_key_set": true,
    "region": "ap-guangzhou"
  }
}
```

`PUT /api/settings` 支持局部更新：

```json
{
  "ocr_config": {
    "provider": "tencent_cloud",
    "secret_id": "...",
    "secret_key": "...",
    "region": "ap-guangzhou"
  }
}
```

空 secret 表示不修改现有 secret，和 AI Key、SMTP 密码一致。

### 上传截图

`POST /api/portfolio-imports/screenshot`

Request：`multipart/form-data`

- `image`：必填，`image/png` 或 `image/jpeg`。

Response：

```json
{
  "id": "preview-id",
  "items": [
    {
      "name": "鹏华新能源汽车主题混合C",
      "amount": 1503.04,
      "yesterday_gain": -26.25,
      "holding_gain": -169.32,
      "recommended_code": "016067",
      "match_confidence": 0.93,
      "candidates": [
        {
          "code": "016067",
          "name": "鹏华新能源汽车主题混合C",
          "source": "EastMoney",
          "confidence": 0.93
        }
      ],
      "warnings": []
    }
  ],
  "warnings": [],
  "ocr_provider": "tencent_cloud",
  "generated_at": "2026-06-11T10:00:00Z"
}
```

## OCR Provider

第一版实现腾讯云 OCR。配置字段：

- `provider=tencent_cloud`
- `secret_id`
- `secret_key`
- `region`，默认 `ap-guangzhou`

后端 adapter 负责签名、请求、解析文本行。导入服务只依赖 `OCRRecognizer`，后续新增百度或阿里时只新增 adapter 和设置选项，不改变导入流程。

## AI 结构化

OCR 得到的是文本行，不直接相信其结构。后端调用现有 AI Provider，把 OCR 文本整理为 JSON 数组：

```json
[
  {
    "name": "鹏华新能源汽车主题混合C",
    "amount": 1503.04,
    "yesterday_gain": -26.25,
    "holding_gain": -169.32,
    "raw_text": "..."
  }
]
```

校验规则：

- `name` 为空的条目忽略。
- `amount <= 0` 的条目忽略并产生 warning。
- 收益字段允许缺失，且不参与保存。
- AI 返回非 JSON 或字段类型错误时，接口返回 `502 UPSTREAM_ERROR`。

## 基金匹配

`FundMatcher` 根据名称搜索基金候选，第一版使用东方财富可访问的基金搜索接口。

推荐规则：

- 完全匹配或高相似度：填入 `recommended_code`，高置信度。
- 名称包含但存在 A/C 份额差异：填入候选，中置信度，前端显示“需确认”。
- 无候选：不填推荐代码，前端要求手工补齐。

匹配失败不使整个导入失败。单条匹配失败写入该条 `warnings`，全局服务不可用时写入 preview `warnings`。

## 前端设计

`PortfolioFormPage` 在持仓区域增加“上传截图”按钮。上传成功后展示确认面板：

- 识别名称
- 金额，可编辑
- 推荐代码，可编辑
- 匹配状态/置信度
- 昨日收益、持有收益，仅用于核对
- 删除行

应用规则：

- 只有 `code` 非空且 `amount > 0` 的行可以应用到表单。
- 新建组合默认应用为覆盖当前表单持仓。
- 编辑组合提供两个明确动作：
  - `追加到当前持仓`：相同代码金额相加，不同代码新增。
  - `覆盖当前持仓`：用确认表格里的有效行替换当前表单持仓。
- 应用到表单后，保存仍走现有组合 CRUD。

## 错误处理

- 未配置 OCR：`400 VALIDATION_ERROR`。
- 图片缺失、类型不支持、大小超过 8MB：`400 VALIDATION_ERROR`。
- OCR 服务调用失败：`502 UPSTREAM_ERROR`。
- AI 结构化失败：`502 UPSTREAM_ERROR`。
- OCR 成功但无可导入条目：`200 OK`，`items=[]`，`warnings` 描述原因。
- 基金匹配失败：`200 OK`，条目或全局 warnings 提示，用户可手工补代码。

## 安全与隐私

- 只接受 `image/png` 和 `image/jpeg`。
- 单图最大 8MB。
- 不把原图保存到磁盘。
- OCR 原始文本只在请求内处理，不入库。
- OCR 密钥只保存在后端 SQLite，读取时脱敏。
- README 保持现有数据库包含明文凭据的风险提示，并补充 OCR 密钥说明。

## 测试

后端：

- `SettingsService` OCR 配置读取、更新、secret 脱敏。
- 上传接口校验图片缺失、类型、大小。
- 使用 fake OCR、fake AI、fake fund matcher 验证 preview 映射。
- OCR 未配置返回 400。
- OCR 成功但无条目返回空 preview 和 warning。
- 基金匹配失败不阻断导入。

前端：

- 设置页 OCR 配置字段显示、脱敏 placeholder、保存 payload。
- 上传成功后渲染确认表。
- 无候选时允许手工输入代码。
- 删除行、编辑代码/金额。
- 新建页覆盖应用。
- 编辑页追加时相同代码金额相加。
- 编辑页覆盖时替换当前持仓。

回归：

- 现有组合创建、编辑、列表、详情测试保持通过。
- 现有 settings 测试保持通过。

## 实施顺序

1. 增加领域模型和 settings OCR 配置。
2. 增加腾讯云 OCR adapter 和 fake 测试。
3. 增加 AI 结构化服务和 prompt。
4. 增加基金搜索 matcher。
5. 增加导入应用服务和 HTTP 上传接口。
6. 增加前端 API、设置页 OCR 配置。
7. 在组合表单集成上传确认面板和追加/覆盖逻辑。
8. 更新 README。
9. 跑后端和前端测试、lint/build。
