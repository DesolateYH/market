# 分析阶段性进度展示（SSE）设计

日期：2026-06-11
状态：已批准（方案 A：SSE 流式进度）

## 问题

点击"开始分析"后，前端只显示一个 spinner（"正在获取行情并生成分析..."），整个分析是单个同步 HTTP 请求，包含三个串行阶段：

1. 逐个获取持仓行情（`MarketDataProvider.Quote`）
2. 收集资讯源（`SourceCollector.Collect`）
3. AI 生成报告（`AIAnalyzer.AnalyzePortfolio`，最耗时）

用户长时间看不到任何进展。受影响的两条路径：

- 快速分析：`POST /api/portfolio/analyze`（QuickAnalyzePage）
- 组合分析：`POST /api/portfolios/:id/analyze`（PortfolioAnalyzePage，同样同步阻塞到完成才返回 run_id）

## 方案概览

后端在分析服务中加入进度回调，新增 SSE 流式端点逐阶段推送事件；前端用 fetch 流式读取，把 spinner 替换为阶段清单（已完成 / 进行中 / 等待中）。

## 后端设计

### 1. 进度事件（domain）

```go
// domain/portfolio.go（或新文件 progress.go）
type AnalysisStage string

const (
    StageQuotes  AnalysisStage = "quotes"
    StageSources AnalysisStage = "sources"
    StageAI      AnalysisStage = "ai"
)

type AnalysisProgress struct {
    Stage   AnalysisStage `json:"stage"`
    Message string        `json:"message"`
    Current int           `json:"current,omitempty"` // 行情阶段：当前第几个持仓
    Total   int           `json:"total,omitempty"`
}
```

### 2. 服务层回调

`AnalyzePortfolioCommand` 增加非序列化字段：

```go
type AnalyzePortfolioCommand struct {
    Holdings     []domain.Holding    `json:"holdings"`
    AIConfig     domain.AIConfig     `json:"ai_config"`
    SourceConfig domain.SourceConfig `json:"source_config"`
    OnProgress   func(domain.AnalysisProgress) `json:"-"` // 可选，nil 则不推送
}
```

`PortfolioService.AnalyzePortfolio` 在以下时点调用回调（nil-safe）：

- 行情循环每个持仓开始前：`{stage:"quotes", current:i+1, total:n}`
- 资讯收集开始前：`{stage:"sources"}`
- AI 调用开始前：`{stage:"ai"}`

回调在同一 goroutine 内同步调用，无并发问题。

### 3. SSE 端点

新增两个流式路由（保留原 JSON 端点不变，向后兼容）：

- `POST /api/portfolio/analyze/stream` — 请求体与 `/portfolio/analyze` 相同
- `POST /api/portfolios/:id/analyze/stream` — 无请求体

响应 `Content-Type: text/event-stream`，事件格式：

```
event: progress
data: {"stage":"quotes","message":"获取行情 2/5","current":2,"total":5}

event: result
data: {<PortfolioAnalysis 完整 JSON>}        ← 快速分析
data: {"run_id":"..."}                       ← 组合分析

event: error
data: {"code":"...","message":"..."}
```

实现要点：

- 回调里直接 `c.Writer` 写事件并 `Flush()`（同 goroutine，无需 channel）。
- 设置 `Cache-Control: no-cache`、`X-Accel-Buffering: no` 防止代理缓冲。
- 进入流式响应后发生错误时，用 `event: error` 推送（HTTP 状态已无法更改）。

### 4. Orchestrator 透传

`RunAndPersist` 加可选变参 `onProgress ...func(domain.AnalysisProgress)`，透传到 `AnalyzePortfolioCommand.OnProgress`。现有调用方（scheduler 等）不受影响。`AnalysisUseCase` 接口同步更新签名。

## 前端设计

### 1. 类型（types.ts）

```ts
export type AnalysisStage = 'quotes' | 'sources' | 'ai'
export type AnalysisProgress = {
  stage: AnalysisStage
  message: string
  current?: number
  total?: number
}
```

### 2. 流式 API 客户端（lib/api.ts）

axios 不支持浏览器流式响应，新增基于 fetch 的：

```ts
analyzePortfolioStream(request, onProgress): Promise<PortfolioAnalysis>
analyzePortfolioByIdStream(id, onProgress): Promise<{ run_id: string }>
```

内部共用一个 SSE 解析函数（按 `\n\n` 分帧，解析 `event:` / `data:` 行）。`error` 事件 → reject；流意外结束且无 result → reject。

### 3. UI：阶段清单

`ReportPanel` 增加可选 `progress?: AnalysisProgress | null` prop。`isAnalyzing` 时显示三行阶段清单替代单一 spinner：

```
✓ 获取行情 (5/5)      ← 已完成：绿色对勾
⟳ 收集资讯            ← 进行中：旋转图标
○ AI 生成报告         ← 等待中：灰色
```

阶段顺序固定为 quotes → sources → ai；当前 stage 之前的标记为完成。progress 为 null（尚未收到首个事件）时显示现有的通用 spinner 文案。

- QuickAnalyzePage：改用 `analyzePortfolioStream`，progress 存入 state 传给 ReportPanel。
- PortfolioAnalyzePage：改用 `analyzePortfolioByIdStream`，分析期间渲染 `<ReportPanel report="" isAnalyzing progress={...} />` 复用同一阶段清单，完成后维持现有 run 结果展示逻辑。

## 错误处理

- 行情单个失败不中断（现状保持），warning 照常进结果。
- AI 阶段失败：SSE `error` 事件，前端 toast + 错误文案（与现有 getApiErrorMessage 路径一致）。
- 网络中断/流提前结束：前端 reject，提示"分析连接中断，请重试"。
- 旧 JSON 端点保留，作为兼容与测试基线。

## 测试

- 后端 service 测试：断言 OnProgress 回调的阶段顺序与 current/total。
- 后端 handler 测试：httptest 解析 SSE 响应，断言 progress 事件序列 + 最终 result/error 事件。
- 前端：SSE 解析函数单测；ReportPanel 阶段渲染测试（pending/active/done 三态）。

## 不做的事（YAGNI）

- 不做 AI 报告 token 级流式输出（只做阶段级进度）。
- 不持久化进度到 DB（组合分析的 run 记录不加 stage 字段）。
- 不删除旧同步端点。
