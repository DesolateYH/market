# 基金发现（按行业推荐优秀基金）Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 新增一个独立的「基金发现」功能：用户选行业 → 系统拉真实候选基金池、补全行情、透明初排、AI 精选优秀基金，结果异步生成并持久化，每只可加入自选。

**Architecture:** 混合管线（东方财富候选池 → `Provider.Quote` 补全 → 纯函数初排 → 按用户配置的 AI 精选 → 持久化运行记录），经异步任务队列下发。后端 DDD 分层（domain/application/infrastructure/interfaces），SQLite 持久化；前端 React + react-query + 任务中心/SSE。

**Tech Stack:** Go（gin、sqlx、modernc.org/sqlite、resty）、React + TypeScript（Vite、@tanstack/react-query、react-markdown、vitest）。

**约定：**
- 后端命令在 `backend/` 目录执行；前端命令在 `frontend/` 目录执行。
- 设计依据见 `docs/superpowers/specs/2026-06-27-fund-discovery-by-industry-design.md`。
- 全程 TDD：先写失败测试 → 跑红 → 最小实现 → 跑绿 → 提交。

---

## 文件结构

**后端（新建）**
- `backend/internal/infrastructure/db/migrations/012_industry_recommendations.sql` — 两张表
- `backend/internal/infrastructure/db/industry_migration_test.go` — 迁移测试
- `backend/internal/domain/industry_fund.go` — 行业注册表 + 领域类型 + 初排评分 + 草稿映射
- `backend/internal/domain/industry_fund_test.go`
- `backend/internal/infrastructure/ai/industry_fund_structurer.go` — AI 精选结构化器
- `backend/internal/infrastructure/ai/industry_fund_structurer_test.go`
- `backend/internal/infrastructure/repository/industry_run_repo.go` — 运行仓储
- `backend/internal/infrastructure/repository/industry_run_repo_test.go`
- `backend/internal/application/industry_fund_service.go` — 编排服务
- `backend/internal/application/industry_fund_service_test.go`
- `backend/internal/interfaces/http/handlers_industry.go` — HTTP handler
- `backend/internal/interfaces/http/handlers_industry_test.go`

**后端（修改）**
- `backend/internal/infrastructure/marketdata/fund_searcher.go` — 新增 `SearchTheme` + `parseThemeCandidates`
- `backend/internal/infrastructure/marketdata/fund_searcher_test.go` — 新增解析测试
- `backend/internal/application/task/task.go` — 新增类型/Spec 字段/Executor 字段
- `backend/internal/application/task/registry.go` — exec switch 新增分支
- `backend/internal/application/task/registry_test.go` — 新增执行测试
- `backend/internal/interfaces/http/handlers_task.go` — 新增 `EnqueueIndustryRecommendation`
- `backend/internal/interfaces/http/router.go` — `RouterArgs` 字段 + 路由
- `backend/main.go` — 装配

**前端（新建）**
- `frontend/src/lib/industry-api.ts` + `frontend/src/lib/industry-api.test.ts`
- `frontend/src/pages/FundDiscoveryPage.tsx` + `frontend/src/pages/FundDiscoveryPage.test.tsx`

**前端（修改）**
- `frontend/src/types.ts` — `TaskType` 扩展
- `frontend/src/lib/task-api.ts` — `enqueueIndustryRecommendation`
- `frontend/src/components/task-center-context.ts` — 类型新增方法
- `frontend/src/components/task-center-provider.tsx` — 提供方法
- `frontend/src/router.tsx` — 路由
- `frontend/src/layouts/AppLayout.tsx` — 导航项

---

## Task 1: 数据库迁移（两张表）

**Files:**
- Create: `backend/internal/infrastructure/db/migrations/012_industry_recommendations.sql`
- Test: `backend/internal/infrastructure/db/industry_migration_test.go`

- [ ] **Step 1: Write the failing test**

`backend/internal/infrastructure/db/industry_migration_test.go`:
```go
package db

import (
	"context"
	"testing"
)

func TestMigrateCreatesIndustryTables(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	if err := Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	for _, table := range []string{"industry_recommendation_run", "industry_recommendation_pick"} {
		var n int
		if err := conn.GetContext(context.Background(), &n,
			"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table); err != nil {
			t.Fatalf("check %s: %v", table, err)
		}
		if n != 1 {
			t.Fatalf("expected table %s, got %d", table, n)
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/infrastructure/db/ -run TestMigrateCreatesIndustryTables`
Expected: FAIL（表不存在，COUNT = 0）

- [ ] **Step 3: Write the migration**

`backend/internal/infrastructure/db/migrations/012_industry_recommendations.sql`:
```sql
CREATE TABLE IF NOT EXISTS industry_recommendation_run (
  industry_recommendation_run_id TEXT PRIMARY KEY,
  user_id        TEXT NOT NULL REFERENCES app_user(id) ON DELETE CASCADE,
  industry_key   TEXT NOT NULL,
  industry_label TEXT NOT NULL,
  status         TEXT NOT NULL,
  report_md      TEXT NOT NULL DEFAULT '',
  warnings_json  TEXT NOT NULL DEFAULT '[]',
  created_at     INTEGER NOT NULL,
  completed_at   INTEGER,
  error_message  TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_industry_run_user_created
  ON industry_recommendation_run(user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS industry_recommendation_pick (
  industry_recommendation_run_id TEXT NOT NULL
    REFERENCES industry_recommendation_run(industry_recommendation_run_id) ON DELETE CASCADE,
  code             TEXT NOT NULL,
  name             TEXT NOT NULL DEFAULT '',
  fund_type        TEXT NOT NULL DEFAULT '',
  return_1m        REAL NOT NULL DEFAULT 0,
  return_3m        REAL NOT NULL DEFAULT 0,
  return_6m        REAL NOT NULL DEFAULT 0,
  return_1y        REAL NOT NULL DEFAULT 0,
  manager          TEXT NOT NULL DEFAULT '',
  manager_star     INTEGER NOT NULL DEFAULT 0,
  rank_in_category INTEGER NOT NULL DEFAULT 0,
  category_total   INTEGER NOT NULL DEFAULT 0,
  scale_yi         REAL NOT NULL DEFAULT 0,
  score            REAL NOT NULL DEFAULT 0,
  reason           TEXT NOT NULL DEFAULT '',
  risk_note        TEXT NOT NULL DEFAULT '',
  position         INTEGER NOT NULL,
  PRIMARY KEY (industry_recommendation_run_id, code)
);
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/infrastructure/db/ -run TestMigrateCreatesIndustryTables`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/infrastructure/db/migrations/012_industry_recommendations.sql backend/internal/infrastructure/db/industry_migration_test.go
git commit -m "feat(db): add industry recommendation run/pick tables (012)"
```

---

## Task 2: 领域层 — 行业注册表 + 领域类型

**Files:**
- Create: `backend/internal/domain/industry_fund.go`
- Test: `backend/internal/domain/industry_fund_test.go`

- [ ] **Step 1: Write the failing test**

`backend/internal/domain/industry_fund_test.go`:
```go
package domain

import "testing"

func TestIndustriesNonEmptyAndUniqueKeys(t *testing.T) {
	all := Industries()
	if len(all) < 10 {
		t.Fatalf("expected >=10 industries, got %d", len(all))
	}
	seen := map[string]bool{}
	for _, ind := range all {
		if ind.Key == "" || ind.Label == "" || len(ind.Keywords) == 0 {
			t.Fatalf("industry missing fields: %+v", ind)
		}
		if seen[ind.Key] {
			t.Fatalf("duplicate industry key %q", ind.Key)
		}
		seen[ind.Key] = true
	}
}

func TestFindIndustry(t *testing.T) {
	ind, ok := FindIndustry("baijiu")
	if !ok || ind.Key != "baijiu" {
		t.Fatalf("expected to find baijiu, got %+v ok=%v", ind, ok)
	}
	if _, ok := FindIndustry("does-not-exist"); ok {
		t.Fatal("expected not found for unknown key")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/domain/ -run 'TestIndustries|TestFindIndustry'`
Expected: FAIL（`Industries`/`FindIndustry`/`Industry` 未定义）

- [ ] **Step 3: Write the implementation**

`backend/internal/domain/industry_fund.go`:
```go
package domain

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"time"
)

// ErrInvalidIndustry is returned when an unknown industry key is requested.
var ErrInvalidIndustry = errors.New("invalid industry")

// Industry maps a curated, user-facing sector to the EastMoney fund-search
// keywords used to build its candidate pool.
type Industry struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Keywords []string `json:"-"`
}

// Industries is the curated v1 registry. Adding an industry = editing this list.
func Industries() []Industry {
	return []Industry{
		{Key: "yiyao", Label: "医药医疗", Keywords: []string{"医药", "医疗", "生物", "健康", "创新药"}},
		{Key: "keji", Label: "科技/TMT", Keywords: []string{"科技", "信息", "计算机", "软件", "数字经济", "人工智能"}},
		{Key: "bandaoti", Label: "半导体/芯片", Keywords: []string{"半导体", "芯片", "集成电路"}},
		{Key: "xinnengyuan", Label: "新能源", Keywords: []string{"新能源", "光伏", "储能", "风电", "电池"}},
		{Key: "qiche", Label: "智能/新能源汽车", Keywords: []string{"新能源车", "智能汽车", "汽车"}},
		{Key: "xiaofei", Label: "大消费", Keywords: []string{"消费", "大消费", "品牌消费"}},
		{Key: "baijiu", Label: "食品饮料/白酒", Keywords: []string{"白酒", "食品", "饮料"}},
		{Key: "jinrong", Label: "金融", Keywords: []string{"金融", "银行", "证券", "非银"}},
		{Key: "junkong", Label: "军工/国防", Keywords: []string{"军工", "国防", "航天"}},
		{Key: "zhizao", Label: "先进制造/高端装备", Keywords: []string{"高端装备", "制造", "机械"}},
		{Key: "hongli", Label: "红利/价值", Keywords: []string{"红利", "价值", "央企"}},
		{Key: "hulianwang", Label: "互联网/港股科技", Keywords: []string{"互联网", "恒生科技", "港股"}},
	}
}

// FindIndustry returns the registered industry for key, or ok=false.
func FindIndustry(key string) (Industry, bool) {
	for _, ind := range Industries() {
		if ind.Key == key {
			return ind, true
		}
	}
	return Industry{}, false
}

type IndustryRunStatus string

const (
	IndustryRunRunning   IndustryRunStatus = "running"
	IndustryRunCompleted IndustryRunStatus = "completed"
	IndustryRunFailed    IndustryRunStatus = "failed"
)

// IndustryFundRun is one persisted "discover funds for an industry" run.
type IndustryFundRun struct {
	ID            string             `json:"id"`
	IndustryKey   string             `json:"industry_key"`
	IndustryLabel string             `json:"industry_label"`
	Status        IndustryRunStatus  `json:"status"`
	Picks         []IndustryFundPick `json:"picks"`
	Report        string             `json:"report"`
	Warnings      []string           `json:"warnings"`
	CreatedAt     time.Time          `json:"created_at"`
	CompletedAt   *time.Time         `json:"completed_at,omitempty"`
	ErrorMessage  string             `json:"error_message,omitempty"`
}

// IndustryFundPick is one recommended fund with its real metrics + AI rationale.
type IndustryFundPick struct {
	Code           string  `json:"code"`
	Name           string  `json:"name"`
	FundType       string  `json:"fund_type,omitempty"`
	Return1M       float64 `json:"return_1m,omitempty"`
	Return3M       float64 `json:"return_3m,omitempty"`
	Return6M       float64 `json:"return_6m,omitempty"`
	Return1Y       float64 `json:"return_1y,omitempty"`
	Manager        string  `json:"manager,omitempty"`
	ManagerStar    int     `json:"manager_star,omitempty"`
	RankInCategory int     `json:"rank_in_category,omitempty"`
	CategoryTotal  int     `json:"category_total,omitempty"`
	ScaleYi        float64 `json:"scale_yi,omitempty"`
	Score          float64 `json:"score"`
	Reason         string  `json:"reason"`
	RiskNote       string  `json:"risk_note"`
	Position       int     `json:"position"`
}

// IndustryCurationCandidate is an enriched candidate fed to scoring + the AI.
type IndustryCurationCandidate struct {
	Code           string  `json:"code"`
	Name           string  `json:"name"`
	FundType       string  `json:"fund_type,omitempty"`
	Return1M       float64 `json:"return_1m"`
	Return3M       float64 `json:"return_3m"`
	Return6M       float64 `json:"return_6m"`
	Return1Y       float64 `json:"return_1y"`
	Manager        string  `json:"manager,omitempty"`
	ManagerStar    int     `json:"manager_star,omitempty"`
	RankInCategory int     `json:"rank_in_category,omitempty"`
	CategoryTotal  int     `json:"category_total,omitempty"`
	ScaleYi        float64 `json:"scale_yi,omitempty"`
	Score          float64 `json:"score"`
}

// IndustryCurationInput is the AI request payload.
type IndustryCurationInput struct {
	Industry   Industry                    `json:"industry"`
	Candidates []IndustryCurationCandidate `json:"candidates"`
}

// IndustryCurationDraftPick is one AI-selected fund (code MUST be in the input).
type IndustryCurationDraftPick struct {
	Code     string `json:"code"`
	Reason   string `json:"reason"`
	RiskNote string `json:"risk_note"`
}

// IndustryCurationDraft is the AI's parsed JSON output.
type IndustryCurationDraft struct {
	Picks    []IndustryCurationDraftPick `json:"picks"`
	Report   string                      `json:"report"`
	Warnings []string                    `json:"warnings"`
}

// composite pre-rank weights — initial heuristics, tunable.
const (
	wIndustryReturn1Y = 0.35
	wIndustryReturn6M = 0.20
	wIndustryReturn3M = 0.15
	wIndustryPeerRank = 0.15
	wIndustryManager  = 0.10
	wIndustryScale    = 0.05
)

// ScoreCandidates computes a transparent composite score per candidate and
// returns a copy sorted by score descending. Factors are min-max normalized
// within the set; missing data contributes neutrally so it is not over-penalized.
func ScoreCandidates(cands []IndustryCurationCandidate) []IndustryCurationCandidate {
	n := len(cands)
	if n == 0 {
		return []IndustryCurationCandidate{}
	}
	r1y := make([]float64, n)
	r6m := make([]float64, n)
	r3m := make([]float64, n)
	for i, c := range cands {
		r1y[i] = c.Return1Y
		r6m[i] = c.Return6M
		r3m[i] = c.Return3M
	}
	n1y := normalizeFloats(r1y)
	n6m := normalizeFloats(r6m)
	n3m := normalizeFloats(r3m)

	out := make([]IndustryCurationCandidate, n)
	copy(out, cands)
	for i := range out {
		c := out[i]
		score := wIndustryReturn1Y*n1y[i] +
			wIndustryReturn6M*n6m[i] +
			wIndustryReturn3M*n3m[i] +
			wIndustryPeerRank*peerRankPercentile(c) +
			wIndustryManager*(float64(c.ManagerStar)/5) +
			wIndustryScale*scaleSanity(c.ScaleYi)
		out[i].Score = math.Round(score*10000) / 10000
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}

func normalizeFloats(values []float64) []float64 {
	out := make([]float64, len(values))
	if len(values) == 0 {
		return out
	}
	mn, mx := values[0], values[0]
	for _, v := range values {
		if v < mn {
			mn = v
		}
		if v > mx {
			mx = v
		}
	}
	if mx == mn {
		for i := range out {
			out[i] = 0.5
		}
		return out
	}
	for i, v := range values {
		out[i] = (v - mn) / (mx - mn)
	}
	return out
}

func peerRankPercentile(c IndustryCurationCandidate) float64 {
	if c.CategoryTotal <= 0 || c.RankInCategory <= 0 {
		return 0
	}
	pct := 1 - float64(c.RankInCategory-1)/float64(c.CategoryTotal)
	if pct < 0 {
		return 0
	}
	if pct > 1 {
		return 1
	}
	return pct
}

func scaleSanity(scaleYi float64) float64 {
	switch {
	case scaleYi <= 0:
		return 0.5 // 未知，按中性处理
	case scaleYi < 0.5:
		return 0.3 // 迷你基金，清盘风险
	case scaleYi <= 100:
		return 1.0 // 健康规模
	default:
		return 0.6 // 规模过大
	}
}

// BuildIndustryPicks maps the AI draft back onto the scored candidates,
// dropping any code not in the shortlist (no invented funds) and de-duping.
// Returns the picks (in AI order) and warnings for anything dropped.
func BuildIndustryPicks(candidates []IndustryCurationCandidate, draft IndustryCurationDraft) ([]IndustryFundPick, []string) {
	byCode := make(map[string]IndustryCurationCandidate, len(candidates))
	for _, c := range candidates {
		byCode[NormalizeCode(c.Code)] = c
	}
	picks := []IndustryFundPick{}
	warnings := []string{}
	seen := map[string]bool{}
	for _, dp := range draft.Picks {
		code := NormalizeCode(dp.Code)
		if code == "" {
			warnings = append(warnings, "AI 返回了空代码，已忽略")
			continue
		}
		c, ok := byCode[code]
		if !ok {
			warnings = append(warnings, fmt.Sprintf("AI 推荐的 %s 不在候选名单中，已忽略", code))
			continue
		}
		if seen[code] {
			continue
		}
		seen[code] = true
		picks = append(picks, IndustryFundPick{
			Code: code, Name: c.Name, FundType: c.FundType,
			Return1M: c.Return1M, Return3M: c.Return3M, Return6M: c.Return6M, Return1Y: c.Return1Y,
			Manager: c.Manager, ManagerStar: c.ManagerStar, RankInCategory: c.RankInCategory,
			CategoryTotal: c.CategoryTotal, ScaleYi: c.ScaleYi, Score: c.Score,
			Reason: dp.Reason, RiskNote: dp.RiskNote, Position: len(picks),
		})
	}
	return picks, warnings
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/domain/ -run 'TestIndustries|TestFindIndustry'`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/domain/industry_fund.go backend/internal/domain/industry_fund_test.go
git commit -m "feat(domain): industry registry, run/pick types, pre-rank scoring, draft mapping"
```

---

## Task 3: 领域层 — 初排评分测试

**Files:**
- Test: `backend/internal/domain/industry_fund_test.go`（追加）

- [ ] **Step 1: Write the failing test**（追加到现有测试文件末尾）
```go
func TestScoreCandidatesOrdersByCompositeScore(t *testing.T) {
	cands := []IndustryCurationCandidate{
		{Code: "low", Return1Y: -20, Return6M: -10, Return3M: -5, RankInCategory: 90, CategoryTotal: 100, ManagerStar: 1, ScaleYi: 0.2},
		{Code: "high", Return1Y: 50, Return6M: 30, Return3M: 15, RankInCategory: 1, CategoryTotal: 100, ManagerStar: 5, ScaleYi: 10},
		{Code: "mid", Return1Y: 10, Return6M: 5, Return3M: 2, RankInCategory: 50, CategoryTotal: 100, ManagerStar: 3, ScaleYi: 50},
	}
	scored := ScoreCandidates(cands)
	if len(scored) != 3 {
		t.Fatalf("expected 3, got %d", len(scored))
	}
	if scored[0].Code != "high" || scored[1].Code != "mid" || scored[2].Code != "low" {
		t.Fatalf("unexpected order: %s,%s,%s", scored[0].Code, scored[1].Code, scored[2].Code)
	}
	if !(scored[0].Score > scored[1].Score && scored[1].Score > scored[2].Score) {
		t.Fatalf("scores not strictly descending: %v", []float64{scored[0].Score, scored[1].Score, scored[2].Score})
	}
}

func TestScoreCandidatesEmptyAndMissingData(t *testing.T) {
	if got := ScoreCandidates(nil); len(got) != 0 {
		t.Fatalf("expected empty for nil, got %d", len(got))
	}
	// All-zero / missing data must not panic and yields a finite score.
	scored := ScoreCandidates([]IndustryCurationCandidate{{Code: "x"}})
	if len(scored) != 1 {
		t.Fatalf("expected 1, got %d", len(scored))
	}
}

func TestBuildIndustryPicksWhitelistsCodes(t *testing.T) {
	cands := []IndustryCurationCandidate{
		{Code: "161725", Name: "白酒A", Score: 0.9},
		{Code: "110011", Name: "基金B", Score: 0.5},
	}
	draft := IndustryCurationDraft{
		Picks: []IndustryCurationDraftPick{
			{Code: "161725", Reason: "龙头", RiskNote: "单一行业波动"},
			{Code: "999999", Reason: "编造", RiskNote: "x"}, // 名单外，应剔除
			{Code: "", Reason: "空", RiskNote: "y"},          // 空，应剔除
		},
		Report: "报告",
	}
	picks, warnings := BuildIndustryPicks(cands, draft)
	if len(picks) != 1 || picks[0].Code != "161725" || picks[0].Name != "白酒A" || picks[0].Position != 0 {
		t.Fatalf("unexpected picks: %+v", picks)
	}
	if len(warnings) != 2 {
		t.Fatalf("expected 2 warnings, got %d: %v", len(warnings), warnings)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/domain/ -run 'TestScoreCandidates|TestBuildIndustryPicks'`
Expected: PASS（实现已在 Task 2 写好）— 若 FAIL 则修正 Task 2 的实现后再继续。

> 注：本任务的测试验证 Task 2 已实现的纯函数；若 Task 2、3 由不同 worker 接力，本任务确保评分/映射行为被锁定。

- [ ] **Step 3: （无新增实现）**

- [ ] **Step 4: Run full domain package**

Run: `go test ./internal/domain/`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/domain/industry_fund_test.go
git commit -m "test(domain): lock pre-rank scoring + draft whitelist mapping behavior"
```

---

## Task 4: AI 精选结构化器

**Files:**
- Create: `backend/internal/infrastructure/ai/industry_fund_structurer.go`
- Test: `backend/internal/infrastructure/ai/industry_fund_structurer_test.go`

- [ ] **Step 1: Write the failing test**

`backend/internal/infrastructure/ai/industry_fund_structurer_test.go`:
```go
package ai

import (
	"context"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

type fakeIndustryGenerator struct {
	response string
	system   string
	user     string
}

func (f *fakeIndustryGenerator) GenerateText(_ context.Context, systemPrompt, userPrompt string, _ domain.AIConfig) (string, error) {
	f.system = systemPrompt
	f.user = userPrompt
	return f.response, nil
}

func TestIndustryFundStructurerParsesStrictJSON(t *testing.T) {
	gen := &fakeIndustryGenerator{response: `{"picks":[{"code":"161725","reason":"白酒龙头集中","risk_note":"单一行业波动"}],"report":"# 报告","warnings":["仅供研究"]}`}
	structurer := NewIndustryFundStructurerWithGenerator(gen)
	draft, err := structurer.CurateFunds(context.Background(), domain.IndustryCurationInput{
		Industry:   domain.Industry{Key: "baijiu", Label: "食品饮料/白酒"},
		Candidates: []domain.IndustryCurationCandidate{{Code: "161725", Name: "招商中证白酒指数C"}},
	}, domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, APIKey: "k", BaseURL: "http://x"})
	if err != nil {
		t.Fatalf("CurateFunds: %v", err)
	}
	if len(draft.Picks) != 1 || draft.Picks[0].Code != "161725" || draft.Report != "# 报告" {
		t.Fatalf("unexpected draft: %+v", draft)
	}
	if !strings.Contains(gen.system, "只输出 JSON") {
		t.Fatalf("system prompt missing JSON constraint: %q", gen.system)
	}
	if !strings.Contains(gen.user, "只能从") || !strings.Contains(gen.user, "code") {
		t.Fatalf("user prompt missing whitelist constraint: %q", gen.user)
	}
}

func TestIndustryFundStructurerRejectsBadJSON(t *testing.T) {
	structurer := NewIndustryFundStructurerWithGenerator(&fakeIndustryGenerator{response: "not json"})
	if _, err := structurer.CurateFunds(context.Background(), domain.IndustryCurationInput{}, domain.AIConfig{}); err == nil {
		t.Fatal("expected parse error, got nil")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/infrastructure/ai/ -run TestIndustryFundStructurer`
Expected: FAIL（`NewIndustryFundStructurerWithGenerator` 未定义）

- [ ] **Step 3: Write the implementation**

`backend/internal/infrastructure/ai/industry_fund_structurer.go`:
```go
package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"market-backend/internal/domain"
)

type IndustryFundStructurer struct {
	generator TextGenerator
}

func NewIndustryFundStructurer() IndustryFundStructurer {
	return NewIndustryFundStructurerWithGenerator(NewAnalyzerDispatcher())
}

func NewIndustryFundStructurerWithGenerator(generator TextGenerator) IndustryFundStructurer {
	return IndustryFundStructurer{generator: generator}
}

func (s IndustryFundStructurer) CurateFunds(ctx context.Context, in domain.IndustryCurationInput, config domain.AIConfig) (domain.IndustryCurationDraft, error) {
	systemPrompt := `你是一个谨慎的基金研究助手。只输出 JSON 对象，不要输出 Markdown、解释或代码块。`
	userPrompt := buildIndustryCurationUserPrompt(in)
	text, err := s.generator.GenerateText(ctx, systemPrompt, userPrompt, config)
	if err != nil {
		return domain.IndustryCurationDraft{}, err
	}
	var draft domain.IndustryCurationDraft
	if err := json.Unmarshal([]byte(strings.TrimSpace(text)), &draft); err != nil {
		return domain.IndustryCurationDraft{}, fmt.Errorf("parse industry curation JSON: %w", err)
	}
	return draft, nil
}

func buildIndustryCurationUserPrompt(in domain.IndustryCurationInput) string {
	payload, _ := json.MarshalIndent(in, "", "  ")
	return `请从给定候选基金中，为「` + in.Industry.Label + `」行业精选 5 到 8 只优秀的基金。
约束：
1. 只能从 candidates 列表里挑选，code 必须与候选完全一致，不得编造或改写代码；
2. 输出字段必须为 picks, report, warnings；
3. picks 每项字段为 code, reason, risk_note；reason 说明为何优秀，risk_note 给出风险提示；
4. 结合候选的区间收益、同类排名、基金经理、规模综合判断，不要只看单期收益；
5. report 为整体说明（Markdown），结尾必须包含固定免责声明：本结果由 AI 生成，仅供研究参考，不构成投资建议，市场数据可能延迟或不完整；
6. 不得承诺收益，必须保留风险提示。

输入:
` + string(payload)
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/infrastructure/ai/ -run TestIndustryFundStructurer`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/infrastructure/ai/industry_fund_structurer.go backend/internal/infrastructure/ai/industry_fund_structurer_test.go
git commit -m "feat(ai): industry fund curation structurer with strict JSON contract"
```

---

## Task 5: marketdata 主题搜索

**Files:**
- Modify: `backend/internal/infrastructure/marketdata/fund_searcher.go`
- Test: `backend/internal/infrastructure/marketdata/fund_searcher_test.go`（追加）

- [ ] **Step 1: Write the failing test**（追加到文件末尾）
```go
func TestParseThemeCandidates(t *testing.T) {
	body := []byte(`{"Datas":[{"CODE":"161725","NAME":"招商中证白酒指数C"},{"CODE":"","NAME":"忽略空代码"},{"CODE":"110011","NAME":"易方达优质精选"}]}`)
	out, err := parseThemeCandidates(body)
	if err != nil {
		t.Fatalf("parseThemeCandidates: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(out))
	}
	if out[0].Code != "161725" || out[0].Name != "招商中证白酒指数C" || out[0].Source != "EastMoney" {
		t.Fatalf("unexpected first candidate: %+v", out[0])
	}
}

func TestParseThemeCandidatesBadJSON(t *testing.T) {
	if _, err := parseThemeCandidates([]byte("nope")); err == nil {
		t.Fatal("expected error for bad JSON")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/infrastructure/marketdata/ -run TestParseThemeCandidates`
Expected: FAIL（`parseThemeCandidates` 未定义）

- [ ] **Step 3: Write the implementation**（在 `fund_searcher.go` 末尾追加；`json`、`strings`、`url` 已在该文件 import）
```go
// SearchTheme returns funds whose name matches a theme keyword, without the
// name-similarity filtering Match applies. Used to build an industry pool.
func (s FundSearcher) SearchTheme(ctx context.Context, keyword string) ([]domain.FundMatchCandidate, error) {
	query := strings.TrimSpace(keyword)
	if query == "" {
		return []domain.FundMatchCandidate{}, nil
	}
	endpoint := "https://fundsuggest.eastmoney.com/FundSearch/api/FundSearchAPI.ashx?m=1&key=" + url.QueryEscape(query)
	resp, err := s.client.R().SetContext(ctx).Get(endpoint)
	if err != nil {
		return nil, fmt.Errorf("EastMoney theme search failed: %w", err)
	}
	if resp.StatusCode() >= httpStatusBadRequest {
		return nil, fmt.Errorf("EastMoney theme search returned status %d", resp.StatusCode())
	}
	return parseThemeCandidates(resp.Body())
}

func parseThemeCandidates(body []byte) ([]domain.FundMatchCandidate, error) {
	var data eastMoneyFundSearchResponse
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, fmt.Errorf("EastMoney theme search parse failed: %w", err)
	}
	out := make([]domain.FundMatchCandidate, 0, len(data.Datas))
	for _, item := range data.Datas {
		code := strings.TrimSpace(item.Code)
		if code == "" {
			continue
		}
		out = append(out, domain.FundMatchCandidate{Code: code, Name: item.Name, Source: "EastMoney", Confidence: 1})
	}
	return out, nil
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/infrastructure/marketdata/ -run TestParseThemeCandidates`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/infrastructure/marketdata/fund_searcher.go backend/internal/infrastructure/marketdata/fund_searcher_test.go
git commit -m "feat(marketdata): SearchTheme for industry candidate pools"
```

---

## Task 6: 运行仓储

**Files:**
- Create: `backend/internal/infrastructure/repository/industry_run_repo.go`
- Test: `backend/internal/infrastructure/repository/industry_run_repo_test.go`

- [ ] **Step 1: Write the failing test**

`backend/internal/infrastructure/repository/industry_run_repo_test.go`:
```go
package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newIndustryTestDB(t *testing.T) *IndustryRunRepository {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	// satisfy the FK to app_user(id); columns per migrations 009+010
	if _, err := conn.ExecContext(context.Background(),
		`INSERT INTO app_user (id, name, password_hash, role, created_at, updated_at) VALUES (?, ?, 'h', 'user', 0, 0)`,
		"u1", "u1"); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	return NewIndustryRunRepository(conn)
}

func TestIndustryRunCompleteAndGet(t *testing.T) {
	repo := newIndustryTestDB(t)
	ctx := context.Background()
	ind := domain.Industry{Key: "baijiu", Label: "食品饮料/白酒"}
	id, err := repo.Create(ctx, "u1", ind)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	run := domain.IndustryFundRun{
		Report:   "报告",
		Warnings: []string{"仅供研究"},
		Picks: []domain.IndustryFundPick{
			{Code: "161725", Name: "白酒A", Return1Y: 12.3, Score: 0.91, Reason: "龙头", RiskNote: "波动", Position: 0},
		},
	}
	if err := repo.Complete(ctx, id, run); err != nil {
		t.Fatalf("complete: %v", err)
	}
	got, err := repo.Get(ctx, "u1", id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Status != domain.IndustryRunCompleted || got.IndustryKey != "baijiu" || got.Report != "报告" {
		t.Fatalf("unexpected run: %+v", got)
	}
	if len(got.Picks) != 1 || got.Picks[0].Code != "161725" || got.Picks[0].Score != 0.91 {
		t.Fatalf("unexpected picks: %+v", got.Picks)
	}
	if len(got.Warnings) != 1 {
		t.Fatalf("unexpected warnings: %+v", got.Warnings)
	}
}

func TestIndustryRunFailAndUserIsolationAndList(t *testing.T) {
	repo := newIndustryTestDB(t)
	ctx := context.Background()
	id, _ := repo.Create(ctx, "u1", domain.Industry{Key: "keji", Label: "科技/TMT"})
	if err := repo.Fail(ctx, id, "该行业暂未找到候选基金"); err != nil {
		t.Fatalf("fail: %v", err)
	}
	got, err := repo.Get(ctx, "u1", id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Status != domain.IndustryRunFailed || got.ErrorMessage == "" {
		t.Fatalf("expected failed with message, got %+v", got)
	}
	if _, err := repo.Get(ctx, "other-user", id); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound for other user, got %v", err)
	}
	summaries, err := repo.ListRecent(ctx, "u1", 10)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(summaries) != 1 || summaries[0].IndustryKey != "keji" {
		t.Fatalf("unexpected summaries: %+v", summaries)
	}
}
```

> 若 `app_user` 列名与本测试的 INSERT 不符，按 `migrations/009_users_and_sessions.sql` 的实际列调整（保证 `id` 有值即可满足 FK）。

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/infrastructure/repository/ -run TestIndustryRun`
Expected: FAIL（`NewIndustryRunRepository` 未定义）

- [ ] **Step 3: Write the implementation**

`backend/internal/infrastructure/repository/industry_run_repo.go`:
```go
package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"market-backend/internal/domain"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type IndustryRunRepository struct {
	db *sqlx.DB
}

func NewIndustryRunRepository(conn *sqlx.DB) *IndustryRunRepository {
	return &IndustryRunRepository{db: conn}
}

const industryRunColumns = `industry_recommendation_run_id, industry_key, industry_label, status, report_md, warnings_json, created_at, completed_at, error_message`

type IndustryRunSummary struct {
	ID            string                   `json:"id"`
	IndustryKey   string                   `json:"industry_key"`
	IndustryLabel string                   `json:"industry_label"`
	Status        domain.IndustryRunStatus `json:"status"`
	PicksCount    int                      `json:"picks_count"`
	WarningsCount int                      `json:"warnings_count"`
	CreatedAt     time.Time                `json:"created_at"`
	CompletedAt   *time.Time               `json:"completed_at,omitempty"`
	ErrorMessage  string                   `json:"error_message"`
}

func (r *IndustryRunRepository) Create(ctx context.Context, userID string, industry domain.Industry) (string, error) {
	id := uuid.NewString()
	now := time.Now().Unix()
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO industry_recommendation_run
		  (industry_recommendation_run_id, user_id, industry_key, industry_label, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		id, userID, industry.Key, industry.Label, string(domain.IndustryRunRunning), now); err != nil {
		return "", fmt.Errorf("industry run create: %w", err)
	}
	return id, nil
}

func (r *IndustryRunRepository) Complete(ctx context.Context, id string, run domain.IndustryFundRun) error {
	warnings, _ := json.Marshal(orEmptySlice(run.Warnings))
	now := time.Now().Unix()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("industry run complete: begin: %w", err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		UPDATE industry_recommendation_run
		SET status = ?, report_md = ?, warnings_json = ?, completed_at = ?, error_message = ''
		WHERE industry_recommendation_run_id = ?`,
		string(domain.IndustryRunCompleted), run.Report, string(warnings), now, id)
	if err != nil {
		return fmt.Errorf("industry run complete: update: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if err := replaceIndustryPicks(ctx, tx, id, run.Picks); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *IndustryRunRepository) Fail(ctx context.Context, id, message string) error {
	now := time.Now().Unix()
	res, err := r.db.ExecContext(ctx,
		`UPDATE industry_recommendation_run SET status = ?, completed_at = ?, error_message = ? WHERE industry_recommendation_run_id = ?`,
		string(domain.IndustryRunFailed), now, message, id)
	if err != nil {
		return fmt.Errorf("industry run fail: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *IndustryRunRepository) Get(ctx context.Context, userID, id string) (domain.IndustryFundRun, error) {
	var row industryRunRow
	err := r.db.GetContext(ctx, &row,
		`SELECT `+industryRunColumns+` FROM industry_recommendation_run WHERE industry_recommendation_run_id = ? AND user_id = ?`, id, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.IndustryFundRun{}, ErrNotFound
	}
	if err != nil {
		return domain.IndustryFundRun{}, fmt.Errorf("industry run get: %w", err)
	}
	run := rowToIndustryRun(row)
	picks, err := r.picksFor(ctx, id)
	if err != nil {
		return domain.IndustryFundRun{}, err
	}
	run.Picks = picks
	return run, nil
}

func (r *IndustryRunRepository) ListRecent(ctx context.Context, userID string, limit int) ([]IndustryRunSummary, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows []industryRunRow
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT `+industryRunColumns+` FROM industry_recommendation_run WHERE user_id = ? ORDER BY created_at DESC LIMIT ?`, userID, limit); err != nil {
		return nil, fmt.Errorf("industry run list: %w", err)
	}
	out := make([]IndustryRunSummary, 0, len(rows))
	for _, row := range rows {
		run := rowToIndustryRun(row)
		picksCount := 0
		_ = r.db.GetContext(ctx, &picksCount, `SELECT COUNT(*) FROM industry_recommendation_pick WHERE industry_recommendation_run_id = ?`, run.ID)
		out = append(out, IndustryRunSummary{
			ID: run.ID, IndustryKey: run.IndustryKey, IndustryLabel: run.IndustryLabel, Status: run.Status,
			PicksCount: picksCount, WarningsCount: len(run.Warnings), CreatedAt: run.CreatedAt,
			CompletedAt: run.CompletedAt, ErrorMessage: run.ErrorMessage,
		})
	}
	return out, nil
}

type industryRunRow struct {
	ID            string        `db:"industry_recommendation_run_id"`
	IndustryKey   string        `db:"industry_key"`
	IndustryLabel string        `db:"industry_label"`
	Status        string        `db:"status"`
	ReportMD      string        `db:"report_md"`
	WarningsJSON  string        `db:"warnings_json"`
	CreatedAt     int64         `db:"created_at"`
	CompletedAt   sql.NullInt64 `db:"completed_at"`
	ErrorMessage  string        `db:"error_message"`
}

func rowToIndustryRun(row industryRunRow) domain.IndustryFundRun {
	run := domain.IndustryFundRun{
		ID: row.ID, IndustryKey: row.IndustryKey, IndustryLabel: row.IndustryLabel,
		Status: domain.IndustryRunStatus(row.Status), Report: row.ReportMD,
		CreatedAt: time.Unix(row.CreatedAt, 0).UTC(), ErrorMessage: row.ErrorMessage,
	}
	if row.CompletedAt.Valid {
		t := time.Unix(row.CompletedAt.Int64, 0).UTC()
		run.CompletedAt = &t
	}
	_ = json.Unmarshal([]byte(row.WarningsJSON), &run.Warnings)
	return run
}

func replaceIndustryPicks(ctx context.Context, tx *sqlx.Tx, runID string, picks []domain.IndustryFundPick) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM industry_recommendation_pick WHERE industry_recommendation_run_id = ?`, runID); err != nil {
		return fmt.Errorf("industry picks clear: %w", err)
	}
	for i, p := range picks {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO industry_recommendation_pick
			  (industry_recommendation_run_id, code, name, fund_type, return_1m, return_3m, return_6m, return_1y,
			   manager, manager_star, rank_in_category, category_total, scale_yi, score, reason, risk_note, position)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			runID, p.Code, p.Name, p.FundType, p.Return1M, p.Return3M, p.Return6M, p.Return1Y,
			p.Manager, p.ManagerStar, p.RankInCategory, p.CategoryTotal, p.ScaleYi, p.Score, p.Reason, p.RiskNote, i); err != nil {
			return fmt.Errorf("industry pick insert: %w", err)
		}
	}
	return nil
}

func (r *IndustryRunRepository) picksFor(ctx context.Context, runID string) ([]domain.IndustryFundPick, error) {
	type row struct {
		Code           string  `db:"code"`
		Name           string  `db:"name"`
		FundType       string  `db:"fund_type"`
		Return1M       float64 `db:"return_1m"`
		Return3M       float64 `db:"return_3m"`
		Return6M       float64 `db:"return_6m"`
		Return1Y       float64 `db:"return_1y"`
		Manager        string  `db:"manager"`
		ManagerStar    int     `db:"manager_star"`
		RankInCategory int     `db:"rank_in_category"`
		CategoryTotal  int     `db:"category_total"`
		ScaleYi        float64 `db:"scale_yi"`
		Score          float64 `db:"score"`
		Reason         string  `db:"reason"`
		RiskNote       string  `db:"risk_note"`
		Position       int     `db:"position"`
	}
	var rows []row
	if err := r.db.SelectContext(ctx, &rows, `
		SELECT code, name, fund_type, return_1m, return_3m, return_6m, return_1y,
		       manager, manager_star, rank_in_category, category_total, scale_yi, score, reason, risk_note, position
		FROM industry_recommendation_pick WHERE industry_recommendation_run_id = ? ORDER BY position`, runID); err != nil {
		return nil, fmt.Errorf("industry picks: %w", err)
	}
	out := make([]domain.IndustryFundPick, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.IndustryFundPick{
			Code: row.Code, Name: row.Name, FundType: row.FundType,
			Return1M: row.Return1M, Return3M: row.Return3M, Return6M: row.Return6M, Return1Y: row.Return1Y,
			Manager: row.Manager, ManagerStar: row.ManagerStar, RankInCategory: row.RankInCategory,
			CategoryTotal: row.CategoryTotal, ScaleYi: row.ScaleYi, Score: row.Score,
			Reason: row.Reason, RiskNote: row.RiskNote, Position: row.Position,
		})
	}
	return out, nil
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/infrastructure/repository/ -run TestIndustryRun`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/infrastructure/repository/industry_run_repo.go backend/internal/infrastructure/repository/industry_run_repo_test.go
git commit -m "feat(repository): industry recommendation run repository"
```

---

## Task 7: 应用服务（编排）

**Files:**
- Create: `backend/internal/application/industry_fund_service.go`
- Test: `backend/internal/application/industry_fund_service_test.go`

- [ ] **Step 1: Write the failing test**

`backend/internal/application/industry_fund_service_test.go`:
```go
package application

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeCandidateSource struct{ byKeyword map[string][]domain.FundMatchCandidate }

func (f *fakeCandidateSource) SearchTheme(_ context.Context, keyword string) ([]domain.FundMatchCandidate, error) {
	return f.byKeyword[keyword], nil
}

type fakeIndustryQuotes struct{ byCode map[string]domain.AssetQuote }

func (f *fakeIndustryQuotes) Quote(_ context.Context, code, _ string) (domain.AssetQuote, error) {
	q, ok := f.byCode[code]
	if !ok {
		return domain.AssetQuote{}, ErrPortfolioNotFound // any error; service drops it
	}
	return q, nil
}

type fakeIndustryAI struct{ draft domain.IndustryCurationDraft }

func (f *fakeIndustryAI) CurateFunds(_ context.Context, _ domain.IndustryCurationInput, _ domain.AIConfig) (domain.IndustryCurationDraft, error) {
	return f.draft, nil
}

type fakeIndustryConfig struct{}

func (fakeIndustryConfig) GetAIConfig(_ context.Context, _ string) (domain.AIConfig, error) {
	return domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, APIKey: "k", BaseURL: "http://x", ModelName: "m"}, nil
}

type fakeIndustryRuns struct {
	store map[string]domain.IndustryFundRun
}

func newFakeIndustryRuns() *fakeIndustryRuns {
	return &fakeIndustryRuns{store: map[string]domain.IndustryFundRun{}}
}
func (f *fakeIndustryRuns) Create(_ context.Context, _ string, ind domain.Industry) (string, error) {
	f.store["ir1"] = domain.IndustryFundRun{ID: "ir1", IndustryKey: ind.Key, IndustryLabel: ind.Label, Status: domain.IndustryRunRunning}
	return "ir1", nil
}
func (f *fakeIndustryRuns) Complete(_ context.Context, id string, run domain.IndustryFundRun) error {
	run.ID = id
	run.Status = domain.IndustryRunCompleted
	f.store[id] = run
	return nil
}
func (f *fakeIndustryRuns) Fail(_ context.Context, id, msg string) error {
	run := f.store[id]
	run.Status = domain.IndustryRunFailed
	run.ErrorMessage = msg
	f.store[id] = run
	return nil
}
func (f *fakeIndustryRuns) Get(_ context.Context, _, id string) (domain.IndustryFundRun, error) {
	return f.store[id], nil
}
func (f *fakeIndustryRuns) ListRecent(_ context.Context, _ string, _ int) ([]repository.IndustryRunSummary, error) {
	return nil, nil
}

func newServiceForTest(ai *fakeIndustryAI, runs *fakeIndustryRuns) *IndustryFundService {
	// baijiu keywords: 白酒, 食品, 饮料
	cands := &fakeCandidateSource{byKeyword: map[string][]domain.FundMatchCandidate{
		"白酒": {{Code: "161725"}, {Code: "110011"}},
		"食品": {{Code: "161725"}}, // duplicate code, must dedupe
	}}
	quotes := &fakeIndustryQuotes{byCode: map[string]domain.AssetQuote{
		"161725": {Code: "161725", Name: "白酒A", Performance: &domain.FundPerformance{Return1Y: 20}, Profile: &domain.FundProfile{Manager: "甲", ManagerStar: 5, RankInCategory: 1, CategoryTotal: 100, ScaleYi: 10}},
		"110011": {Code: "110011", Name: "基金B", Performance: &domain.FundPerformance{Return1Y: 5}, Profile: &domain.FundProfile{ManagerStar: 3, RankInCategory: 50, CategoryTotal: 100, ScaleYi: 50}},
	}}
	return NewIndustryFundService(IndustryFundServiceArgs{
		Candidates: cands, Quotes: quotes, AI: ai, Runs: runs, Config: fakeIndustryConfig{},
	})
}

func TestIndustryServiceGenerateHappyPath(t *testing.T) {
	runs := newFakeIndustryRuns()
	ai := &fakeIndustryAI{draft: domain.IndustryCurationDraft{
		Picks:  []domain.IndustryCurationDraftPick{{Code: "161725", Reason: "龙头", RiskNote: "波动"}},
		Report: "报告",
	}}
	svc := newServiceForTest(ai, runs)
	id, err := svc.Generate(context.Background(), "u1", "baijiu")
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	run := runs.store[id]
	if run.Status != domain.IndustryRunCompleted {
		t.Fatalf("expected completed, got %s (%s)", run.Status, run.ErrorMessage)
	}
	if len(run.Picks) != 1 || run.Picks[0].Code != "161725" || run.Picks[0].Name != "白酒A" {
		t.Fatalf("unexpected picks: %+v", run.Picks)
	}
}

func TestIndustryServiceUnknownIndustry(t *testing.T) {
	svc := newServiceForTest(&fakeIndustryAI{}, newFakeIndustryRuns())
	if _, err := svc.Generate(context.Background(), "u1", "nope"); err == nil {
		t.Fatal("expected ErrInvalidIndustry")
	}
}

func TestIndustryServiceAIInvalidPickFailsRun(t *testing.T) {
	runs := newFakeIndustryRuns()
	ai := &fakeIndustryAI{draft: domain.IndustryCurationDraft{
		Picks: []domain.IndustryCurationDraftPick{{Code: "999999", Reason: "编造", RiskNote: "x"}},
	}}
	svc := newServiceForTest(ai, runs)
	id, err := svc.Generate(context.Background(), "u1", "baijiu")
	if err == nil {
		t.Fatal("expected error when no valid picks")
	}
	if runs.store[id].Status != domain.IndustryRunFailed {
		t.Fatalf("expected failed run, got %s", runs.store[id].Status)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/application/ -run TestIndustryService`
Expected: FAIL（`NewIndustryFundService` 未定义）

- [ ] **Step 3: Write the implementation**

`backend/internal/application/industry_fund_service.go`:
```go
package application

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

const (
	industryMaxCandidates     = 25
	industryEnrichLimit       = 15
	industryEnrichConcurrency = 5
	industryShortlistLimit    = 12
	industryCacheFreshnessSec = 6 * 60 * 60
)

type IndustryCandidateSource interface {
	SearchTheme(ctx context.Context, keyword string) ([]domain.FundMatchCandidate, error)
}

type IndustryQuoteProvider interface {
	Quote(ctx context.Context, code string, tushareToken string) (domain.AssetQuote, error)
}

// IndustryQuoteCache is optional (nil-safe). It reuses the market data cache so
// repeated/overlapping industry queries don't refetch every fund from EastMoney.
type IndustryQuoteCache interface {
	RecentByCode(ctx context.Context, code string, limit int) ([]repository.CachedQuote, error)
	Put(ctx context.Context, quote domain.AssetQuote, observedAt int64) error
}

type IndustryFundAI interface {
	CurateFunds(ctx context.Context, in domain.IndustryCurationInput, config domain.AIConfig) (domain.IndustryCurationDraft, error)
}

type IndustryAIConfigSource interface {
	GetAIConfig(ctx context.Context, userID string) (domain.AIConfig, error)
}

type IndustryRunRepo interface {
	Create(ctx context.Context, userID string, industry domain.Industry) (string, error)
	Complete(ctx context.Context, id string, run domain.IndustryFundRun) error
	Fail(ctx context.Context, id, message string) error
	Get(ctx context.Context, userID, id string) (domain.IndustryFundRun, error)
	ListRecent(ctx context.Context, userID string, limit int) ([]repository.IndustryRunSummary, error)
}

type IndustryFundServiceArgs struct {
	Candidates IndustryCandidateSource
	Quotes     IndustryQuoteProvider
	Cache      IndustryQuoteCache // optional
	AI         IndustryFundAI
	Runs       IndustryRunRepo
	Config     IndustryAIConfigSource
	Now        func() time.Time
}

type IndustryFundService struct {
	candidates IndustryCandidateSource
	quotes     IndustryQuoteProvider
	cache      IndustryQuoteCache
	ai         IndustryFundAI
	runs       IndustryRunRepo
	config     IndustryAIConfigSource
	now        func() time.Time
}

func NewIndustryFundService(args IndustryFundServiceArgs) *IndustryFundService {
	now := args.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &IndustryFundService{
		candidates: args.Candidates, quotes: args.Quotes, cache: args.Cache,
		ai: args.AI, runs: args.Runs, config: args.Config, now: now,
	}
}

func (s *IndustryFundService) Generate(ctx context.Context, userID, industryKey string) (string, error) {
	industry, ok := domain.FindIndustry(industryKey)
	if !ok {
		return "", fmt.Errorf("%w: %q", domain.ErrInvalidIndustry, industryKey)
	}
	aiConfig, err := s.config.GetAIConfig(ctx, userID)
	if err != nil {
		return "", err
	}
	if err := aiConfig.Validate(); err != nil {
		return "", err
	}
	runID, err := s.runs.Create(ctx, userID, industry)
	if err != nil {
		return "", err
	}
	run, err := s.buildRun(ctx, industry, aiConfig)
	if err != nil {
		if failErr := s.runs.Fail(ctx, runID, err.Error()); failErr != nil {
			return runID, errors.Join(err, failErr)
		}
		return runID, err
	}
	if err := s.runs.Complete(ctx, runID, run); err != nil {
		return runID, err
	}
	return runID, nil
}

func (s *IndustryFundService) Get(ctx context.Context, userID, id string) (domain.IndustryFundRun, error) {
	return s.runs.Get(ctx, userID, id)
}

func (s *IndustryFundService) ListRecent(ctx context.Context, userID string, limit int) ([]repository.IndustryRunSummary, error) {
	return s.runs.ListRecent(ctx, userID, limit)
}

func (s *IndustryFundService) buildRun(ctx context.Context, industry domain.Industry, aiConfig domain.AIConfig) (domain.IndustryFundRun, error) {
	codes := s.collectCandidates(ctx, industry)
	if len(codes) == 0 {
		return domain.IndustryFundRun{}, fmt.Errorf("该行业暂未找到候选基金，请稍后重试")
	}
	cands := s.enrich(ctx, codes[:min(len(codes), industryEnrichLimit)], aiConfig.TushareToken)
	if len(cands) == 0 {
		return domain.IndustryFundRun{}, fmt.Errorf("候选基金行情获取失败，请稍后重试")
	}
	scored := domain.ScoreCandidates(cands)
	if len(scored) > industryShortlistLimit {
		scored = scored[:industryShortlistLimit]
	}
	draft, err := s.ai.CurateFunds(ctx, domain.IndustryCurationInput{Industry: industry, Candidates: scored}, aiConfig)
	if err != nil {
		return domain.IndustryFundRun{}, err
	}
	picks, warnings := domain.BuildIndustryPicks(scored, draft)
	if len(picks) == 0 {
		return domain.IndustryFundRun{}, fmt.Errorf("AI 未返回有效的基金推荐")
	}
	allWarnings := append([]string{}, draft.Warnings...)
	allWarnings = append(allWarnings, warnings...)
	return domain.IndustryFundRun{
		IndustryKey: industry.Key, IndustryLabel: industry.Label,
		Status: domain.IndustryRunCompleted, Picks: picks, Report: draft.Report, Warnings: allWarnings,
	}, nil
}

func (s *IndustryFundService) collectCandidates(ctx context.Context, industry domain.Industry) []string {
	seen := map[string]bool{}
	order := []string{}
	for _, kw := range industry.Keywords {
		matches, err := s.candidates.SearchTheme(ctx, kw)
		if err != nil {
			continue
		}
		for _, m := range matches {
			code := domain.NormalizeCode(m.Code)
			if code == "" || seen[code] {
				continue
			}
			seen[code] = true
			order = append(order, code)
			if len(order) >= industryMaxCandidates {
				return order
			}
		}
	}
	return order
}

func (s *IndustryFundService) enrich(ctx context.Context, codes []string, tushareToken string) []domain.IndustryCurationCandidate {
	var mu sync.Mutex
	out := []domain.IndustryCurationCandidate{}
	sem := make(chan struct{}, industryEnrichConcurrency)
	var wg sync.WaitGroup
	for _, code := range codes {
		wg.Add(1)
		sem <- struct{}{}
		go func(code string) {
			defer wg.Done()
			defer func() { <-sem }()
			quote, err := s.quoteWithCache(ctx, code, tushareToken)
			if err != nil {
				return
			}
			c := candidateFromQuote(quote)
			if c.Code == "" {
				return
			}
			mu.Lock()
			out = append(out, c)
			mu.Unlock()
		}(code)
	}
	wg.Wait()
	return out
}

func (s *IndustryFundService) quoteWithCache(ctx context.Context, code, tushareToken string) (domain.AssetQuote, error) {
	if s.cache != nil {
		if rows, err := s.cache.RecentByCode(ctx, code, 1); err == nil && len(rows) > 0 {
			if s.now().Unix()-rows[0].ObservedAt <= industryCacheFreshnessSec {
				return rows[0].Quote, nil
			}
		}
	}
	quote, err := s.quotes.Quote(ctx, code, tushareToken)
	if err != nil {
		return domain.AssetQuote{}, err
	}
	if s.cache != nil {
		_ = s.cache.Put(ctx, quote, s.now().Unix())
	}
	return quote, nil
}

func candidateFromQuote(q domain.AssetQuote) domain.IndustryCurationCandidate {
	c := domain.IndustryCurationCandidate{Code: domain.NormalizeCode(q.Code), Name: q.Name, FundType: q.Type}
	if q.Performance != nil {
		c.Return1M = q.Performance.Return1M
		c.Return3M = q.Performance.Return3M
		c.Return6M = q.Performance.Return6M
		c.Return1Y = q.Performance.Return1Y
	}
	if q.Profile != nil {
		c.Manager = q.Profile.Manager
		c.ManagerStar = q.Profile.ManagerStar
		c.RankInCategory = q.Profile.RankInCategory
		c.CategoryTotal = q.Profile.CategoryTotal
		c.ScaleYi = q.Profile.ScaleYi
	}
	return c
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/application/ -run TestIndustryService`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/application/industry_fund_service.go backend/internal/application/industry_fund_service_test.go
git commit -m "feat(application): industry fund discovery orchestration service"
```

---

## Task 8: 任务类型接线

**Files:**
- Modify: `backend/internal/application/task/task.go`, `backend/internal/application/task/registry.go`
- Test: `backend/internal/application/task/registry_test.go`（追加）

- [ ] **Step 1: Write the failing test**（追加到 `registry_test.go` 末尾）
```go
func TestEnqueueIndustryRecommendationRuns(t *testing.T) {
	var gotIndustry, gotUser string
	r := testRegistry(t, Executors{
		IndustryRecommendation: func(_ context.Context, userID, industry string) (string, error) {
			gotUser = userID
			gotIndustry = industry
			return "irun-" + industry, nil
		},
	})
	id := r.Enqueue(Spec{Type: TypeIndustryRecommendation, UserID: "u-9", Industry: "baijiu", Label: "基金发现"})
	waitFor(t, func() bool { return r.get(id).Status == StatusSucceeded })
	if r.get(id).ResultRun != "irun-baijiu" {
		t.Fatalf("ResultRun = %q, want irun-baijiu", r.get(id).ResultRun)
	}
	if gotUser != "u-9" || gotIndustry != "baijiu" {
		t.Fatalf("executor got user=%q industry=%q", gotUser, gotIndustry)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/application/task/ -run TestEnqueueIndustryRecommendationRuns`
Expected: FAIL（`TypeIndustryRecommendation`、`Spec.Industry`、`Executors.IndustryRecommendation` 未定义）

- [ ] **Step 3: Write the implementation**

在 `backend/internal/application/task/task.go` 的常量块新增类型：
```go
const (
	TypeQuickAnalysis      Type = "quick_analysis"
	TypePortfolioAnalysis  Type = "portfolio_analysis"
	TypeRecommendation     Type = "recommendation"
	TypeIndustryRecommendation Type = "industry_recommendation"
)
```

在 `Spec` 结构体新增字段：
```go
type Spec struct {
	Type        Type
	Label       string
	UserID      string
	PortfolioID string
	Industry    string             // industry_recommendation only
	Quick       *QuickAnalysisSpec // quick_analysis only
}
```

在 `Executors` 结构体新增字段（放在 `Recommendation` 之后、`OnTerminal` 之前）：
```go
	IndustryRecommendation func(ctx context.Context, userID, industry string) (runID string, err error)
```

在 `backend/internal/application/task/registry.go` 的 `exec` switch 新增分支（在 `case TypeRecommendation:` 之后）：
```go
	case TypeIndustryRecommendation:
		return r.ex.IndustryRecommendation(ctx, spec.UserID, spec.Industry)
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/application/task/`
Expected: PASS（含既有用例）

- [ ] **Step 5: Commit**

```bash
git add backend/internal/application/task/task.go backend/internal/application/task/registry.go backend/internal/application/task/registry_test.go
git commit -m "feat(task): industry_recommendation task type + executor"
```

---

## Task 9: HTTP handler + 路由

**Files:**
- Create: `backend/internal/interfaces/http/handlers_industry.go`
- Modify: `backend/internal/interfaces/http/handlers_task.go`, `backend/internal/interfaces/http/router.go`
- Test: `backend/internal/interfaces/http/handlers_industry_test.go`

- [ ] **Step 1: Write the failing test**

`backend/internal/interfaces/http/handlers_industry_test.go`:
```go
package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/application/task"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakeIndustryUseCase struct{}

func (f *fakeIndustryUseCase) Get(_ context.Context, _, id string) (domain.IndustryFundRun, error) {
	return domain.IndustryFundRun{
		ID: id, IndustryKey: "baijiu", IndustryLabel: "食品饮料/白酒", Status: domain.IndustryRunCompleted,
		Picks: []domain.IndustryFundPick{{Code: "161725", Name: "招商中证白酒指数C", Reason: "龙头", Position: 0}},
	}, nil
}

func (f *fakeIndustryUseCase) ListRecent(_ context.Context, _ string, _ int) ([]repository.IndustryRunSummary, error) {
	return []repository.IndustryRunSummary{{ID: "ir1", IndustryKey: "baijiu", IndustryLabel: "食品饮料/白酒", Status: domain.IndustryRunCompleted, PicksCount: 1}}, nil
}

func TestIndustryHandlerIndustriesGetAndList(t *testing.T) {
	router := newTestRouter(RouterArgs{
		IndustryFundHandler: NewIndustryFundHandler(&fakeIndustryUseCase{}),
		AllowedOrigins:      []string{"http://localhost:5173"},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/industries", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "baijiu") {
		t.Fatalf("industries: code=%d body=%s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/industry-recommendation-runs", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: code=%d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/industry-recommendation-runs/ir1", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "161725") {
		t.Fatalf("get: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestEnqueueIndustryRecommendationValidatesIndustry(t *testing.T) {
	reg := task.New(task.Config{Workers: 1, Executors: task.Executors{}})
	router := newTestRouter(RouterArgs{
		TaskHandler:         NewTaskHandler(reg, nil),
		IndustryFundHandler: NewIndustryFundHandler(&fakeIndustryUseCase{}),
		AllowedOrigins:      []string{"http://localhost:5173"},
	})

	bad := httptest.NewRequest(http.MethodPost, "/api/industry-recommendations/async", strings.NewReader(`{"industry":"nope"}`))
	bad.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, bad)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown industry, got %d", rec.Code)
	}

	good := httptest.NewRequest(http.MethodPost, "/api/industry-recommendations/async", strings.NewReader(`{"industry":"baijiu"}`))
	good.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, good)
	if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), "task_id") {
		t.Fatalf("expected 202 with task_id, got %d body=%s", rec.Code, rec.Body.String())
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/interfaces/http/ -run 'TestIndustryHandler|TestEnqueueIndustryRecommendation'`
Expected: FAIL（`NewIndustryFundHandler`、`RouterArgs.IndustryFundHandler` 等未定义）

- [ ] **Step 3a: Write the handler**

`backend/internal/interfaces/http/handlers_industry.go`:
```go
package httpapi

import (
	"context"
	"errors"
	"net/http"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

type IndustryFundUseCase interface {
	Get(ctx context.Context, userID, id string) (domain.IndustryFundRun, error)
	ListRecent(ctx context.Context, userID string, limit int) ([]repository.IndustryRunSummary, error)
}

type IndustryFundHandler struct {
	useCase IndustryFundUseCase
}

func NewIndustryFundHandler(useCase IndustryFundUseCase) IndustryFundHandler {
	return IndustryFundHandler{useCase: useCase}
}

func (h IndustryFundHandler) ListIndustries(c *gin.Context) {
	industries := domain.Industries()
	out := make([]gin.H, 0, len(industries))
	for _, ind := range industries {
		out = append(out, gin.H{"key": ind.Key, "label": ind.Label})
	}
	c.JSON(http.StatusOK, gin.H{"industries": out})
}

func (h IndustryFundHandler) Get(c *gin.Context) {
	run, err := h.useCase.Get(c.Request.Context(), currentUserID(c), c.Param("id"))
	if err != nil {
		writeIndustryError(c, err)
		return
	}
	c.JSON(http.StatusOK, run)
}

func (h IndustryFundHandler) ListRecent(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 50)
	runs, err := h.useCase.ListRecent(c.Request.Context(), currentUserID(c), limit)
	if err != nil {
		writeIndustryError(c, err)
		return
	}
	c.JSON(http.StatusOK, runs)
}

func writeIndustryError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, domain.ErrInvalidIndustry):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	default:
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
	}
}
```

- [ ] **Step 3b: Add the enqueue handler**

在 `backend/internal/interfaces/http/handlers_task.go` 的 import 中加入 `"market-backend/internal/domain"`，并新增方法：
```go
type enqueueIndustryRequest struct {
	Industry string `json:"industry"`
	Label    string `json:"label"`
}

func (h TaskHandler) EnqueueIndustryRecommendation(c *gin.Context) {
	var req enqueueIndustryRequest
	_ = c.ShouldBindJSON(&req)
	industry, ok := domain.FindIndustry(req.Industry)
	if !ok {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "unknown industry: "+req.Industry)
		return
	}
	label := req.Label
	if label == "" {
		label = "基金发现 · " + industry.Label
	}
	id := h.registry.Enqueue(task.Spec{
		Type:     task.TypeIndustryRecommendation,
		Label:    label,
		UserID:   currentUserID(c),
		Industry: industry.Key,
	})
	c.JSON(http.StatusAccepted, gin.H{"task_id": id})
}
```

- [ ] **Step 3c: Wire the routes**

在 `backend/internal/interfaces/http/router.go` 的 `RouterArgs` 新增字段（紧挨 `RecommendationHandler`）：
```go
	IndustryFundHandler    IndustryFundHandler
```
在登录保护组内（推荐放在 recommendation 路由附近）新增：
```go
		api.GET("/industries", args.IndustryFundHandler.ListIndustries)
		api.POST("/industry-recommendations/async", requireJSONContentType(), args.TaskHandler.EnqueueIndustryRecommendation)
		api.GET("/industry-recommendation-runs", args.IndustryFundHandler.ListRecent)
		api.GET("/industry-recommendation-runs/:id", args.IndustryFundHandler.Get)
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/interfaces/http/ -run 'TestIndustryHandler|TestEnqueueIndustryRecommendation'`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/interfaces/http/handlers_industry.go backend/internal/interfaces/http/handlers_industry_test.go backend/internal/interfaces/http/handlers_task.go backend/internal/interfaces/http/router.go
git commit -m "feat(http): industry discovery endpoints + async enqueue"
```

---

## Task 10: main.go 装配

**Files:**
- Modify: `backend/main.go`

- [ ] **Step 1: 装配服务**

在 `main.go` 中 `recommendationService := application.NewRecommendationService(...)` 之后新增（连接变量为 `conn`，与其它 `repository.New*Repository(conn)` 一致）：
```go
	industryRunRepo := repository.NewIndustryRunRepository(conn)
	industryFundService := application.NewIndustryFundService(application.IndustryFundServiceArgs{
		Candidates: marketdata.NewFundSearcher(0),
		Quotes:     marketProvider,
		Cache:      marketCacheRepo,
		AI:         ai.NewIndustryFundStructurer(),
		Runs:       industryRunRepo,
		Config:     settingsService,
	})
```

- [ ] **Step 2: 接上 Executor**

在 `task.Executors{...}` 字面量中 `Recommendation:` 之后新增：
```go
			IndustryRecommendation: func(ctx context.Context, userID, industry string) (string, error) {
				return industryFundService.Generate(ctx, userID, industry)
			},
```

- [ ] **Step 3: 注入 Handler**

在构造路由的 `httpapi.RouterArgs{...}` 中，`RecommendationHandler: httpapi.NewRecommendationHandler(...)` 之后新增：
```go
		IndustryFundHandler: httpapi.NewIndustryFundHandler(industryFundService),
```

- [ ] **Step 4: 编译并跑全量后端测试**

Run: `go build ./... && go test ./...`
Expected: 编译通过；全部测试 PASS

- [ ] **Step 5: Commit**

```bash
git add backend/main.go
git commit -m "feat(main): wire industry fund discovery service, executor, handler"
```

---

## Task 11: 前端类型 + API 封装

**Files:**
- Modify: `frontend/src/types.ts`
- Create: `frontend/src/lib/industry-api.ts`, `frontend/src/lib/industry-api.test.ts`

- [ ] **Step 1: Write the failing test**

`frontend/src/lib/industry-api.test.ts`:
```ts
import { describe, it, expect, vi, beforeEach } from 'vitest'

const get = vi.fn()
vi.mock('./http', () => ({ createClient: () => ({ get }) }))

import { listIndustries, listIndustryRuns } from './industry-api'

describe('industry-api', () => {
  beforeEach(() => get.mockReset())

  it('unwraps the industries envelope', async () => {
    get.mockResolvedValue({ data: { industries: [{ key: 'baijiu', label: '食品饮料/白酒' }] } })
    const out = await listIndustries()
    expect(out).toEqual([{ key: 'baijiu', label: '食品饮料/白酒' }])
    expect(get).toHaveBeenCalledWith('/industries')
  })

  it('lists recent runs with a limit param', async () => {
    get.mockResolvedValue({ data: [{ id: 'ir1', industry_key: 'baijiu' }] })
    const out = await listIndustryRuns()
    expect(out).toHaveLength(1)
    expect(get).toHaveBeenCalledWith('/industry-recommendation-runs', { params: { limit: 50 } })
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

Run: `npx vitest run src/lib/industry-api.test.ts`
Expected: FAIL（`industry-api` 模块不存在）

- [ ] **Step 3a: Add the API module**

`frontend/src/lib/industry-api.ts`:
```ts
import { createClient } from './http'

const client = createClient(120_000)

export type IndustryRunStatus = 'running' | 'completed' | 'failed'
export type Industry = { key: string; label: string }

export type IndustryFundPick = {
  code: string
  name: string
  fund_type?: string
  return_1m?: number
  return_3m?: number
  return_6m?: number
  return_1y?: number
  manager?: string
  manager_star?: number
  rank_in_category?: number
  category_total?: number
  scale_yi?: number
  score: number
  reason: string
  risk_note: string
  position: number
}

export type IndustryFundRun = {
  id: string
  industry_key: string
  industry_label: string
  status: IndustryRunStatus
  picks: IndustryFundPick[]
  report: string
  warnings: string[]
  created_at: string
  completed_at?: string
  error_message?: string
}

export type IndustryRunSummary = {
  id: string
  industry_key: string
  industry_label: string
  status: IndustryRunStatus
  picks_count: number
  warnings_count: number
  created_at: string
  completed_at?: string
  error_message: string
}

export async function listIndustries(): Promise<Industry[]> {
  return (await client.get<{ industries: Industry[] }>('/industries')).data.industries
}

export async function getIndustryRun(id: string): Promise<IndustryFundRun> {
  return (await client.get<IndustryFundRun>(`/industry-recommendation-runs/${id}`)).data
}

export async function listIndustryRuns(limit = 50): Promise<IndustryRunSummary[]> {
  return (await client.get<IndustryRunSummary[]>('/industry-recommendation-runs', { params: { limit } })).data
}
```

- [ ] **Step 3b: Extend the TaskType union**

在 `frontend/src/types.ts` 把 `TaskType` 改为：
```ts
export type TaskType = 'quick_analysis' | 'portfolio_analysis' | 'recommendation' | 'industry_recommendation'
```

- [ ] **Step 4: Run test to verify it passes**

Run: `npx vitest run src/lib/industry-api.test.ts`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/industry-api.ts frontend/src/lib/industry-api.test.ts frontend/src/types.ts
git commit -m "feat(frontend): industry-api client + types"
```

---

## Task 12: 前端任务入队接线

**Files:**
- Modify: `frontend/src/lib/task-api.ts`, `frontend/src/components/task-center-context.ts`, `frontend/src/components/task-center-provider.tsx`

- [ ] **Step 1: Add the task-api function**

在 `frontend/src/lib/task-api.ts` 末尾新增：
```ts
export async function enqueueIndustryRecommendation(industry: string, label?: string): Promise<string> {
  const { task_id } = await postJSON<{ task_id: string }>(`/industry-recommendations/async`, { industry, label })
  return task_id
}
```

- [ ] **Step 2: Extend the context type**

在 `frontend/src/components/task-center-context.ts` 的 `TaskCenterValue` 中新增（紧挨 `enqueueRecommendation`）：
```ts
  enqueueIndustryRecommendation: (industry: string, label?: string) => Promise<string>
```

- [ ] **Step 3: Provide it**

在 `frontend/src/components/task-center-provider.tsx` 的 import 中加入 `enqueueIndustryRecommendation`，并在 `value` 对象里加入同名字段（紧挨 `enqueueRecommendation,`）：
```ts
      enqueueIndustryRecommendation,
```

- [ ] **Step 4: Verify build/typecheck**

Run: `npx vitest run src/components/RecommendationTab.test.tsx`
Expected: PASS（既有任务中心相关测试仍通过；新增字段不破坏既有 `as unknown as TaskCenterValue` 断言）

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/task-api.ts frontend/src/components/task-center-context.ts frontend/src/components/task-center-provider.tsx
git commit -m "feat(frontend): enqueueIndustryRecommendation in task center"
```

---

## Task 13: 基金发现页面

**Files:**
- Create: `frontend/src/pages/FundDiscoveryPage.tsx`, `frontend/src/pages/FundDiscoveryPage.test.tsx`

- [ ] **Step 1: Write the failing test**

`frontend/src/pages/FundDiscoveryPage.test.tsx`:
```tsx
import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { FundDiscoveryPage } from './FundDiscoveryPage'
import { TaskCenterContext, type TaskCenterValue } from '@/components/task-center-context'

vi.mock('@/lib/industry-api', () => ({
  listIndustries: vi.fn().mockResolvedValue([{ key: 'baijiu', label: '食品饮料/白酒' }]),
  listIndustryRuns: vi.fn().mockResolvedValue([
    { id: 'ir1', industry_key: 'baijiu', industry_label: '食品饮料/白酒', status: 'completed', picks_count: 1, warnings_count: 0, created_at: '2026-06-27T00:00:00Z' },
  ]),
  getIndustryRun: vi.fn().mockResolvedValue({
    id: 'ir1', industry_key: 'baijiu', industry_label: '食品饮料/白酒', status: 'completed',
    report: '# 报告', warnings: [], created_at: '2026-06-27T00:00:00Z',
    picks: [{ code: '161725', name: '招商中证白酒指数C', score: 0.9, reason: '龙头集中度高', risk_note: '单一行业波动', position: 0, return_1y: 12.3 }],
  }),
}))

vi.mock('@/lib/watchlist-api', () => ({
  listWatchlists: vi.fn().mockResolvedValue([]),
  updateWatchlist: vi.fn().mockResolvedValue(undefined),
}))

function renderPage(value?: Partial<TaskCenterValue>) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const ctx = {
    tasks: [],
    enqueuePortfolioAnalysis: vi.fn(),
    enqueueRecommendation: vi.fn(),
    enqueueIndustryRecommendation: vi.fn().mockResolvedValue('task-x'),
    enqueueQuickAnalysis: vi.fn(),
    getTask: () => undefined,
    cancel: vi.fn(),
    retry: vi.fn(),
    clear: vi.fn(),
    clearFinished: vi.fn(),
    ...value,
  } as unknown as TaskCenterValue
  return {
    ctx,
    ...render(
      <QueryClientProvider client={qc}>
        <TaskCenterContext.Provider value={ctx}>
          <FundDiscoveryPage />
        </TaskCenterContext.Provider>
      </QueryClientProvider>,
    ),
  }
}

describe('FundDiscoveryPage', () => {
  afterEach(() => cleanup())

  it('renders the latest run picks', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('招商中证白酒指数C')).toBeInTheDocument())
    expect(screen.getByText('龙头集中度高')).toBeInTheDocument()
  })

  it('enqueues an industry recommendation when an industry is chosen', async () => {
    const user = userEvent.setup()
    const { ctx } = renderPage()
    await waitFor(() => expect(screen.getByRole('button', { name: '食品饮料/白酒' })).toBeInTheDocument())
    await user.click(screen.getByRole('button', { name: '食品饮料/白酒' }))
    await user.click(screen.getByRole('button', { name: '推荐优秀基金' }))
    await waitFor(() => expect(ctx.enqueueIndustryRecommendation).toHaveBeenCalledWith('baijiu'))
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

Run: `npx vitest run src/pages/FundDiscoveryPage.test.tsx`
Expected: FAIL（页面不存在）

- [ ] **Step 3: Write the page**

`frontend/src/pages/FundDiscoveryPage.tsx`:
```tsx
import { useEffect, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { EmptyState, ErrorState } from '@/components/states'
import { useTaskCenter } from '@/components/task-center-context'
import { cn } from '@/lib/utils'
import { getIndustryRun, listIndustries, listIndustryRuns, type IndustryFundPick } from '@/lib/industry-api'
import { listWatchlists, updateWatchlist } from '@/lib/watchlist-api'

function fmtPct(value?: number): string {
  if (value === undefined) return '—'
  return `${value.toFixed(2)}%`
}

export function FundDiscoveryPage() {
  const queryClient = useQueryClient()
  const { enqueueIndustryRecommendation, getTask } = useTaskCenter()
  const [industry, setIndustry] = useState<string | null>(null)
  const [taskId, setTaskId] = useState<string | null>(null)
  const [runId, setRunId] = useState<string | null>(null)
  const [watchlistId, setWatchlistId] = useState<string>('')

  const industries = useQuery({ queryKey: ['industries'], queryFn: listIndustries })
  const runs = useQuery({ queryKey: ['industry-runs'], queryFn: () => listIndustryRuns() })
  const watchlists = useQuery({ queryKey: ['watchlists'], queryFn: listWatchlists })

  const activeRunId = runId ?? runs.data?.[0]?.id
  const detail = useQuery({
    queryKey: ['industry-run', activeRunId],
    queryFn: () => getIndustryRun(activeRunId!),
    enabled: !!activeRunId,
  })

  const task = getTask(taskId)
  const isGenerating = task?.status === 'queued' || task?.status === 'running'

  useEffect(() => {
    if (task?.status === 'succeeded') {
      if (task.result_run_id) setRunId(task.result_run_id)
      queryClient.invalidateQueries({ queryKey: ['industry-runs'] })
    }
  }, [task?.status, task?.result_run_id, queryClient])

  const onGenerate = async () => {
    if (!industry) {
      toast.error('请先选择一个行业')
      return
    }
    try {
      const id = await enqueueIndustryRecommendation(industry)
      setTaskId(id)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '生成失败')
    }
  }

  const onAddToWatchlist = async (pick: IndustryFundPick) => {
    const wl = watchlists.data?.find((w) => w.id === watchlistId)
    if (!wl) {
      toast.error('请先在上方选择一个自选列表')
      return
    }
    if (wl.items.some((it) => it.code === pick.code)) {
      toast('该基金已在自选列表中')
      return
    }
    try {
      await updateWatchlist(wl.id, { name: wl.name, items: [...wl.items, { code: pick.code, note: pick.name }] })
      toast.success('已加入自选')
      queryClient.invalidateQueries({ queryKey: ['watchlists'] })
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '加入失败')
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-xl font-semibold">基金发现</h1>
        <p className="text-sm text-muted-foreground">选择一个行业，AI 会从真实候选池中为你精选优秀基金。</p>
      </div>

      <Card>
        <CardHeader><CardTitle className="text-base">选择行业</CardTitle></CardHeader>
        <CardContent className="space-y-3">
          {industries.isLoading ? <Skeleton className="h-9 w-full" /> : null}
          {industries.isError ? <ErrorState onRetry={() => industries.refetch()} /> : null}
          <div className="flex flex-wrap gap-2">
            {industries.data?.map((ind) => (
              <button
                key={ind.key}
                type="button"
                onClick={() => setIndustry(ind.key)}
                className={cn(
                  'rounded-full border px-3 py-1 text-sm transition-colors',
                  industry === ind.key ? 'border-primary bg-primary/10 text-primary' : 'border-border text-foreground/70 hover:bg-accent',
                )}
              >
                {ind.label}
              </button>
            ))}
          </div>
          <div className="flex flex-wrap items-center gap-3">
            <Button onClick={onGenerate} disabled={isGenerating}>{isGenerating ? '生成中...' : '推荐优秀基金'}</Button>
            <select
              className="rounded-md border border-border bg-background px-2 py-1.5 text-sm"
              value={watchlistId}
              onChange={(e) => setWatchlistId(e.target.value)}
              aria-label="加入自选目标列表"
            >
              <option value="">选择自选列表…</option>
              {watchlists.data?.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
            </select>
          </div>
        </CardContent>
      </Card>

      {detail.isLoading ? <Skeleton className="h-48 w-full" /> : null}
      {detail.isError ? <ErrorState onRetry={() => detail.refetch()} /> : null}
      {!detail.data && !detail.isLoading ? (
        <EmptyState title="还没有推荐" hint="选择行业并点击「推荐优秀基金」后，结果会显示在这里" />
      ) : null}

      {detail.data ? (
        <div className="space-y-4">
          <div className="text-sm text-muted-foreground">
            {detail.data.industry_label} · {new Date(detail.data.created_at).toLocaleString()} · {detail.data.status}
          </div>
          {detail.data.picks.map((pick) => (
            <Card key={pick.code}>
              <CardHeader className="flex flex-row items-start justify-between gap-2">
                <CardTitle className="text-base">
                  {pick.name}
                  <span className="ml-2 text-xs text-muted-foreground">{pick.code}{pick.fund_type ? ` · ${pick.fund_type}` : ''}</span>
                </CardTitle>
                <Button variant="outline" size="sm" onClick={() => onAddToWatchlist(pick)}>加入自选</Button>
              </CardHeader>
              <CardContent className="space-y-2 text-sm">
                <div className="grid grid-cols-2 gap-1 text-muted-foreground md:grid-cols-4">
                  <div>近1月 {fmtPct(pick.return_1m)}</div>
                  <div>近3月 {fmtPct(pick.return_3m)}</div>
                  <div>近6月 {fmtPct(pick.return_6m)}</div>
                  <div>近1年 {fmtPct(pick.return_1y)}</div>
                </div>
                <div className="text-xs text-muted-foreground">
                  {pick.manager ? `经理 ${pick.manager}（${pick.manager_star ?? 0}★）· ` : ''}
                  {pick.rank_in_category && pick.category_total ? `同类 ${pick.rank_in_category}/${pick.category_total} · ` : ''}
                  {pick.scale_yi ? `规模 ${pick.scale_yi}亿` : ''}
                </div>
                <p><span className="font-medium">推荐理由：</span>{pick.reason}</p>
                {pick.risk_note ? <p className="text-muted-foreground"><span className="font-medium">风险提示：</span>{pick.risk_note}</p> : null}
              </CardContent>
            </Card>
          ))}

          {detail.data.report ? (
            <Card>
              <CardHeader><CardTitle className="text-base">整体说明</CardTitle></CardHeader>
              <CardContent className="prose prose-sm max-w-none dark:prose-invert">
                <ReactMarkdown remarkPlugins={[remarkGfm]}>{detail.data.report}</ReactMarkdown>
              </CardContent>
            </Card>
          ) : null}

          {detail.data.warnings.length > 0 ? (
            <Card>
              <CardHeader><CardTitle className="text-base">Warnings</CardTitle></CardHeader>
              <CardContent className="space-y-1 text-sm text-muted-foreground">
                {detail.data.warnings.map((w) => <p key={w}>{w}</p>)}
              </CardContent>
            </Card>
          ) : null}
        </div>
      ) : null}

      {runs.data && runs.data.length > 0 ? (
        <Card>
          <CardHeader><CardTitle className="text-base">历史推荐</CardTitle></CardHeader>
          <CardContent className="space-y-2">
            {runs.data.map((run) => (
              <button
                key={run.id}
                type="button"
                className={cn('block w-full rounded-md border px-3 py-2 text-left text-sm', activeRunId === run.id ? 'border-primary bg-primary/5' : 'border-border')}
                onClick={() => setRunId(run.id)}
              >
                <div>{run.industry_label} · {new Date(run.created_at).toLocaleString()}</div>
                <div className="text-xs text-muted-foreground">{run.status} · {run.picks_count} 只</div>
              </button>
            ))}
          </CardContent>
        </Card>
      ) : null}
    </div>
  )
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `npx vitest run src/pages/FundDiscoveryPage.test.tsx`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add frontend/src/pages/FundDiscoveryPage.tsx frontend/src/pages/FundDiscoveryPage.test.tsx
git commit -m "feat(frontend): fund discovery page"
```

---

## Task 14: 路由 + 导航

**Files:**
- Modify: `frontend/src/router.tsx`, `frontend/src/layouts/AppLayout.tsx`

- [ ] **Step 1: Add the route**

在 `frontend/src/router.tsx` 顶部加入：
```ts
import { FundDiscoveryPage } from '@/pages/FundDiscoveryPage'
```
在 `children` 数组中（`quick-analyze` 之后）加入：
```ts
      { path: 'fund-discovery', element: <FundDiscoveryPage /> },
```

- [ ] **Step 2: Add the nav item**

在 `frontend/src/layouts/AppLayout.tsx` 的 lucide import 中加入 `Compass`，并在 `navItems` 中（`组合` 之后）加入：
```ts
  { to: '/fund-discovery', label: '基金发现', icon: Compass },
```

- [ ] **Step 3: Verify the app builds**

Run: `npx vitest run` （跑全部前端测试）
Expected: PASS

- [ ] **Step 4: Build check**

Run: `npm run build`
Expected: 构建成功（无 TypeScript 错误）

- [ ] **Step 5: Commit**

```bash
git add frontend/src/router.tsx frontend/src/layouts/AppLayout.tsx
git commit -m "feat(frontend): route + nav for fund discovery"
```

---

## Task 15: 全量校验

- [ ] **Step 1: 后端全量**

Run（在 `backend/`）: `go build ./... && go test ./...`
Expected: 全部 PASS

- [ ] **Step 2: 前端全量**

Run（在 `frontend/`）: `npx vitest run && npm run build`
Expected: 测试全绿 + 构建成功

- [ ] **Step 3: 手动冒烟（可选）**

按 `start.sh` 启动后，登录 → 进入「基金发现」→ 选一个行业 → 点「推荐优秀基金」→ 任务中心显示进度 → 完成后展示卡片 → 选自选列表并「加入自选」。

- [ ] **Step 4: 最终提交（若有零散改动）**

```bash
git add -A
git commit -m "chore: fund discovery final verification"
```

---

## 备注与决策

- **缓存**：通过可选的 `IndustryQuoteCache`（复用 `MarketCacheRepository`）实现，nil 时跳过；新鲜度窗口 6 小时（`industryCacheFreshnessSec`）。`MarketCacheRepository.Put` 存的是完整 `AssetQuote`（含 Performance/Profile），`QuotePrice` 对基金会回退到净值，因此基金行情可被缓存命中。
- **白名单**：AI 只能从候选名单选 code，`BuildIndustryPicks` 在服务端剔除任何名单外/空 code，杜绝编造基金。
- **数值常量**：`industryMaxCandidates/EnrichLimit/Concurrency/ShortlistLimit` 与评分权重均为集中定义的启发式，后续可调。
- **行业扩展**：编辑 `domain.Industries()` 即新增行业。
