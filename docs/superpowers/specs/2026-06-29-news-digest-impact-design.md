# 财经资讯 AI 解读与行业影响分析 — 设计文档

**日期**：2026-06-29
**状态**：已通过 brainstorming 评审，待写实现计划

## 目标

在现有"财经资讯"（global news feed）基础上，按每日固定时段自动生成一份 AI 解读：
总结当前时段获取到的新闻文章，并输出预期对各行业产生的正面/负面/中性影响。
解读为**全局共享**，所有用户看到同一份。

## 关键决策（来自评审）

| 维度 | 决策 |
|------|------|
| 生成时机 | 每日固定时段（默认 3 次：CN 时间 08:30 盘前、12:30 午间、15:30 盘后），cron 可配 |
| 范围 | 全局共享，使用新增的"全局 digest AI 配置"（管理员密钥） |
| 输出结构 | 总体摘要用 markdown + 行业影响为结构化列表 |
| 行业取值 | AI 自由识别（不绑定现有行业基金分类） |
| 架构 | 方案 A：独立的 digest 服务 + 独立表 + 独立 cron，与 20 分钟抓取循环解耦 |

## 现有架构上下文（探查结论）

- 新闻抓取是**全局后台 goroutine**，每 20 分钟一次（`backend/main.go:293-319`），调用 `NewsService.RefreshAll`，缓存进 `news_item` 表。
- AI 调用接口：`ai.ProviderAnalyzer.GenerateText(ctx, systemPrompt, userPrompt, config)`，经 `AnalyzerDispatcher` 按 provider 路由到 OpenAI / ACP（`backend/internal/infrastructure/ai/dispatcher.go`）。
- AI 配置目前**仅 per-user**（`user_ai_config` 表，`SettingsService.GetAIConfig(ctx, userID)`）；SMTP / OCR / 数据源是**全局**配置（`settings` 表，经 `s.repo`）。
- 现有 AI 产物（行业基金 run）的存储模式：run 表 + markdown `report` 字段 + 结构化子表（`012_industry_recommendations.sql`）。
- 调度器 `scheduler.Manager` 封装 robfig/cron，提供 `Schedule(jobID, cronExpr, fn)`。
- 前端财经资讯页：`frontend/src/pages/NewsPage.tsx`，API 客户端 `frontend/src/lib/news-api.ts`。

## 设计

### 1. 数据模型 — `backend/internal/domain/news_digest.go`

```go
type DigestSentiment string // "positive" | "negative" | "neutral"

type IndustryImpact struct {
    Industry  string          // AI 自由命名，如 "半导体"
    Sentiment DigestSentiment // 正/负/中性
    Impact    string          // 影响理由（1-2 句）
    Articles  []string        // 关联文章标题（可点回原文）
}

type NewsDigest struct {
    ID           string
    WindowFrom   int64            // 本次解读覆盖的新闻时间窗起点
    WindowTo     int64            // 终点
    ArticleCount int              // 喂给模型的文章数
    Summary      string           // 总体摘要（markdown）
    Industries   []IndustryImpact // 结构化行业影响
    Model        string           // 实际使用的模型，便于排查
    Status       string           // "completed" | "failed"
    Warnings     []string
    CreatedAt    time.Time
    ErrorMessage string
}
```

### 2. 存储 — 新迁移 `014_news_digest.sql`

单表，行业影响存为 JSON 列（整条读出、不按行业查询，不拆子表）：

```sql
CREATE TABLE news_digest (
    id              TEXT PRIMARY KEY,
    window_from     INTEGER NOT NULL,
    window_to       INTEGER NOT NULL,
    article_count   INTEGER NOT NULL,
    summary_md      TEXT NOT NULL DEFAULT '',
    industries_json TEXT NOT NULL DEFAULT '[]',
    model           TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL,
    warnings_json   TEXT NOT NULL DEFAULT '[]',
    error_message   TEXT NOT NULL DEFAULT '',
    created_at      INTEGER NOT NULL
);
CREATE INDEX idx_news_digest_created ON news_digest(created_at DESC);
```

保留策略：定期 `Prune` 旧 digest（保留最近 ~30 条），复用现有裁剪思路。

仓储 `NewsDigestRepository`：`Insert(digest)`、`Latest()`、`ListRecent(limit)`、`Prune(keepN)`。

### 3. 生成服务 — `backend/internal/application/news_digest_service.go`

`NewsDigestService` 依赖：news repo（读窗口内新闻）、digest repo（落库）、ai dispatcher、settings（全局 digest AI 配置）。

`Generate(ctx)` 流程：

1. 读取全局 digest AI 配置；未配置 → 记 warning 并跳过，**不返回错误**（避免定时任务噪音）。
2. 计算新闻窗口：上次 digest 的 `window_to` → now；首次或间隔过大回退到"最近 24h / 最多 N 条"。窗口内无新文章 → 跳过。
3. 拼 prompt（system：金融分析师，**严格输出 JSON** `{summary, industries:[{industry,sentiment,impact,articles}]}`），调 `analyzer.GenerateText(...)`。
4. 解析 JSON；解析失败 → 存 `status=failed`，原始文本进 `warnings`，不 panic。
5. 落库一条 `news_digest`（`status=completed`）。

`Latest(ctx)` / `ListRecent(ctx, limit)`：供前端读取。

### 4. 调度 — `backend/main.go`

用现有 `scheduler.Manager` 注册一个 digest job，**不改动** 20 分钟抓取 ticker。
默认 cron 3 个时段（CN 时间）：`30 8 * * *`、`30 12 * * *`、`30 15 * * *`（具体表达式按服务器时区校准）。
digest 只读已缓存新闻，与抓取天然解耦。

### 5. 全局 digest AI 配置 — `SettingsService`

- 新增 `settingKeyDigestAIConfig = "digest_ai_config"`，复用 `domain.AIConfig`。
- 新增 `GetDigestAIConfig` / `UpdateDigestAIConfig`，及脱敏 view（`api_key` 读时返回空 + `api_key_set` 布尔，沿用 OCR/SMTP 模式）。
- 纳入 `SettingsView`。
- 校验复用 `AIConfig.Validate()`。

### 6. HTTP 接口 — 扩展 `handlers_news.go`

- `GET /news/digest` → 最新一条解读。
- `GET /news/digests?limit=` → 历史列表（"往期解读"下拉用）。
- `POST /news/digest/refresh` → 管理员手动立即生成（联调用，admin-only，对齐现有 `POST /news/refresh`）。
- settings 走现有 settings handler，扩 `digest_ai_config` 字段。

### 7. 前端 — `NewsPage.tsx` + `news-api.ts`

- `news-api.ts` 加 `getNewsDigest()` / `listNewsDigests()` 及类型。
- 财经资讯页**顶部**"资讯解读"面板：
  - 顶部：markdown 渲染总体摘要 + "更新于 HH:MM · 基于 N 篇" 元信息。
  - 下方：行业影响卡片，按情绪配色（正面绿 / 负面红 / 中性灰），显示行业名、影响理由、可展开的关联文章链接。
  - 可选："往期解读"下拉切换历史 digest。
  - 空状态："暂无解读，等待下次定时生成"。
- 设置页加"资讯解读 AI 配置"卡片（provider / base_url / api_key / model）。

### 8. 测试

- `news_digest_service`：fake AI（固定 JSON）+ 内存 repo，测生成、窗口计算、JSON 解析容错（非法 JSON → `failed` 而非 panic）。
- `NewsDigestRepository`：增 / 查最新 / 列表 / Prune。
- `SettingsService`：digest AI 配置的读写与脱敏。
- 前端：digest 面板组件测试（有数据 / 空状态 / 情绪配色），沿用现有 `*.test.tsx` 模式。

## 部署注意

digest AI 配置走管理员密钥。若用境外 provider（OpenAI 等），后端需走代理；若用国内 OpenAI 兼容接口，需把其域名加入 compose 的 `NO_PROXY`（与腾讯云 OCR 同类坑）。

## 不做（YAGNI）

- 不做 per-user 个性化解读。
- 行业不绑定现有行业基金分类、不做跳转联动（后续可加）。
- 不做行业影响的历史趋势聚合。
