# 财经资讯 AI 解读与行业影响分析 — 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在财经资讯功能上，按每日固定时段自动生成一份全局 AI 解读：总结当前时段获取到的新闻，并输出对各行业的正面/负面/中性影响。

**Architecture:** 方案 A——独立的 `NewsDigestService` 跑在自己的 cron 上（与 20 分钟抓取循环解耦），读已缓存的新闻，用新增的"全局 digest AI 配置"（管理员密钥）调用现有 AI dispatcher，结果存到专用 `news_digest` 表，前端在资讯页顶部展示解读面板。

**Tech Stack:** Go (gin, sqlx, robfig/cron, go-openai), SQLite 迁移（embed FS 自动按文件名顺序应用），React + TypeScript（react-query, react-markdown, remark-gfm, zod, react-hook-form）。

**关键命名约定（跨任务保持一致）:**
- 域类型：`domain.NewsDigest`、`domain.IndustryImpact`、`domain.DigestSentiment`、`domain.NewsDigestDraft`
- 情绪常量：`SentimentPositive="positive"`、`SentimentNegative="negative"`、`SentimentNeutral="neutral"`
- 状态常量：`DigestStatusCompleted="completed"`、`DigestStatusFailed="failed"`
- 仓储：`repository.NewsDigestRepository`，方法 `Insert / Latest / ListRecent / Prune`
- AI：`ai.NewsDigestStructurer`，方法 `Summarize(ctx, items, config) (domain.NewsDigestDraft, error)`
- 服务：`application.NewsDigestService`，方法 `Generate / Latest / ListRecent`
- 设置 key：`settingKeyDigestAIConfig = "digest_ai_config"`
- cron 常量：`digestCronExpr = "30 8,12,15 * * *"`（服务器本地时区＝CST，盘前/午间/盘后）

---

## Task 1: 域模型 — NewsDigest / IndustryImpact / 情绪归一化

**Files:**
- Create: `backend/internal/domain/news_digest.go`
- Test: `backend/internal/domain/news_digest_test.go`

- [ ] **Step 1: 写失败测试**

`backend/internal/domain/news_digest_test.go`:

```go
package domain

import "testing"

func TestNormalizeSentiment(t *testing.T) {
	cases := map[string]DigestSentiment{
		"positive": SentimentPositive,
		"利好":       SentimentPositive,
		"negative": SentimentNegative,
		"利空":       SentimentNegative,
		"neutral":  SentimentNeutral,
		"":         SentimentNeutral,
		"garbage":  SentimentNeutral,
	}
	for in, want := range cases {
		if got := NormalizeSentiment(in); got != want {
			t.Errorf("NormalizeSentiment(%q) = %q, want %q", in, got, want)
		}
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `cd backend && go test ./internal/domain/ -run TestNormalizeSentiment -v`
Expected: 编译失败（`undefined: NormalizeSentiment` 等）。

- [ ] **Step 3: 写最小实现**

`backend/internal/domain/news_digest.go`:

```go
package domain

import (
	"strings"
	"time"
)

// DigestSentiment 表示某行业受新闻影响的方向。
type DigestSentiment string

const (
	SentimentPositive DigestSentiment = "positive"
	SentimentNegative DigestSentiment = "negative"
	SentimentNeutral  DigestSentiment = "neutral"
)

const (
	DigestStatusCompleted = "completed"
	DigestStatusFailed    = "failed"
)

// NormalizeSentiment 把模型返回的中英文情绪词归一到三种枚举之一，
// 无法识别时回退到中性，避免脏数据进入存储。
func NormalizeSentiment(raw string) DigestSentiment {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "positive", "利好", "正面", "积极":
		return SentimentPositive
	case "negative", "利空", "负面", "消极":
		return SentimentNegative
	default:
		return SentimentNeutral
	}
}

// IndustryImpact 是一条结构化的行业影响判断。
type IndustryImpact struct {
	Industry  string          `json:"industry"`
	Sentiment DigestSentiment `json:"sentiment"`
	Impact    string          `json:"impact"`
	Articles  []string        `json:"articles"`
}

// NewsDigestDraft 是 AI 解析出的原始解读（落库前）。
type NewsDigestDraft struct {
	Summary    string           `json:"summary"`
	Industries []IndustryImpact `json:"industries"`
	Warnings   []string         `json:"warnings"`
}

// NewsDigest 是一份持久化的全局资讯解读。
type NewsDigest struct {
	ID           string           `json:"id"`
	WindowFrom   int64            `json:"window_from"`
	WindowTo     int64            `json:"window_to"`
	ArticleCount int              `json:"article_count"`
	Summary      string           `json:"summary"`
	Industries   []IndustryImpact `json:"industries"`
	Model        string           `json:"model"`
	Status       string           `json:"status"`
	Warnings     []string         `json:"warnings"`
	CreatedAt    time.Time        `json:"created_at"`
	ErrorMessage string           `json:"error_message,omitempty"`
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `cd backend && go test ./internal/domain/ -run TestNormalizeSentiment -v`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
cd backend && go build ./... && cd ..
git add backend/internal/domain/news_digest.go backend/internal/domain/news_digest_test.go
git commit -m "feat(news-digest): domain model + sentiment normalization"
```

---

## Task 2: 数据库迁移 — news_digest 表

**Files:**
- Create: `backend/internal/infrastructure/db/migrations/014_news_digest.sql`

迁移由 `db/migrator.go` 的 `//go:embed migrations/*.sql` 按文件名顺序自动应用，无需注册代码。现有 `migrator_test.go` 会校验所有迁移可应用。

- [ ] **Step 1: 写迁移文件**

`backend/internal/infrastructure/db/migrations/014_news_digest.sql`:

```sql
CREATE TABLE IF NOT EXISTS news_digest (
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
CREATE INDEX IF NOT EXISTS idx_news_digest_created ON news_digest(created_at DESC);
```

- [ ] **Step 2: 运行迁移测试确认通过**

Run: `cd backend && go test ./internal/infrastructure/db/ -v`
Expected: PASS（所有迁移按序应用成功）。

- [ ] **Step 3: 提交**

```bash
git add backend/internal/infrastructure/db/migrations/014_news_digest.sql
git commit -m "feat(news-digest): add news_digest migration"
```

---

## Task 3: 仓储 — NewsDigestRepository

**Files:**
- Create: `backend/internal/infrastructure/repository/news_digest_repo.go`
- Test: `backend/internal/infrastructure/repository/news_digest_repo_test.go`

参考 `news_repo.go` 与现有 repo 测试如何打开内存 sqlite + 跑迁移（见 `news_repo_test.go` 或其它 `*_repo_test.go` 的 `setupTestDB` 风格——复用同一 helper）。

- [ ] **Step 1: 写失败测试**

`backend/internal/infrastructure/repository/news_digest_repo_test.go`:

```go
package repository

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

func TestNewsDigestRepository_InsertLatestList(t *testing.T) {
	db := newTestDB(t) // 复用本包现有的内存 sqlite + migrate helper
	repo := NewNewsDigestRepository(db)
	ctx := context.Background()

	// 空表时 Latest 返回 found=false
	if _, found, err := repo.Latest(ctx); err != nil || found {
		t.Fatalf("empty Latest: found=%v err=%v", found, err)
	}

	d1 := domain.NewsDigest{
		ID: "d1", WindowFrom: 100, WindowTo: 200, ArticleCount: 3,
		Summary: "摘要1", Status: domain.DigestStatusCompleted,
		Industries: []domain.IndustryImpact{{
			Industry: "半导体", Sentiment: domain.SentimentPositive,
			Impact: "国产替代加速", Articles: []string{"某利好新闻"},
		}},
		Warnings: []string{}, CreatedAt: time.Unix(1000, 0),
	}
	d2 := d1
	d2.ID = "d2"
	d2.Summary = "摘要2"
	d2.CreatedAt = time.Unix(2000, 0)

	if err := repo.Insert(ctx, d1); err != nil {
		t.Fatalf("insert d1: %v", err)
	}
	if err := repo.Insert(ctx, d2); err != nil {
		t.Fatalf("insert d2: %v", err)
	}

	got, found, err := repo.Latest(ctx)
	if err != nil || !found {
		t.Fatalf("Latest: found=%v err=%v", found, err)
	}
	if got.ID != "d2" {
		t.Errorf("Latest ID = %q, want d2", got.ID)
	}
	if len(got.Industries) != 1 || got.Industries[0].Industry != "半导体" {
		t.Errorf("industries round-trip failed: %+v", got.Industries)
	}

	list, err := repo.ListRecent(ctx, 10)
	if err != nil {
		t.Fatalf("ListRecent: %v", err)
	}
	if len(list) != 2 || list[0].ID != "d2" {
		t.Errorf("ListRecent order wrong: %+v", list)
	}
}

func TestNewsDigestRepository_Prune(t *testing.T) {
	db := newTestDB(t)
	repo := NewNewsDigestRepository(db)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		d := domain.NewsDigest{
			ID: string(rune('a' + i)), Status: domain.DigestStatusCompleted,
			Warnings: []string{}, Industries: []domain.IndustryImpact{},
			CreatedAt: time.Unix(int64(1000+i), 0),
		}
		if err := repo.Insert(ctx, d); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	removed, err := repo.Prune(ctx, 2) // 仅保留最近 2 条
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if removed != 3 {
		t.Errorf("Prune removed = %d, want 3", removed)
	}
	list, _ := repo.ListRecent(ctx, 10)
	if len(list) != 2 {
		t.Errorf("after prune len = %d, want 2", len(list))
	}
}
```

> 注：若本包内 helper 名不是 `newTestDB`，改用现有同等 helper（打开 `:memory:` 并跑 `db.Migrate`）。先 `grep -rn "func newTestDB\|func setupTestDB\|sqlx.Connect" internal/infrastructure/repository/*_test.go` 确认实际名字再写。

- [ ] **Step 2: 运行测试确认失败**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run TestNewsDigestRepository -v`
Expected: 编译失败（`undefined: NewNewsDigestRepository`）。

- [ ] **Step 3: 写实现**

`backend/internal/infrastructure/repository/news_digest_repo.go`:

```go
package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

// NewsDigestRepository 持久化全局资讯解读。无 per-user 维度。
type NewsDigestRepository struct {
	db *sqlx.DB
}

func NewNewsDigestRepository(conn *sqlx.DB) *NewsDigestRepository {
	return &NewsDigestRepository{db: conn}
}

func (r *NewsDigestRepository) Insert(ctx context.Context, d domain.NewsDigest) error {
	industries, err := json.Marshal(d.Industries)
	if err != nil {
		return fmt.Errorf("news digest insert: marshal industries: %w", err)
	}
	warnings, err := json.Marshal(d.Warnings)
	if err != nil {
		return fmt.Errorf("news digest insert: marshal warnings: %w", err)
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO news_digest
		  (id, window_from, window_to, article_count, summary_md, industries_json,
		   model, status, warnings_json, error_message, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.ID, d.WindowFrom, d.WindowTo, d.ArticleCount, d.Summary, string(industries),
		d.Model, d.Status, string(warnings), d.ErrorMessage, d.CreatedAt.Unix(),
	)
	if err != nil {
		return fmt.Errorf("news digest insert: %w", err)
	}
	return nil
}

func (r *NewsDigestRepository) Latest(ctx context.Context) (domain.NewsDigest, bool, error) {
	var row newsDigestRow
	err := r.db.GetContext(ctx, &row,
		`SELECT id, window_from, window_to, article_count, summary_md, industries_json,
		        model, status, warnings_json, error_message, created_at
		 FROM news_digest ORDER BY created_at DESC LIMIT 1`)
	if err == sql.ErrNoRows {
		return domain.NewsDigest{}, false, nil
	}
	if err != nil {
		return domain.NewsDigest{}, false, fmt.Errorf("news digest latest: %w", err)
	}
	d, err := row.toDomain()
	return d, true, err
}

func (r *NewsDigestRepository) ListRecent(ctx context.Context, limit int) ([]domain.NewsDigest, error) {
	if limit <= 0 {
		limit = 20
	}
	var rows []newsDigestRow
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT id, window_from, window_to, article_count, summary_md, industries_json,
		        model, status, warnings_json, error_message, created_at
		 FROM news_digest ORDER BY created_at DESC LIMIT ?`, limit); err != nil {
		return nil, fmt.Errorf("news digest list: %w", err)
	}
	out := make([]domain.NewsDigest, 0, len(rows))
	for _, row := range rows {
		d, err := row.toDomain()
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// Prune 仅保留最近 keep 条，删除更旧的。返回删除行数。
func (r *NewsDigestRepository) Prune(ctx context.Context, keep int) (int64, error) {
	if keep < 0 {
		keep = 0
	}
	res, err := r.db.ExecContext(ctx, `
		DELETE FROM news_digest
		WHERE id NOT IN (
		  SELECT id FROM news_digest ORDER BY created_at DESC LIMIT ?
		)`, keep)
	if err != nil {
		return 0, fmt.Errorf("news digest prune: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

type newsDigestRow struct {
	ID            string `db:"id"`
	WindowFrom    int64  `db:"window_from"`
	WindowTo      int64  `db:"window_to"`
	ArticleCount  int    `db:"article_count"`
	SummaryMD     string `db:"summary_md"`
	IndustriesJSON string `db:"industries_json"`
	Model         string `db:"model"`
	Status        string `db:"status"`
	WarningsJSON  string `db:"warnings_json"`
	ErrorMessage  string `db:"error_message"`
	CreatedAt     int64  `db:"created_at"`
}

func (row newsDigestRow) toDomain() (domain.NewsDigest, error) {
	d := domain.NewsDigest{
		ID: row.ID, WindowFrom: row.WindowFrom, WindowTo: row.WindowTo,
		ArticleCount: row.ArticleCount, Summary: row.SummaryMD, Model: row.Model,
		Status: row.Status, ErrorMessage: row.ErrorMessage,
		CreatedAt: time.Unix(row.CreatedAt, 0),
	}
	if err := json.Unmarshal([]byte(row.IndustriesJSON), &d.Industries); err != nil {
		return domain.NewsDigest{}, fmt.Errorf("news digest: unmarshal industries: %w", err)
	}
	if err := json.Unmarshal([]byte(row.WarningsJSON), &d.Warnings); err != nil {
		return domain.NewsDigest{}, fmt.Errorf("news digest: unmarshal warnings: %w", err)
	}
	return d, nil
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run TestNewsDigestRepository -v`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add backend/internal/infrastructure/repository/news_digest_repo.go backend/internal/infrastructure/repository/news_digest_repo_test.go
git commit -m "feat(news-digest): NewsDigestRepository (insert/latest/list/prune)"
```

---

## Task 4: AI 结构化器 — NewsDigestStructurer

**Files:**
- Create: `backend/internal/infrastructure/ai/news_digest_structurer.go`
- Test: `backend/internal/infrastructure/ai/news_digest_structurer_test.go`

复用 `ai.TextGenerator` 接口（`import_structurer.go:12`）与 `industry_fund_structurer.go` 的"严格输出 JSON + json.Unmarshal(TrimSpace(text))"模式。

- [ ] **Step 1: 写失败测试**

`backend/internal/infrastructure/ai/news_digest_structurer_test.go`:

```go
package ai

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

type fakeTextGen struct {
	out      string
	gotUser  string
	gotSys   string
}

func (f *fakeTextGen) GenerateText(_ context.Context, sys, user string, _ domain.AIConfig) (string, error) {
	f.gotSys, f.gotUser = sys, user
	return f.out, nil
}

func TestNewsDigestStructurer_Summarize(t *testing.T) {
	gen := &fakeTextGen{out: `{
		"summary": "市场整体回暖。",
		"industries": [
			{"industry":"半导体","sentiment":"positive","impact":"国产替代加速","articles":["A股芯片大涨"]},
			{"industry":"房地产","sentiment":"negative","impact":"销售下滑","articles":[]}
		],
		"warnings": []
	}`}
	s := NewNewsDigestStructurerWithGenerator(gen)
	items := []domain.NewsItem{{Title: "A股芯片大涨", Summary: "...", SourceLabel: "东方财富"}}

	draft, err := s.Summarize(context.Background(), items, domain.AIConfig{})
	if err != nil {
		t.Fatalf("Summarize: %v", err)
	}
	if draft.Summary == "" || len(draft.Industries) != 2 {
		t.Fatalf("unexpected draft: %+v", draft)
	}
	if draft.Industries[0].Industry != "半导体" || draft.Industries[0].Sentiment != domain.SentimentPositive {
		t.Errorf("industry[0] wrong: %+v", draft.Industries[0])
	}
	// 喂给模型的 user prompt 必须包含文章标题
	if !contains(gen.gotUser, "A股芯片大涨") {
		t.Errorf("user prompt missing article title: %s", gen.gotUser)
	}
}

func TestNewsDigestStructurer_BadJSON(t *testing.T) {
	gen := &fakeTextGen{out: "这不是JSON"}
	s := NewNewsDigestStructurerWithGenerator(gen)
	_, err := s.Summarize(context.Background(), []domain.NewsItem{{Title: "x"}}, domain.AIConfig{})
	if err == nil {
		t.Fatal("expected error on bad JSON, got nil")
	}
}

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) && (func() bool {
		for i := 0; i+len(needle) <= len(haystack); i++ {
			if haystack[i:i+len(needle)] == needle {
				return true
			}
		}
		return false
	})()
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `cd backend && go test ./internal/infrastructure/ai/ -run TestNewsDigestStructurer -v`
Expected: 编译失败（`undefined: NewNewsDigestStructurerWithGenerator`）。

- [ ] **Step 3: 写实现**

`backend/internal/infrastructure/ai/news_digest_structurer.go`:

```go
package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"market-backend/internal/domain"
)

type NewsDigestStructurer struct {
	generator TextGenerator
}

func NewNewsDigestStructurer() NewsDigestStructurer {
	return NewNewsDigestStructurerWithGenerator(NewAnalyzerDispatcher())
}

func NewNewsDigestStructurerWithGenerator(generator TextGenerator) NewsDigestStructurer {
	return NewsDigestStructurer{generator: generator}
}

func (s NewsDigestStructurer) Summarize(ctx context.Context, items []domain.NewsItem, config domain.AIConfig) (domain.NewsDigestDraft, error) {
	systemPrompt := `你是一名资深财经分析师。只输出 JSON 对象，不要输出 Markdown、解释或代码块。`
	userPrompt := buildNewsDigestUserPrompt(items)
	text, err := s.generator.GenerateText(ctx, systemPrompt, userPrompt, config)
	if err != nil {
		return domain.NewsDigestDraft{}, err
	}
	var draft domain.NewsDigestDraft
	if err := json.Unmarshal([]byte(strings.TrimSpace(text)), &draft); err != nil {
		return domain.NewsDigestDraft{}, fmt.Errorf("parse news digest JSON: %w", err)
	}
	// 归一化情绪，防脏数据。
	for i := range draft.Industries {
		draft.Industries[i].Sentiment = domain.NormalizeSentiment(string(draft.Industries[i].Sentiment))
	}
	return draft, nil
}

type digestPromptArticle struct {
	Title  string `json:"title"`
	Source string `json:"source"`
	Time   string `json:"time"`
}

func buildNewsDigestUserPrompt(items []domain.NewsItem) string {
	arts := make([]digestPromptArticle, 0, len(items))
	for _, it := range items {
		arts = append(arts, digestPromptArticle{
			Title:  it.Title,
			Source: it.SourceLabel,
			Time:   domain.CNTime.String(),
		})
	}
	payload, _ := json.MarshalIndent(arts, "", "  ")
	return `下面是最近抓取到的财经新闻标题列表。请：
1. 用中文写一段总体摘要（Markdown，3-5 句），概括这批新闻反映的市场主线；
2. 列出受影响的主要行业（industries 数组），每项字段为 industry、sentiment、impact、articles：
   - industry：行业名称（你自由判断，如"半导体""新能源汽车""房地产"）；
   - sentiment：只能是 "positive"（利好）、"negative"（利空）、"neutral"（中性）之一；
   - impact：1-2 句说明预期影响及理由；
   - articles：支撑该判断的相关新闻标题数组（从输入里挑，可为空）；
3. 输出字段必须为 summary、industries、warnings；warnings 为字符串数组，无则给 []；
4. 只输出 JSON，不要代码块或额外文字。

新闻列表:
` + string(payload)
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `cd backend && go test ./internal/infrastructure/ai/ -run TestNewsDigestStructurer -v`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add backend/internal/infrastructure/ai/news_digest_structurer.go backend/internal/infrastructure/ai/news_digest_structurer_test.go
git commit -m "feat(news-digest): AI structurer (summary + industry impact JSON)"
```

---

## Task 5: 全局 digest AI 配置（SettingsService）

**Files:**
- Modify: `backend/internal/application/settings_service.go`
- Test: `backend/internal/application/settings_service_test.go`（追加用例；若文件不存在则新建）

复用现有 `domain.AIConfig` 与 `AIConfigUpdate`、`aiConfigView`（`settings_service.go:378`）；存储用全局 `s.repo`（与 OCR/SMTP 一致）。

- [ ] **Step 1: 写失败测试**

追加到 `backend/internal/application/settings_service_test.go`:

```go
func TestSettingsService_DigestAIConfig(t *testing.T) {
	svc := NewSettingsService(newMemSettingsRepo(), newMemUserAIRepo()) // 复用本包已有的内存 fake
	ctx := context.Background()

	// 默认：未配置 → api_key_set=false
	cfg, err := svc.GetDigestAIConfig(ctx)
	if err != nil {
		t.Fatalf("GetDigestAIConfig: %v", err)
	}
	if cfg.APIKey != "" {
		t.Errorf("expected empty default api key")
	}

	key := "sk-test"
	if err := svc.UpdateDigestAIConfig(ctx, AIConfigUpdate{
		Provider: ptr("openai_compatible"),
		BaseURL:  ptr("https://api.openai.com/v1"),
		APIKey:   &key,
		ModelName: ptr("gpt-4o-mini"),
	}); err != nil {
		t.Fatalf("UpdateDigestAIConfig: %v", err)
	}

	got, _ := svc.GetDigestAIConfig(ctx)
	if got.APIKey != key {
		t.Errorf("api key not persisted: %q", got.APIKey)
	}

	// View 中脱敏：api_key 为空，api_key_set=true
	view, err := svc.View(ctx)
	if err != nil {
		t.Fatalf("View: %v", err)
	}
	if view.DigestAIConfig.APIKey != "" || !view.DigestAIConfig.APIKeySet {
		t.Errorf("digest view not masked: %+v", view.DigestAIConfig)
	}
}
```

> 注：`ptr` / `newMemSettingsRepo` / `newMemUserAIRepo` 用本包测试已有的 helper；先 `grep -rn "func ptr\|MemSettingsRepo\|func newMem" internal/application/*_test.go` 确认名字。若无 `ptr`，本地加 `func ptr[T any](v T) *T { return &v }`。

- [ ] **Step 2: 运行测试确认失败**

Run: `cd backend && go test ./internal/application/ -run TestSettingsService_DigestAIConfig -v`
Expected: 编译失败（`undefined: svc.GetDigestAIConfig` / `view.DigestAIConfig`）。

- [ ] **Step 3: 写实现**

在 `settings_service.go` 的常量块加 key（`settings_service.go:11-15`）：

```go
const (
	settingKeySourceConfig   = "source_config"
	settingKeySMTPConfig     = "smtp_config"
	settingKeyOCRConfig      = "ocr_config"
	settingKeyDigestAIConfig = "digest_ai_config"
)
```

给 `SettingsView` 加字段（`settings_service.go:104-108`）：

```go
type SettingsView struct {
	SourceConfig   domain.SourceConfig `json:"source_config"`
	SMTPConfig     SMTPConfigView      `json:"smtp_config"`
	OCRConfig      OCRConfigView       `json:"ocr_config"`
	DigestAIConfig AIConfigView        `json:"digest_ai_config"`
}
```

新增方法（放在 OCR 方法附近）：

```go
// GetDigestAIConfig 返回全局资讯解读用的 AI 配置（管理员配置，所有用户共用）。
func (s *SettingsService) GetDigestAIConfig(ctx context.Context) (domain.AIConfig, error) {
	raw, ok, err := s.repo.Get(ctx, settingKeyDigestAIConfig)
	if err != nil {
		return domain.AIConfig{}, err
	}
	if !ok {
		return defaultAIConfig(), nil
	}
	var cfg domain.AIConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return domain.AIConfig{}, fmt.Errorf("settings: unmarshal digest_ai_config: %w", err)
	}
	return cfg, nil
}

// UpdateDigestAIConfig 部分更新全局 digest AI 配置（secret 留空＝不改，同 AIConfig 规则）。
func (s *SettingsService) UpdateDigestAIConfig(ctx context.Context, patch AIConfigUpdate) error {
	current, err := s.GetDigestAIConfig(ctx)
	if err != nil {
		return err
	}
	if patch.Provider != nil {
		current.Provider = domain.AIProvider(*patch.Provider)
	}
	if patch.BaseURL != nil {
		current.BaseURL = *patch.BaseURL
	}
	if patch.APIKey != nil && *patch.APIKey != "" {
		current.APIKey = *patch.APIKey
	}
	if patch.ModelName != nil {
		current.ModelName = *patch.ModelName
	}
	if patch.TushareToken != nil && *patch.TushareToken != "" {
		current.TushareToken = *patch.TushareToken
	}
	if patch.ACPConfig != nil {
		current.ACPConfig = applyACPConfigPatch(current.ACPConfig, *patch.ACPConfig)
	}
	raw, err := json.Marshal(current)
	if err != nil {
		return fmt.Errorf("settings: marshal digest_ai_config: %w", err)
	}
	return s.repo.Set(ctx, settingKeyDigestAIConfig, raw)
}
```

在 `View`（`settings_service.go:400`）里补 digest 配置：

```go
func (s *SettingsService) View(ctx context.Context) (SettingsView, error) {
	src, err := s.GetSourceConfig(ctx)
	if err != nil {
		return SettingsView{}, err
	}
	smtp, err := s.smtpView(ctx)
	if err != nil {
		return SettingsView{}, err
	}
	ocr, err := s.ocrView(ctx)
	if err != nil {
		return SettingsView{}, err
	}
	digest, err := s.GetDigestAIConfig(ctx)
	if err != nil {
		return SettingsView{}, err
	}
	return SettingsView{
		SourceConfig:   src,
		SMTPConfig:     smtp,
		OCRConfig:      ocr,
		DigestAIConfig: aiConfigView(digest),
	}, nil
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `cd backend && go test ./internal/application/ -run TestSettingsService_DigestAIConfig -v`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
cd backend && go build ./... && cd ..
git add backend/internal/application/settings_service.go backend/internal/application/settings_service_test.go
git commit -m "feat(news-digest): global digest AI config in settings"
```

---

## Task 6: 应用服务 — NewsDigestService

**Files:**
- Create: `backend/internal/application/news_digest_service.go`
- Test: `backend/internal/application/news_digest_service_test.go`

- [ ] **Step 1: 写失败测试**

`backend/internal/application/news_digest_service_test.go`:

```go
package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type fakeDigestNews struct{ items []domain.NewsItem }

func (f fakeDigestNews) RecentNews(_ context.Context, _ int) ([]domain.NewsItem, error) {
	return f.items, nil
}

type fakeDigestRepo struct {
	inserted []domain.NewsDigest
	latest   *domain.NewsDigest
}

func (f *fakeDigestRepo) Insert(_ context.Context, d domain.NewsDigest) error {
	f.inserted = append(f.inserted, d)
	return nil
}
func (f *fakeDigestRepo) Latest(_ context.Context) (domain.NewsDigest, bool, error) {
	if f.latest == nil {
		return domain.NewsDigest{}, false, nil
	}
	return *f.latest, true, nil
}
func (f *fakeDigestRepo) ListRecent(_ context.Context, _ int) ([]domain.NewsDigest, error) {
	return f.inserted, nil
}
func (f *fakeDigestRepo) Prune(_ context.Context, _ int) (int64, error) { return 0, nil }

type fakeDigestAI struct {
	draft domain.NewsDigestDraft
	err   error
}

func (f fakeDigestAI) Summarize(_ context.Context, _ []domain.NewsItem, _ domain.AIConfig) (domain.NewsDigestDraft, error) {
	return f.draft, f.err
}

type fakeDigestConfig struct{ cfg domain.AIConfig }

func (f fakeDigestConfig) GetDigestAIConfig(_ context.Context) (domain.AIConfig, error) {
	return f.cfg, nil
}

func validDigestConfig() domain.AIConfig {
	return domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, BaseURL: "x", APIKey: "k", ModelName: "m"}
}

func newDigestService(news DigestNewsSource, repo DigestRepo, ai DigestAI, cfg DigestAIConfigSource) *NewsDigestService {
	svc := NewNewsDigestService(NewsDigestServiceArgs{News: news, Digests: repo, AI: ai, Config: cfg})
	svc.now = func() time.Time { return time.Unix(10000, 0) }
	return svc
}

func TestNewsDigestService_Generate_Success(t *testing.T) {
	news := fakeDigestNews{items: []domain.NewsItem{
		{Title: "利好新闻", PublishedAt: 9000},
	}}
	repo := &fakeDigestRepo{}
	ai := fakeDigestAI{draft: domain.NewsDigestDraft{
		Summary:    "今日摘要",
		Industries: []domain.IndustryImpact{{Industry: "半导体", Sentiment: domain.SentimentPositive, Impact: "x"}},
	}}
	svc := newDigestService(news, repo, ai, fakeDigestConfig{cfg: validDigestConfig()})

	id, err := svc.Generate(context.Background())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if id == "" || len(repo.inserted) != 1 {
		t.Fatalf("expected 1 inserted digest, got %d", len(repo.inserted))
	}
	d := repo.inserted[0]
	if d.Status != domain.DigestStatusCompleted || d.ArticleCount != 1 || d.Summary != "今日摘要" {
		t.Errorf("digest wrong: %+v", d)
	}
}

func TestNewsDigestService_Generate_SkipWhenNoConfig(t *testing.T) {
	svc := newDigestService(fakeDigestNews{}, &fakeDigestRepo{}, fakeDigestAI{}, fakeDigestConfig{cfg: domain.AIConfig{}})
	id, err := svc.Generate(context.Background())
	if err != nil {
		t.Fatalf("expected nil err on missing config, got %v", err)
	}
	if id != "" {
		t.Errorf("expected empty id (skipped), got %q", id)
	}
}

func TestNewsDigestService_Generate_SkipWhenNoNewArticles(t *testing.T) {
	repo := &fakeDigestRepo{}
	svc := newDigestService(fakeDigestNews{items: nil}, repo, fakeDigestAI{}, fakeDigestConfig{cfg: validDigestConfig()})
	id, err := svc.Generate(context.Background())
	if err != nil || id != "" || len(repo.inserted) != 0 {
		t.Fatalf("expected skip on empty news: id=%q err=%v inserted=%d", id, err, len(repo.inserted))
	}
}

func TestNewsDigestService_Generate_PersistsFailedOnAIError(t *testing.T) {
	repo := &fakeDigestRepo{}
	ai := fakeDigestAI{err: context.DeadlineExceeded}
	svc := newDigestService(fakeDigestNews{items: []domain.NewsItem{{Title: "x", PublishedAt: 9000}}}, repo, ai, fakeDigestConfig{cfg: validDigestConfig()})
	_, err := svc.Generate(context.Background())
	if err == nil {
		t.Fatal("expected error from AI")
	}
	if len(repo.inserted) != 1 || repo.inserted[0].Status != domain.DigestStatusFailed {
		t.Errorf("expected one failed digest persisted, got %+v", repo.inserted)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `cd backend && go test ./internal/application/ -run TestNewsDigestService -v`
Expected: 编译失败（`undefined: NewNewsDigestService` 等）。

- [ ] **Step 3: 写实现**

`backend/internal/application/news_digest_service.go`:

```go
package application

import (
	"context"
	"fmt"
	"time"

	"market-backend/internal/domain"
)

const (
	digestMaxArticles  = 60            // 每次最多喂给模型的文章数
	digestFallbackSpan = 24 * time.Hour // 首次或间隔过大时回看的窗口
	digestRetainCount  = 30            // 保留的历史 digest 条数
)

// DigestNewsSource 提供最近新闻（由 NewsRepository.RecentNews 实现）。
type DigestNewsSource interface {
	RecentNews(ctx context.Context, limit int) ([]domain.NewsItem, error)
}

// DigestRepo 持久化解读（由 repository.NewsDigestRepository 实现）。
type DigestRepo interface {
	Insert(ctx context.Context, d domain.NewsDigest) error
	Latest(ctx context.Context) (domain.NewsDigest, bool, error)
	ListRecent(ctx context.Context, limit int) ([]domain.NewsDigest, error)
	Prune(ctx context.Context, keep int) (int64, error)
}

// DigestAI 把新闻总结为结构化解读（由 ai.NewsDigestStructurer 实现）。
type DigestAI interface {
	Summarize(ctx context.Context, items []domain.NewsItem, config domain.AIConfig) (domain.NewsDigestDraft, error)
}

// DigestAIConfigSource 提供全局 digest AI 配置（由 SettingsService 实现）。
type DigestAIConfigSource interface {
	GetDigestAIConfig(ctx context.Context) (domain.AIConfig, error)
}

type NewsDigestServiceArgs struct {
	News    DigestNewsSource
	Digests DigestRepo
	AI      DigestAI
	Config  DigestAIConfigSource
	Now     func() time.Time
	IDFunc  func() string
}

type NewsDigestService struct {
	news   DigestNewsSource
	repo   DigestRepo
	ai     DigestAI
	config DigestAIConfigSource
	now    func() time.Time
	idFunc func() string
}

func NewNewsDigestService(args NewsDigestServiceArgs) *NewsDigestService {
	now := args.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	idFunc := args.IDFunc
	if idFunc == nil {
		idFunc = func() string { return domain.NewID() } // 复用项目现有 ID 生成器
	}
	return &NewsDigestService{
		news: args.News, repo: args.Digests, ai: args.AI,
		config: args.Config, now: now, idFunc: idFunc,
	}
}

// Generate 生成一份解读并落库。返回 digest ID；若因未配置或无新文章而跳过，返回空 ID 和 nil error。
func (s *NewsDigestService) Generate(ctx context.Context) (string, error) {
	cfg, err := s.config.GetDigestAIConfig(ctx)
	if err != nil {
		return "", err
	}
	if err := cfg.Validate(); err != nil {
		// 未配置全局 AI：静默跳过，不污染定时任务日志为错误。
		return "", nil
	}

	windowFrom := s.now().Add(-digestFallbackSpan).Unix()
	if last, ok, err := s.repo.Latest(ctx); err == nil && ok && last.WindowTo > windowFrom {
		windowFrom = last.WindowTo
	}
	windowTo := s.now().Unix()

	recent, err := s.news.RecentNews(ctx, digestMaxArticles)
	if err != nil {
		return "", err
	}
	items := make([]domain.NewsItem, 0, len(recent))
	for _, it := range recent {
		if it.PublishedAt > windowFrom {
			items = append(items, it)
		}
	}
	if len(items) == 0 {
		return "", nil // 无新文章，跳过
	}

	id := s.idFunc()
	draft, aiErr := s.ai.Summarize(ctx, items, cfg)
	if aiErr != nil {
		// 落一条 failed 记录便于前端/排查感知，再把错误抛回给调用方。
		failed := domain.NewsDigest{
			ID: id, WindowFrom: windowFrom, WindowTo: windowTo, ArticleCount: len(items),
			Model: cfg.ModelLabel(), Status: domain.DigestStatusFailed,
			Warnings: []string{}, Industries: []domain.IndustryImpact{},
			ErrorMessage: aiErr.Error(), CreatedAt: s.now(),
		}
		if insErr := s.repo.Insert(ctx, failed); insErr != nil {
			return "", fmt.Errorf("ai failed (%v); persist failed (%w)", aiErr, insErr)
		}
		return id, aiErr
	}

	digest := domain.NewsDigest{
		ID: id, WindowFrom: windowFrom, WindowTo: windowTo, ArticleCount: len(items),
		Summary: draft.Summary, Industries: draft.Industries, Model: cfg.ModelLabel(),
		Status: domain.DigestStatusCompleted, Warnings: orEmpty(draft.Warnings),
		CreatedAt: s.now(),
	}
	if digest.Industries == nil {
		digest.Industries = []domain.IndustryImpact{}
	}
	if err := s.repo.Insert(ctx, digest); err != nil {
		return "", err
	}
	if _, err := s.repo.Prune(ctx, digestRetainCount); err != nil {
		// Prune best-effort，不阻塞主流程。
		_ = err
	}
	return id, nil
}

func (s *NewsDigestService) Latest(ctx context.Context) (domain.NewsDigest, bool, error) {
	return s.repo.Latest(ctx)
}

func (s *NewsDigestService) ListRecent(ctx context.Context, limit int) ([]domain.NewsDigest, error) {
	return s.repo.ListRecent(ctx, limit)
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
```

> 注：`domain.NewID()` 是占位——先 `grep -rn "func NewID\|uuid.NewString\|func newID" backend/internal` 找到项目实际用的 ID 生成方式（多半是 `uuid` 或既有 helper），替换 `idFunc` 默认值。若没有统一 helper，直接用 `github.com/google/uuid` 的 `uuid.NewString`（确认 go.mod 已含）。

- [ ] **Step 4: 运行测试确认通过**

Run: `cd backend && go test ./internal/application/ -run TestNewsDigestService -v`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
cd backend && go build ./... && cd ..
git add backend/internal/application/news_digest_service.go backend/internal/application/news_digest_service_test.go
git commit -m "feat(news-digest): NewsDigestService (generate/latest/list, window calc, skip/failed paths)"
```

---

## Task 7: HTTP 处理器 + 路由

**Files:**
- Create: `backend/internal/interfaces/http/handlers_news_digest.go`
- Modify: `backend/internal/interfaces/http/router.go`（加 RouterArgs 字段 + 路由）
- Modify: `backend/internal/interfaces/http/handlers_settings.go`（settings PUT 支持 digest_ai_config）
- Test: `backend/internal/interfaces/http/handlers_news_digest_test.go`

- [ ] **Step 1: 写失败测试**

`backend/internal/interfaces/http/handlers_news_digest_test.go`:

```go
package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type stubDigestUseCase struct {
	latest domain.NewsDigest
	found  bool
}

func (s stubDigestUseCase) Latest(_ context.Context) (domain.NewsDigest, bool, error) {
	return s.latest, s.found, nil
}
func (s stubDigestUseCase) ListRecent(_ context.Context, _ int) ([]domain.NewsDigest, error) {
	if !s.found {
		return []domain.NewsDigest{}, nil
	}
	return []domain.NewsDigest{s.latest}, nil
}
func (s stubDigestUseCase) Generate(_ context.Context) (string, error) { return "new-id", nil }

func TestNewsDigestHandler_GetLatest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewNewsDigestHandler(stubDigestUseCase{
		found: true,
		latest: domain.NewsDigest{
			ID: "d1", Summary: "摘要", Status: domain.DigestStatusCompleted,
			Industries: []domain.IndustryImpact{{Industry: "半导体", Sentiment: domain.SentimentPositive}},
			CreatedAt:  time.Unix(1000, 0),
		},
	})
	r := gin.New()
	r.GET("/news/digest", h.GetLatest)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/news/digest", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Digest *domain.NewsDigest `json:"digest"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.Digest == nil || resp.Digest.ID != "d1" {
		t.Errorf("unexpected digest: %+v", resp.Digest)
	}
}

func TestNewsDigestHandler_GetLatest_Empty(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewNewsDigestHandler(stubDigestUseCase{found: false})
	r := gin.New()
	r.GET("/news/digest", h.GetLatest)
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/news/digest", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	var resp struct {
		Digest *domain.NewsDigest `json:"digest"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.Digest != nil {
		t.Errorf("expected null digest, got %+v", resp.Digest)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `cd backend && go test ./internal/interfaces/http/ -run TestNewsDigestHandler -v`
Expected: 编译失败（`undefined: NewNewsDigestHandler`）。

- [ ] **Step 3: 写处理器实现**

`backend/internal/interfaces/http/handlers_news_digest.go`:

```go
package httpapi

import (
	"context"
	"net/http"

	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

// NewsDigestUseCase 服务全局资讯解读。
type NewsDigestUseCase interface {
	Latest(ctx context.Context) (domain.NewsDigest, bool, error)
	ListRecent(ctx context.Context, limit int) ([]domain.NewsDigest, error)
	Generate(ctx context.Context) (string, error)
}

type NewsDigestHandler struct {
	useCase NewsDigestUseCase
}

func NewNewsDigestHandler(useCase NewsDigestUseCase) NewsDigestHandler {
	return NewsDigestHandler{useCase: useCase}
}

// GetLatest 返回最新一条解读（无则 digest=null）。
func (h NewsDigestHandler) GetLatest(c *gin.Context) {
	d, found, err := h.useCase.Latest(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	if !found {
		c.JSON(http.StatusOK, gin.H{"digest": nil})
		return
	}
	c.JSON(http.StatusOK, gin.H{"digest": d})
}

// List 返回历史解读列表。
func (h NewsDigestHandler) List(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 20)
	items, err := h.useCase.ListRecent(c.Request.Context(), limit)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// Refresh 立即生成一份解读（admin-only）。skipped＝因未配置/无新文章而未生成。
func (h NewsDigestHandler) Refresh(c *gin.Context) {
	id, err := h.useCase.Generate(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusBadGateway, "UPSTREAM_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": id, "skipped": id == ""})
}
```

- [ ] **Step 4: 接线路由**

在 `router.go` 的 `RouterArgs` 结构体加字段（`router.go:37` 附近）：

```go
	NewsDigestHandler      NewsDigestHandler
```

在 `router.go:171-175` 的 news 路由块改为：

```go
		api.GET("/news", args.NewsHandler.List)
		api.GET("/news/sources", args.NewsHandler.Sources)
		api.GET("/news/digest", args.NewsDigestHandler.GetLatest)
		api.GET("/news/digests", args.NewsDigestHandler.List)
		newsAdmin := api.Group("/news")
		newsAdmin.Use(RequireAdmin())
		newsAdmin.POST("/refresh", args.NewsHandler.Refresh)
		newsAdmin.POST("/digest/refresh", args.NewsDigestHandler.Refresh)
```

- [ ] **Step 5: 接线 settings PUT 支持 digest_ai_config**

在 `handlers_settings.go` 的 `SettingsUseCase` 接口加方法：

```go
	UpdateDigestAIConfig(ctx context.Context, patch application.AIConfigUpdate) error
```

在 `updateSettingsRequest`（`handlers_settings.go:61-64`）加字段：

```go
type updateSettingsRequest struct {
	SourceConfig   *domain.SourceConfig         `json:"source_config,omitempty"`
	OCRConfig      *application.OCRConfigUpdate `json:"ocr_config,omitempty"`
	DigestAIConfig *application.AIConfigUpdate  `json:"digest_ai_config,omitempty"`
}
```

在 `Put`（`handlers_settings.go:66-86`）的 OCR 分支后加：

```go
	if req.DigestAIConfig != nil {
		if err := h.useCase.UpdateDigestAIConfig(ctx, *req.DigestAIConfig); err != nil {
			writeSettingsError(c, err)
			return
		}
	}
```

（`SettingsService` 已在 Task 5 实现 `UpdateDigestAIConfig`，自动满足新接口方法。）

- [ ] **Step 6: 运行测试确认通过**

Run: `cd backend && go test ./internal/interfaces/http/ -run TestNewsDigestHandler -v && cd backend && go build ./...`
Expected: PASS 且整包编译通过。

- [ ] **Step 7: 提交**

```bash
git add backend/internal/interfaces/http/handlers_news_digest.go backend/internal/interfaces/http/handlers_news_digest_test.go backend/internal/interfaces/http/router.go backend/internal/interfaces/http/handlers_settings.go
git commit -m "feat(news-digest): HTTP endpoints + settings digest config wiring"
```

---

## Task 8: main.go 接线 + cron 定时

**Files:**
- Modify: `backend/main.go`

- [ ] **Step 1: 构造 service 并接线 handler**

在 `main.go:150-153`（`newsService := ...`）之后加：

```go
	newsDigestService := application.NewNewsDigestService(application.NewsDigestServiceArgs{
		News:    newsRepo,
		Digests: repository.NewNewsDigestRepository(conn),
		AI:      ai.NewNewsDigestStructurer(),
		Config:  settingsService,
	})
```

在 `RouterArgs`（`main.go:328` 附近）加：

```go
		NewsDigestHandler:      httpapi.NewNewsDigestHandler(newsDigestService),
```

- [ ] **Step 2: 注册 cron 定时任务**

在 `cronManager.Start()`（`main.go:291`）之前注册 digest job（cronManager 已在 `main.go:106` 创建）：

```go
	// 资讯解读：每日盘前/午间/盘后各生成一次（服务器本地时区＝CST）。
	// 只读已缓存新闻，与 20 分钟抓取循环解耦。
	const digestCronExpr = "30 8,12,15 * * *"
	if err := cronManager.Schedule("news-digest", digestCronExpr, func() {
		id, err := newsDigestService.Generate(context.Background())
		if err != nil {
			log.Printf("news digest: %v", err)
			return
		}
		if id == "" {
			log.Printf("news digest: skipped (no config or no new articles)")
			return
		}
		log.Printf("news digest: generated %s", id)
	}); err != nil {
		log.Fatalf("schedule news digest: %v", err)
	}
```

- [ ] **Step 3: 验证编译 + 启动**

Run: `cd backend && go build ./... && go vet ./...`
Expected: 无错误。

可选本地冒烟（需要 sqlite 可写）：`cd backend && go run . &` 看启动日志无 panic，然后 `kill %1`。

- [ ] **Step 4: 跑全部后端测试**

Run: `cd backend && go test ./...`
Expected: 全部 PASS。

- [ ] **Step 5: 提交**

```bash
git add backend/main.go
git commit -m "feat(news-digest): wire service, handler, and daily cron job"
```

---

## Task 9: 前端 API 客户端

**Files:**
- Modify: `frontend/src/lib/news-api.ts`
- Modify: `frontend/src/lib/settings-api.ts`
- Test: `frontend/src/lib/news-api.test.ts`（追加）

- [ ] **Step 1: 写失败测试**

追加到 `frontend/src/lib/news-api.test.ts`（参考文件现有 mock 风格；若用 msw/vi.mock，沿用之）：

```ts
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { getNewsDigest, listNewsDigests } from './news-api'

// 复用本文件已有的 http client mock 方式（vi.mock('./http')）。
describe('news digest api', () => {
  beforeEach(() => vi.clearAllMocks())

  it('getNewsDigest unwraps { digest }', async () => {
    mockGet.mockResolvedValueOnce({ data: { digest: { id: 'd1', summary: '摘要', industries: [], status: 'completed' } } })
    const d = await getNewsDigest()
    expect(d?.id).toBe('d1')
  })

  it('getNewsDigest returns null when empty', async () => {
    mockGet.mockResolvedValueOnce({ data: { digest: null } })
    const d = await getNewsDigest()
    expect(d).toBeNull()
  })

  it('listNewsDigests unwraps { items }', async () => {
    mockGet.mockResolvedValueOnce({ data: { items: [{ id: 'd1' }] } })
    const list = await listNewsDigests()
    expect(list).toHaveLength(1)
  })
})
```

> 注：`mockGet` 用本测试文件已建立的 mock 句柄；先看文件顶部现有 `vi.mock('./http', ...)` 的写法照搬，别新发明一套。

- [ ] **Step 2: 运行测试确认失败**

Run: `cd frontend && npx vitest run src/lib/news-api.test.ts`
Expected: 失败（`getNewsDigest` 未导出）。

- [ ] **Step 3: 写实现**

追加到 `frontend/src/lib/news-api.ts`:

```ts
export type DigestSentiment = 'positive' | 'negative' | 'neutral'

export type IndustryImpact = {
  industry: string
  sentiment: DigestSentiment
  impact: string
  articles: string[]
}

export type NewsDigest = {
  id: string
  window_from: number
  window_to: number
  article_count: number
  summary: string
  industries: IndustryImpact[]
  model: string
  status: 'completed' | 'failed'
  warnings: string[]
  created_at: string
  error_message?: string
}

export async function getNewsDigest(): Promise<NewsDigest | null> {
  return (await client.get<{ digest: NewsDigest | null }>('/news/digest')).data.digest
}

export async function listNewsDigests(limit = 20): Promise<NewsDigest[]> {
  return (await client.get<{ items: NewsDigest[] }>('/news/digests', { params: { limit } })).data.items
}
```

追加到 `frontend/src/lib/settings-api.ts`——给 `SettingsView` 加 digest 配置字段（复用现有 `AIConfigView`）：

```ts
export type SettingsView = {
  source_config: SourceConfig
  smtp_config?: SMTPConfigView
  ocr_config?: OCRConfigView
  digest_ai_config?: AIConfigView
}
```

并给 `SettingsUpdate` 加 digest 字段（复用现有 `AIConfigUpdate`）：

```ts
export type SettingsUpdate = {
  source_config?: SourceConfig
  smtp_config?: Partial<{
    host: string
    port: number
    username: string
    password: string
    from: string
    to: string
    enabled: boolean
  }>
  ocr_config?: Partial<{
    provider: OCRProvider
    secret_id: string
    secret_key: string
    region: string
  }>
  digest_ai_config?: AIConfigUpdate
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `cd frontend && npx vitest run src/lib/news-api.test.ts && npx tsc --noEmit`
Expected: PASS 且类型检查通过。

- [ ] **Step 5: 提交**

```bash
git add frontend/src/lib/news-api.ts frontend/src/lib/news-api.test.ts frontend/src/lib/settings-api.ts
git commit -m "feat(news-digest): frontend api client + types"
```

---

## Task 10: 前端解读面板（NewsPage）

**Files:**
- Modify: `frontend/src/pages/NewsPage.tsx`
- Test: `frontend/src/pages/NewsPage.test.tsx`（新建或追加）

markdown 渲染用 `react-markdown` + `remark-gfm`（已是依赖，见 `FundDiscoveryPage.tsx:3-4,167-168`）。

- [ ] **Step 1: 写失败测试**

`frontend/src/pages/NewsPage.test.tsx`（参考 `FundDiscoveryPage.test.tsx` 的 react-query + render 包装风格）:

```tsx
import { describe, it, expect, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { NewsPage } from './NewsPage'

vi.mock('@/lib/news-api', () => ({
  listNews: vi.fn().mockResolvedValue([]),
  listNewsFilters: vi.fn().mockResolvedValue({ sources: [], categories: [] }),
  getNewsDigest: vi.fn().mockResolvedValue({
    id: 'd1', summary: '## 今日主线\n市场回暖。', article_count: 5, status: 'completed',
    industries: [
      { industry: '半导体', sentiment: 'positive', impact: '国产替代加速', articles: ['芯片大涨'] },
      { industry: '房地产', sentiment: 'negative', impact: '销售下滑', articles: [] },
    ],
    warnings: [], model: 'gpt-4o-mini', window_from: 0, window_to: 0, created_at: '2026-06-29T00:00:00Z',
  }),
}))

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(<QueryClientProvider client={qc}><NewsPage /></QueryClientProvider>)
}

describe('NewsPage digest panel', () => {
  it('renders digest summary and industry impacts', async () => {
    renderPage()
    expect(await screen.findByText('半导体')).toBeInTheDocument()
    expect(screen.getByText('房地产')).toBeInTheDocument()
    expect(screen.getByText(/国产替代加速/)).toBeInTheDocument()
  })
})
```

- [ ] **Step 2: 运行测试确认失败**

Run: `cd frontend && npx vitest run src/pages/NewsPage.test.tsx`
Expected: 失败（面板未渲染行业名）。

- [ ] **Step 3: 写实现**

在 `NewsPage.tsx` 顶部 import 处加：

```tsx
import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { listNews, listNewsFilters, getNewsDigest, type IndustryImpact } from '@/lib/news-api'
```

加情绪配色 helper（放在 `relativeTime` 附近）：

```tsx
const SENTIMENT_STYLE: Record<IndustryImpact['sentiment'], { label: string; cls: string }> = {
  positive: { label: '利好', cls: 'border-emerald-500/40 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400' },
  negative: { label: '利空', cls: 'border-red-500/40 bg-red-500/10 text-red-600 dark:text-red-400' },
  neutral: { label: '中性', cls: 'border-border bg-muted text-muted-foreground' },
}

function DigestPanel() {
  const digest = useQuery({ queryKey: ['news-digest'], queryFn: getNewsDigest, staleTime: 5 * 60_000 })
  const d = digest.data
  if (!d || d.status !== 'completed') {
    return (
      <Card>
        <CardContent className="p-4 text-sm text-muted-foreground">
          暂无资讯解读，等待下次定时生成。
        </CardContent>
      </Card>
    )
  }
  return (
    <Card>
      <CardContent className="space-y-4 p-4">
        <div className="flex items-center justify-between">
          <h2 className="text-base font-semibold">资讯解读</h2>
          <span className="text-xs text-muted-foreground">
            更新于 {relativeTime(Math.floor(new Date(d.created_at).getTime() / 1000))} · 基于 {d.article_count} 篇
          </span>
        </div>
        <div className="prose prose-sm max-w-none dark:prose-invert">
          <ReactMarkdown remarkPlugins={[remarkGfm]}>{d.summary}</ReactMarkdown>
        </div>
        {d.industries.length > 0 ? (
          <div className="grid gap-2 sm:grid-cols-2">
            {d.industries.map((imp) => {
              const style = SENTIMENT_STYLE[imp.sentiment] ?? SENTIMENT_STYLE.neutral
              return (
                <div key={imp.industry} className={cn('rounded-lg border p-3', style.cls)}>
                  <div className="flex items-center justify-between">
                    <span className="font-medium text-foreground">{imp.industry}</span>
                    <span className="rounded px-1.5 py-0.5 text-xs">{style.label}</span>
                  </div>
                  <p className="mt-1 text-sm text-foreground/80">{imp.impact}</p>
                </div>
              )
            })}
          </div>
        ) : null}
      </CardContent>
    </Card>
  )
}
```

在 `NewsPage` 的 `return` 里，紧跟 `PageHeader` 之后插入 `<DigestPanel />`：

```tsx
      <PageHeader title="财经资讯" subtitle="聚合各大财经网站的最新资讯，点击标题查看原文。" />

      <DigestPanel />

      <div className="space-y-2">
```

- [ ] **Step 4: 运行测试确认通过**

Run: `cd frontend && npx vitest run src/pages/NewsPage.test.tsx && npx tsc --noEmit`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add frontend/src/pages/NewsPage.tsx frontend/src/pages/NewsPage.test.tsx
git commit -m "feat(news-digest): NewsPage digest panel (summary + industry impact cards)"
```

---

## Task 11: 前端设置页 — 全局 digest AI 配置卡片

**Files:**
- Modify: `frontend/src/pages/SettingsPage.tsx`

参考同文件 OCR 卡片（`SettingsPage.tsx:260-313`）与 AI 配置表单的写法。digest 配置只做 openai_compatible（base_url + api_key + model）即可，ACP 留待后续（YAGNI）。

- [ ] **Step 1: 加表单 schema + form（参考 ocrFormSchema）**

在 `SettingsPage.tsx` 的 schema 区（`ocrFormSchema` 附近）加：

```tsx
const digestFormSchema = z.object({
  base_url: z.string(),
  api_key: z.string(),
  model_name: z.string(),
})
type DigestFormValues = z.infer<typeof digestFormSchema>
```

在组件内（`ocrForm` 附近）加 form + mutation：

```tsx
  const digestForm = useForm<DigestFormValues>({
    resolver: zodResolver(digestFormSchema),
    values: data?.digest_ai_config
      ? {
          base_url: data.digest_ai_config.base_url || 'https://api.openai.com/v1',
          api_key: '',
          model_name: data.digest_ai_config.model_name || 'gpt-4o-mini',
        }
      : { base_url: 'https://api.openai.com/v1', api_key: '', model_name: 'gpt-4o-mini' },
  })

  const digestMutation = useMutation({
    mutationFn: (values: DigestFormValues) =>
      updateSettings({
        digest_ai_config: {
          provider: 'openai_compatible',
          base_url: values.base_url,
          model_name: values.model_name,
          ...(values.api_key ? { api_key: values.api_key } : {}),
        },
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['settings'] }),
  })
```

> 注：`queryClient` / `data` / `updateSettings` 用本页已有的实例与 import；与 OCR 卡片保持一致。

- [ ] **Step 2: 加卡片 UI（紧跟 OCR 卡片之后）**

```tsx
        <Card>
          <CardHeader>
            <CardTitle>资讯解读 AI 配置</CardTitle>
            <CardDescription>
              用于"财经资讯"页的全局 AI 解读（行业影响分析）。所有用户共用此配置，密钥保存在后端，读取时脱敏。
            </CardDescription>
          </CardHeader>
          <CardContent>
            <form
              className="space-y-3"
              onSubmit={digestForm.handleSubmit((values) => digestMutation.mutate(values))}
            >
              <div className="space-y-1">
                <Label htmlFor="digest_base_url">Base URL</Label>
                <Input id="digest_base_url" placeholder="https://api.openai.com/v1" {...digestForm.register('base_url')} />
              </div>
              <div className="space-y-1">
                <Label htmlFor="digest_model">Model</Label>
                <Input id="digest_model" placeholder="gpt-4o-mini" {...digestForm.register('model_name')} />
              </div>
              <div className="space-y-1">
                <Label htmlFor="digest_api_key">
                  API Key {data?.digest_ai_config?.api_key_set && <span className="text-xs text-muted-foreground">(已配置)</span>}
                </Label>
                <Input
                  id="digest_api_key"
                  type="password"
                  placeholder={data?.digest_ai_config?.api_key_set ? '留空则不修改' : '请输入'}
                  {...digestForm.register('api_key')}
                />
              </div>
              <div className="flex items-center gap-2">
                <Button type="submit" disabled={digestMutation.isPending}>
                  {digestMutation.isPending ? '提交中…' : '提交解读配置'}
                </Button>
                {digestMutation.isSuccess && <span className="text-sm text-emerald-600">已保存</span>}
              </div>
            </form>
          </CardContent>
        </Card>
```

- [ ] **Step 3: 类型检查 + 既有测试**

Run: `cd frontend && npx tsc --noEmit && npx vitest run src/pages/SettingsPage.test.tsx`
Expected: 通过（若 SettingsPage.test 对 mock settings 形状有断言，按需补 `digest_ai_config` 字段）。

- [ ] **Step 4: 提交**

```bash
git add frontend/src/pages/SettingsPage.tsx
git commit -m "feat(news-digest): settings page global digest AI config card"
```

---

## Task 12: 端到端验证 + 部署前检查

**Files:** 无（验证任务）

- [ ] **Step 1: 后端全量构建 + 测试**

Run: `cd backend && go build ./... && go test ./... && go vet ./...`
Expected: 全 PASS。

- [ ] **Step 2: 前端类型检查 + 全量测试**

Run: `cd frontend && npx tsc --noEmit && npx vitest run`
Expected: 全 PASS。

- [ ] **Step 3: 手动冒烟（可选，本地）**

启动后端 + 前端，在设置页填一个有效的 openai_compatible key，调用 `POST /news/refresh` 先抓新闻，再 `POST /news/digest/refresh` 触发解读，确认资讯页顶部出现解读面板与行业卡片。

- [ ] **Step 4: 部署注意（写进部署说明）**

若 digest 用境内 OpenAI 兼容接口，记得把其域名加入 `deploy/docker-compose.yml` 的 `NO_PROXY`（与腾讯云 OCR 同类坑）；若用境外 OpenAI，则需走代理（默认 `HTTP_PROXY` 已覆盖）。

- [ ] **Step 5: 最终提交（如有零散改动）**

```bash
git add -A && git commit -m "chore(news-digest): final build/test verification"
```

---

## 自检对照（spec 覆盖）

| Spec 要求 | 对应任务 |
|-----------|----------|
| 域模型（NewsDigest / IndustryImpact / 情绪） | Task 1 |
| 单表 + JSON 列存储 | Task 2, 3 |
| 仓储 Insert/Latest/ListRecent/Prune | Task 3 |
| AI 结构化（摘要 markdown + 行业 JSON + 容错） | Task 4 |
| 全局 digest AI 配置（脱敏 view） | Task 5, 7(settings PUT), 11(UI) |
| 生成流程（窗口计算 / 未配置跳过 / 无新文章跳过 / failed 落库） | Task 6 |
| HTTP：GET /news/digest、GET /news/digests、POST /news/digest/refresh | Task 7 |
| cron 每日固定时段（08:30/12:30/15:30），与抓取解耦 | Task 8 |
| 前端面板（摘要 + 行业配色卡片 + 空状态） | Task 9, 10 |
| 设置页全局 AI 配置卡片 | Task 11 |
| 部署 NO_PROXY 注意 | Task 12 |

**实现期需先确认的真实代号（计划中已标注）：**
- repo 测试 DB helper 实际名（`newTestDB` vs 其它）— Task 3
- 项目 ID 生成器（`domain.NewID` vs `uuid.NewString`）— Task 6
- application 测试的 fake settings repo / `ptr` helper 名 — Task 5
- news-api.test.ts 现有 http mock 句柄写法 — Task 9
