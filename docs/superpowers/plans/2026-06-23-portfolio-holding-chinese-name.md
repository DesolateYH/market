# 组合持仓中文名 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 给组合持仓增加可编辑的中文名，展示在详情页和编辑表单，并在保存组合 / 应用推荐策略时由后端按代码静默回填中文名。

**Architecture:** 持仓数据模型（domain / SQLite / 前端类型）新增 `name` 字段。新增基础设施层 `NameResolver`（调东方财富 suggest 接口，代码→中文名，best-effort）。应用层新增 `fillMissingHoldingNames` helper（并发、整体超时、失败不阻断），在 `PortfolioManagementService.Create/Update` 和 `RecommendationService.Execute` 落库前对空名字回填；推荐执行的新买入持仓直接带上 `action.Name`。前端表单加可编辑「中文名」输入框、改代码时清空该行名字（实现「代码变了重查」），详情页持仓表加「名称」列。

**Tech Stack:** Go（gin、sqlx、resty v2、SQLite、go:embed 迁移）、React + TypeScript（vite、vitest、@testing-library、@tanstack/react-query、react-router-dom v6、axios）。

---

## 文件结构

后端：
- Modify `backend/internal/domain/portfolio.go` — `Holding` 加 `Name`，`NormalizeHolding` trim
- Create `backend/internal/infrastructure/db/migrations/008_holding_name.sql` — 加列
- Modify `backend/internal/infrastructure/repository/portfolio_repo.go` — 读写 `name`
- Create `backend/internal/infrastructure/marketdata/name_resolver.go` — 东方财富 suggest 解析器
- Create `backend/internal/infrastructure/marketdata/name_resolver_test.go`
- Create `backend/internal/application/holding_name_fill.go` — `HoldingNameResolver` 接口 + `fillMissingHoldingNames`
- Create `backend/internal/application/holding_name_fill_test.go`
- Modify `backend/internal/application/portfolio_management_service.go` — 注入 resolver + 回填
- Modify `backend/internal/application/portfolio_management_service_test.go` — 更新构造调用 + 回填测试
- Modify `backend/internal/application/recommendation_service.go` — 新买入带 `action.Name` + Execute 兜底回填 + Args 加 `Names`
- Modify `backend/internal/application/recommendation_service_test.go` — 新增名字回填测试
- Modify `backend/main.go` — 构造 `NameResolver` 并注入两个 service

前端：
- Modify `frontend/src/lib/portfolio-api.ts` — `HoldingInput` 加 `name?`
- Modify `frontend/src/pages/PortfolioDetailPage.tsx` — `HoldingsTab` 加名称列、导出便于测试
- Create `frontend/src/pages/PortfolioDetailPage.test.tsx`
- Modify `frontend/src/pages/PortfolioFormPage.tsx` — 中文名输入框、改代码清空名字、提交带 name、导出 `PortfolioForm`
- Create `frontend/src/pages/PortfolioFormPage.test.tsx`

> 所有 `go test` 命令默认在 `backend/` 目录执行；所有 `npx vitest` / `npm test` 在 `frontend/` 目录执行。

---

## Task 1: domain `Holding` 增加 `Name` 字段

**Files:**
- Modify: `backend/internal/domain/portfolio.go:16-22`（`Holding` 结构）与 `NormalizeHolding`（`backend/internal/domain/portfolio.go:28-47`）
- Test: `backend/internal/domain/portfolio_test.go`（若已存在则追加；否则新建同包测试文件 `backend/internal/domain/holding_name_test.go`）

- [ ] **Step 1: 写失败测试**

新建 `backend/internal/domain/holding_name_test.go`：

```go
package domain

import "testing"

func TestNormalizeHoldingTrimsName(t *testing.T) {
	h, err := NormalizeHolding(Holding{Code: "aapl", Amount: 100, Name: "  苹果  "})
	if err != nil {
		t.Fatalf("NormalizeHolding: %v", err)
	}
	if h.Name != "苹果" {
		t.Fatalf("expected trimmed name 苹果, got %q", h.Name)
	}
	if h.Code != "AAPL" {
		t.Fatalf("expected normalized code AAPL, got %q", h.Code)
	}
}

func TestNormalizeHoldingAllowsEmptyName(t *testing.T) {
	h, err := NormalizeHolding(Holding{Code: "AAPL", Amount: 100})
	if err != nil {
		t.Fatalf("NormalizeHolding: %v", err)
	}
	if h.Name != "" {
		t.Fatalf("expected empty name, got %q", h.Name)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/domain/ -run TestNormalizeHolding -v`
Expected: 编译失败（`Holding` 无 `Name` 字段）或断言失败。

- [ ] **Step 3: 实现**

把 `backend/internal/domain/portfolio.go` 的 `Holding` 结构改为：

```go
type Holding struct {
	Code          string  `json:"code"`
	Name          string  `json:"name,omitempty"`
	Amount        float64 `json:"amount"`
	CostAmount    float64 `json:"cost_amount,omitempty"`
	YesterdayGain float64 `json:"yesterday_gain,omitempty"`
	HoldingGain   float64 `json:"holding_gain,omitempty"`
}
```

在 `NormalizeHolding` 里，把 `holding.Code = normalizedCode` 之前加一行：

```go
	holding.Name = strings.TrimSpace(holding.Name)
	holding.Code = normalizedCode
	return holding, nil
```

（`strings` 已在该文件导入，无需新增 import。）

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/domain/ -run TestNormalizeHolding -v`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add backend/internal/domain/portfolio.go backend/internal/domain/holding_name_test.go
git commit -m "feat(domain): add Name field to Holding"
```

---

## Task 2: SQLite 迁移 + 仓储读写 `name`

**Files:**
- Create: `backend/internal/infrastructure/db/migrations/008_holding_name.sql`
- Modify: `backend/internal/infrastructure/repository/portfolio_repo.go`（`insertHoldings` 约 :48-58；`holdingsFor` 约 :88-115）
- Test: `backend/internal/infrastructure/repository/portfolio_repo_test.go`

- [ ] **Step 1: 写失败测试**

在 `backend/internal/infrastructure/repository/portfolio_repo_test.go` 文件末尾追加：

```go
func TestPortfolioRepository_HoldingNameRoundTrip(t *testing.T) {
	repo := newPortfolioRepoForTest(t)
	ctx := context.Background()

	id, err := repo.Create(ctx, domain.Portfolio{
		Name:        "Named",
		RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{
			{Code: "600519", Amount: 1000, Name: "贵州茅台"},
			{Code: "AAPL", Amount: 500}, // no name
		},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := repo.Get(ctx, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(got.Holdings) != 2 {
		t.Fatalf("expected 2 holdings, got %d", len(got.Holdings))
	}
	if got.Holdings[0].Name != "贵州茅台" {
		t.Fatalf("name not persisted: %+v", got.Holdings[0])
	}
	if got.Holdings[1].Name != "" {
		t.Fatalf("expected empty name for AAPL, got %q", got.Holdings[1].Name)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/infrastructure/repository/ -run TestPortfolioRepository_HoldingNameRoundTrip -v`
Expected: FAIL（name 读回为空，因为还没写 name 列）。

- [ ] **Step 3: 实现迁移**

新建 `backend/internal/infrastructure/db/migrations/008_holding_name.sql`：

```sql
ALTER TABLE portfolio_holding ADD COLUMN name TEXT NOT NULL DEFAULT '';
```

- [ ] **Step 4: 实现仓储读写**

把 `portfolio_repo.go` 的 `insertHoldings` 改为带 `name` 列：

```go
func insertHoldings(ctx context.Context, tx *sqlx.Tx, portfolioID string, holdings []domain.Holding) error {
	for i, h := range holdings {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO portfolio_holding (portfolio_id, code, name, amount, cost_amount, yesterday_gain, holding_gain, position) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			portfolioID, h.Code, h.Name, h.Amount, h.CostAmount, h.YesterdayGain, h.HoldingGain, i,
		); err != nil {
			return fmt.Errorf("portfolio holdings insert: %w", err)
		}
	}
	return nil
}
```

把 `holdingsFor` 的内部 `hRow` 类型、SELECT 语句、组装循环改为带 `name`：

```go
func (r *PortfolioRepository) holdingsFor(ctx context.Context, portfolioID string) ([]domain.Holding, error) {
	type hRow struct {
		Code          string  `db:"code"`
		Name          string  `db:"name"`
		Amount        float64 `db:"amount"`
		CostAmount    float64 `db:"cost_amount"`
		YesterdayGain float64 `db:"yesterday_gain"`
		HoldingGain   float64 `db:"holding_gain"`
	}
	var rows []hRow
	if err := r.db.SelectContext(ctx, &rows,
		`SELECT code, name, amount, cost_amount, yesterday_gain, holding_gain FROM portfolio_holding WHERE portfolio_id = ? ORDER BY position`, portfolioID); err != nil {
		return nil, fmt.Errorf("portfolio holdings: %w", err)
	}
	out := make([]domain.Holding, 0, len(rows))
	for _, h := range rows {
		out = append(out, domain.Holding{
			Code:          h.Code,
			Name:          h.Name,
			Amount:        h.Amount,
			CostAmount:    h.CostAmount,
			YesterdayGain: h.YesterdayGain,
			HoldingGain:   h.HoldingGain,
		})
	}
	return out, nil
}
```

- [ ] **Step 5: 运行测试确认通过**

Run: `go test ./internal/infrastructure/repository/ -run TestPortfolioRepository -v`
Expected: PASS（含原有 `TestPortfolioRepository_CreateGetListUpdateDelete` 与新增的 round-trip）。

- [ ] **Step 6: 提交**

```bash
git add backend/internal/infrastructure/db/migrations/008_holding_name.sql backend/internal/infrastructure/repository/portfolio_repo.go backend/internal/infrastructure/repository/portfolio_repo_test.go
git commit -m "feat(repo): persist holding name (migration 008)"
```

---

## Task 3: 中文名解析器 `NameResolver`（东方财富 suggest）

**Files:**
- Create: `backend/internal/infrastructure/marketdata/name_resolver.go`
- Create: `backend/internal/infrastructure/marketdata/name_resolver_test.go`

- [ ] **Step 1: 写失败测试**

新建 `backend/internal/infrastructure/marketdata/name_resolver_test.go`：

```go
package marketdata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-resty/resty/v2"
)

func TestNameResolverResolveName(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"QuotationCodeTable":{"Data":[{"Code":"600519","Name":"贵州茅台"}],"Status":0}}`))
	}))
	defer srv.Close()

	r := NameResolver{client: resty.New().SetTimeout(2 * time.Second), baseURL: srv.URL}
	name, err := r.ResolveName(context.Background(), "600519")
	if err != nil {
		t.Fatalf("ResolveName: %v", err)
	}
	if name != "贵州茅台" {
		t.Fatalf("expected 贵州茅台, got %q", name)
	}
}

func TestNameResolverEmptyData(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"QuotationCodeTable":{"Data":[],"Status":0}}`))
	}))
	defer srv.Close()

	r := NameResolver{client: resty.New(), baseURL: srv.URL}
	name, err := r.ResolveName(context.Background(), "ZZZ")
	if err != nil {
		t.Fatalf("ResolveName: %v", err)
	}
	if name != "" {
		t.Fatalf("expected empty name, got %q", name)
	}
}

func TestNameResolverEmptyCode(t *testing.T) {
	r := NewNameResolver(2 * time.Second)
	name, err := r.ResolveName(context.Background(), "   ")
	if err != nil {
		t.Fatalf("ResolveName: %v", err)
	}
	if name != "" {
		t.Fatalf("expected empty name for blank code, got %q", name)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/infrastructure/marketdata/ -run TestNameResolver -v`
Expected: 编译失败（`NameResolver` 未定义）。

- [ ] **Step 3: 实现**

新建 `backend/internal/infrastructure/marketdata/name_resolver.go`：

```go
package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
)

const eastMoneySuggestToken = "D43BF722C8E33BDC906FB84D85E326E8"

// NameResolver resolves a security code to its Chinese display name via the
// EastMoney suggest endpoint. It covers funds, A-shares, HK and US stocks.
type NameResolver struct {
	client  *resty.Client
	baseURL string
}

func NewNameResolver(timeout time.Duration) NameResolver {
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	return NameResolver{
		client:  resty.New().SetTimeout(timeout),
		baseURL: "https://searchapi.eastmoney.com/api/suggest/get",
	}
}

// ResolveName returns the Chinese name for code, or "" when nothing matches.
// Network/parse failures are returned as errors so callers can decide; a blank
// code returns ("", nil).
func (r NameResolver) ResolveName(ctx context.Context, code string) (string, error) {
	query := strings.TrimSpace(code)
	if query == "" {
		return "", nil
	}
	endpoint := fmt.Sprintf("%s?input=%s&type=14&token=%s&count=5",
		r.baseURL, url.QueryEscape(query), eastMoneySuggestToken)
	resp, err := r.client.R().SetContext(ctx).Get(endpoint)
	if err != nil {
		return "", fmt.Errorf("EastMoney suggest failed: %w", err)
	}
	if resp.StatusCode() >= httpStatusBadRequest {
		return "", fmt.Errorf("EastMoney suggest returned status %d", resp.StatusCode())
	}
	var data eastMoneySuggestResponse
	if err := json.Unmarshal(resp.Body(), &data); err != nil {
		return "", fmt.Errorf("EastMoney suggest parse failed: %w", err)
	}
	if len(data.QuotationCodeTable.Data) == 0 {
		return "", nil
	}
	return strings.TrimSpace(data.QuotationCodeTable.Data[0].Name), nil
}

type eastMoneySuggestResponse struct {
	QuotationCodeTable struct {
		Data []struct {
			Code string `json:"Code"`
			Name string `json:"Name"`
		} `json:"Data"`
	} `json:"QuotationCodeTable"`
}
```

（`httpStatusBadRequest` 常量已在同包 `provider.go:172` 定义，直接复用。）

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/infrastructure/marketdata/ -run TestNameResolver -v`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add backend/internal/infrastructure/marketdata/name_resolver.go backend/internal/infrastructure/marketdata/name_resolver_test.go
git commit -m "feat(marketdata): EastMoney code->Chinese-name resolver"
```

---

## Task 4: 应用层 `HoldingNameResolver` 接口 + `fillMissingHoldingNames`

**Files:**
- Create: `backend/internal/application/holding_name_fill.go`
- Create: `backend/internal/application/holding_name_fill_test.go`

- [ ] **Step 1: 写失败测试**

新建 `backend/internal/application/holding_name_fill_test.go`：

```go
package application

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
)

type fakeNameResolver struct {
	names map[string]string
	err   error
}

func (f fakeNameResolver) ResolveName(_ context.Context, code string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.names[code], nil
}

func TestFillMissingHoldingNames_FillsEmptyKeepsExisting(t *testing.T) {
	resolver := fakeNameResolver{names: map[string]string{"600519": "贵州茅台", "AAPL": "苹果"}}
	in := []domain.Holding{
		{Code: "600519", Amount: 1, Name: ""},
		{Code: "AAPL", Amount: 1, Name: "我的苹果"}, // user edited, must be kept
	}
	out := fillMissingHoldingNames(context.Background(), resolver, in)
	if out[0].Name != "贵州茅台" {
		t.Fatalf("expected filled 贵州茅台, got %q", out[0].Name)
	}
	if out[1].Name != "我的苹果" {
		t.Fatalf("expected existing name kept, got %q", out[1].Name)
	}
}

func TestFillMissingHoldingNames_ResolverErrorDoesNotBlock(t *testing.T) {
	resolver := fakeNameResolver{err: errors.New("boom")}
	in := []domain.Holding{{Code: "600519", Amount: 1, Name: ""}}
	out := fillMissingHoldingNames(context.Background(), resolver, in)
	if out[0].Name != "" {
		t.Fatalf("expected name left empty on resolver error, got %q", out[0].Name)
	}
}

func TestFillMissingHoldingNames_NilResolverNoop(t *testing.T) {
	in := []domain.Holding{{Code: "600519", Amount: 1, Name: ""}}
	out := fillMissingHoldingNames(context.Background(), nil, in)
	if out[0].Name != "" {
		t.Fatalf("expected no-op for nil resolver, got %q", out[0].Name)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/application/ -run TestFillMissingHoldingNames -v`
Expected: 编译失败（`fillMissingHoldingNames` / `HoldingNameResolver` 未定义）。

- [ ] **Step 3: 实现**

新建 `backend/internal/application/holding_name_fill.go`：

```go
package application

import (
	"context"
	"strings"
	"sync"
	"time"

	"market-backend/internal/domain"
)

// HoldingNameResolver resolves a security code to its Chinese display name.
type HoldingNameResolver interface {
	ResolveName(ctx context.Context, code string) (string, error)
}

// fillMissingHoldingNames fills the Name of any holding whose Name is empty by
// concurrently resolving it. Best-effort: a nil resolver is a no-op, and any
// failure/timeout leaves that name empty without returning an error. Holdings is
// mutated in place and returned for convenience.
func fillMissingHoldingNames(ctx context.Context, resolver HoldingNameResolver, holdings []domain.Holding) []domain.Holding {
	if resolver == nil {
		return holdings
	}
	missing := make([]int, 0, len(holdings))
	for i := range holdings {
		if strings.TrimSpace(holdings[i].Name) == "" {
			missing = append(missing, i)
		}
	}
	if len(missing) == 0 {
		return holdings
	}

	resolveCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	resolved := make([]string, len(missing))
	var wg sync.WaitGroup
	for j, idx := range missing {
		wg.Add(1)
		go func(j, idx int) {
			defer wg.Done()
			name, err := resolver.ResolveName(resolveCtx, holdings[idx].Code)
			if err == nil {
				resolved[j] = strings.TrimSpace(name)
			}
		}(j, idx)
	}
	wg.Wait()

	for j, idx := range missing {
		if resolved[j] != "" {
			holdings[idx].Name = resolved[j]
		}
	}
	return holdings
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/application/ -run TestFillMissingHoldingNames -v`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add backend/internal/application/holding_name_fill.go backend/internal/application/holding_name_fill_test.go
git commit -m "feat(application): best-effort concurrent holding name backfill helper"
```

---

## Task 5: `PortfolioManagementService` 保存时回填

**Files:**
- Modify: `backend/internal/application/portfolio_management_service.go`（struct/constructor :23-28；`Create` :69-87；`Update` :103-122）
- Modify: `backend/internal/application/portfolio_management_service_test.go`（构造调用 :55、:111；新增回填测试）

- [ ] **Step 1: 写失败测试**

在 `backend/internal/application/portfolio_management_service_test.go` 末尾追加：

```go
func TestPortfolioManagement_CreateFillsMissingNames(t *testing.T) {
	repo := newFakePortfolioRepo()
	resolver := fakeNameResolver{names: map[string]string{"600519": "贵州茅台"}}
	svc := NewPortfolioManagementService(repo, resolver)
	ctx := context.Background()

	id, err := svc.Create(ctx, CreatePortfolioCommand{
		Name:        "P",
		RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{
			{Code: "600519", Amount: 100},                 // empty -> filled
			{Code: "AAPL", Amount: 50, Name: "我的苹果"},     // kept
		},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := svc.Get(ctx, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Holdings[0].Name != "贵州茅台" {
		t.Fatalf("expected filled name, got %q", got.Holdings[0].Name)
	}
	if got.Holdings[1].Name != "我的苹果" {
		t.Fatalf("expected kept name, got %q", got.Holdings[1].Name)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/application/ -run TestPortfolioManagement -v`
Expected: 编译失败（`NewPortfolioManagementService` 仍是单参数）。

- [ ] **Step 3: 改构造函数与回填逻辑**

把 `portfolio_management_service.go` 的 struct 与构造函数改为：

```go
type PortfolioManagementService struct {
	repo  PortfolioRepo
	names HoldingNameResolver
}

func NewPortfolioManagementService(repo PortfolioRepo, names HoldingNameResolver) *PortfolioManagementService {
	return &PortfolioManagementService{repo: repo, names: names}
}
```

在 `Create` 中，把 `validateHoldings` 之后、`repo.Create` 之前补一行回填。即把：

```go
	holdings, err := validateHoldings(cmd.Holdings)
	if err != nil {
		return "", err
	}
	return s.repo.Create(ctx, domain.Portfolio{
```

改为：

```go
	holdings, err := validateHoldings(cmd.Holdings)
	if err != nil {
		return "", err
	}
	holdings = fillMissingHoldingNames(ctx, s.names, holdings)
	return s.repo.Create(ctx, domain.Portfolio{
```

在 `Update` 中同样，把：

```go
	holdings, err := validateHoldings(cmd.Holdings)
	if err != nil {
		return err
	}
	return s.repo.Update(ctx, domain.Portfolio{
```

改为：

```go
	holdings, err := validateHoldings(cmd.Holdings)
	if err != nil {
		return err
	}
	holdings = fillMissingHoldingNames(ctx, s.names, holdings)
	return s.repo.Update(ctx, domain.Portfolio{
```

- [ ] **Step 4: 更新已有测试的构造调用**

把 `portfolio_management_service_test.go` 中两处构造改为传 `nil`：
- 第 55 行 `NewPortfolioManagementService(newFakePortfolioRepo())` → `NewPortfolioManagementService(newFakePortfolioRepo(), nil)`
- 第 111 行 `NewPortfolioManagementService(repo)` → `NewPortfolioManagementService(repo, nil)`

- [ ] **Step 5: 运行测试确认通过**

Run: `go test ./internal/application/ -run TestPortfolioManagement -v`
Expected: PASS

- [ ] **Step 6: 提交**

```bash
git add backend/internal/application/portfolio_management_service.go backend/internal/application/portfolio_management_service_test.go
git commit -m "feat(application): backfill holding names on portfolio create/update"
```

---

## Task 6: 推荐执行时回填中文名

**Files:**
- Modify: `backend/internal/application/recommendation_service.go`（`RecommendationServiceArgs` :36-44；struct :46-54；`NewRecommendationService` :56-70；`Execute` :124-147；`applyRecommendationActions` 新买入分支 :268-271）
- Modify: `backend/internal/application/recommendation_service_test.go`（新增测试）

- [ ] **Step 1: 写失败测试**

在 `backend/internal/application/recommendation_service_test.go` 末尾追加：

```go
func TestRecommendationServiceExecuteCarriesActionName(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRecommendationRepo()
	portfolios := &fakeRecommendationPortfolioRepo{portfolio: domain.Portfolio{
		ID: "p1", Name: "Core", CashAmount: 200, RiskProfile: domain.RiskProfileBalanced,
		Holdings: []domain.Holding{{Code: "110011", Amount: 1000, Name: "Fund A"}},
	}}
	repo.store["r1"] = domain.RecommendationRun{
		ID: "r1", PortfolioID: "p1", Status: domain.RecommendationRunCompleted,
		Actions: []domain.RecommendationAction{
			{Type: domain.RecommendationActionBuy, Code: "510300", Name: "沪深300ETF", Amount: 150, Executable: true},
		},
	}
	svc := NewRecommendationService(RecommendationServiceArgs{Portfolios: portfolios, Runs: repo})
	if err := svc.Execute(ctx, "r1"); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	var bought, existing domain.Holding
	for _, h := range repo.executed.Holdings {
		switch h.Code {
		case "510300":
			bought = h
		case "110011":
			existing = h
		}
	}
	if bought.Name != "沪深300ETF" {
		t.Fatalf("new holding should carry action name, got %+v", repo.executed.Holdings)
	}
	if existing.Name != "Fund A" {
		t.Fatalf("existing holding name must be preserved, got %q", existing.Name)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/application/ -run TestRecommendationServiceExecuteCarriesActionName -v`
Expected: FAIL（新持仓 `Name` 为空）。

- [ ] **Step 3: 让新买入带上 action.Name**

在 `recommendation_service.go` 的 `applyRecommendationActions` BUY 分支里，把：

```go
			if holding.Code == "" {
				holding = domain.Holding{Code: code}
				order = append(order, code)
			}
```

改为：

```go
			if holding.Code == "" {
				holding = domain.Holding{Code: code, Name: action.Name}
				order = append(order, code)
			}
```

- [ ] **Step 4: 加 resolver 字段并在 Execute 兜底回填**

在 `RecommendationServiceArgs` 末尾（`Now` 之后）加一行：

```go
	Names      HoldingNameResolver
```

在 `RecommendationService` struct 末尾（`now` 之后）加一行：

```go
	names      HoldingNameResolver
```

在 `NewRecommendationService` 的返回结构体里加一行（与其它字段并列）：

```go
		names:      args.Names,
```

在 `Execute` 中，把：

```go
	updated, err := applyRecommendationActions(portfolio, run.Actions)
	if err != nil {
		return err
	}
	if err := s.runs.MarkExecuted(ctx, id, updated); err != nil {
```

改为：

```go
	updated, err := applyRecommendationActions(portfolio, run.Actions)
	if err != nil {
		return err
	}
	updated.Holdings = fillMissingHoldingNames(ctx, s.names, updated.Holdings)
	if err := s.runs.MarkExecuted(ctx, id, updated); err != nil {
```

- [ ] **Step 5: 运行测试确认通过**

Run: `go test ./internal/application/ -run TestRecommendationService -v`
Expected: PASS（含原有 Execute 测试与新增测试；新测试无 resolver，靠 `action.Name` 即可）。

- [ ] **Step 6: 提交**

```bash
git add backend/internal/application/recommendation_service.go backend/internal/application/recommendation_service_test.go
git commit -m "feat(application): carry/backfill holding names on recommendation execute"
```

---

## Task 7: `main.go` 装配 `NameResolver`

**Files:**
- Modify: `backend/main.go`（marketProvider 构造附近 :55；recommendationService :107-114；portfolioMgmt :136）

- [ ] **Step 1: 构造 resolver**

在 `backend/main.go` 第 55 行 `marketProvider := marketdata.NewProvider(...)` 之后新增一行：

```go
	nameResolver := marketdata.NewNameResolver(10 * time.Second)
```

- [ ] **Step 2: 注入到 PortfolioManagementService**

把 `portfolioMgmt := application.NewPortfolioManagementService(portfolioRepo)` 改为：

```go
	portfolioMgmt := application.NewPortfolioManagementService(portfolioRepo, nameResolver)
```

- [ ] **Step 3: 注入到 RecommendationService**

在 `application.NewRecommendationService(application.RecommendationServiceArgs{...})` 的字段里，`Quotes: marketProvider,` 之后加一行：

```go
		Names:      nameResolver,
```

- [ ] **Step 4: 编译 + 全量后端测试**

Run: `go build ./... && go test ./...`
Expected: 编译通过，所有包测试 PASS。

- [ ] **Step 5: 提交**

```bash
git add backend/main.go
git commit -m "feat(main): wire EastMoney name resolver into portfolio and recommendation services"
```

---

## Task 8: 前端 `HoldingInput` 增加 `name`

**Files:**
- Modify: `frontend/src/lib/portfolio-api.ts:11-17`

- [ ] **Step 1: 改类型**

把 `HoldingInput` 改为：

```ts
export type HoldingInput = {
  code: string
  name?: string
  amount: number
  cost_amount?: number
  yesterday_gain?: number
  holding_gain?: number
}
```

- [ ] **Step 2: 类型检查**

Run: `npx tsc -p tsconfig.app.json --noEmit`（若该工程无此 tsconfig，则用 `npx tsc --noEmit`）
Expected: 无新增类型错误。

- [ ] **Step 3: 提交**

```bash
git add frontend/src/lib/portfolio-api.ts
git commit -m "feat(types): add optional name to HoldingInput"
```

---

## Task 9: 详情页持仓表加「名称」列

**Files:**
- Modify: `frontend/src/pages/PortfolioDetailPage.tsx:19-36`（`HoldingsTab`，并导出）
- Create: `frontend/src/pages/PortfolioDetailPage.test.tsx`

- [ ] **Step 1: 写失败测试**

新建 `frontend/src/pages/PortfolioDetailPage.test.tsx`：

```tsx
import { afterEach, describe, expect, it } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import { HoldingsTab } from './PortfolioDetailPage'

describe('HoldingsTab', () => {
  afterEach(() => cleanup())

  it('renders a name column with a dash fallback for empty names', () => {
    render(
      <HoldingsTab
        holdings={[
          { code: '600519', name: '贵州茅台', amount: 1000 },
          { code: 'AAPL', amount: 500 },
        ]}
      />,
    )
    expect(screen.getByText('名称')).toBeInTheDocument()
    expect(screen.getByText('贵州茅台')).toBeInTheDocument()
    expect(screen.getByText('600519')).toBeInTheDocument()
    // empty name shows the em dash placeholder
    expect(screen.getByText('—')).toBeInTheDocument()
  })
})
```

- [ ] **Step 2: 运行测试确认失败**

Run: `npx vitest run src/pages/PortfolioDetailPage.test.tsx`
Expected: FAIL（`HoldingsTab` 未导出 / 无「名称」列）。

- [ ] **Step 3: 实现**

把 `PortfolioDetailPage.tsx` 中的 `HoldingsTab` 改为导出、类型带 `name`、表格加名称列：

```tsx
export function HoldingsTab({ holdings }: { holdings: { code: string; name?: string; amount: number }[] }) {
  if (holdings.length === 0) return <EmptyState title="暂无持仓" hint="编辑组合以添加持仓" />
  return (
    <Card>
      <CardHeader><CardTitle>持仓 ({holdings.length})</CardTitle></CardHeader>
      <CardContent>
        <table className="w-full text-sm">
          <thead><tr className="text-left text-muted-foreground"><th className="py-1">代码</th><th className="py-1">名称</th><th className="py-1">金额</th></tr></thead>
          <tbody>
            {holdings.map((h) => (
              <tr key={h.code} className="border-t border-border"><td className="py-1.5 font-medium">{h.code}</td><td className="py-1.5">{h.name?.trim() ? h.name : '—'}</td><td className="py-1.5">{h.amount.toLocaleString()}</td></tr>
            ))}
          </tbody>
        </table>
      </CardContent>
    </Card>
  )
}
```

（`PortfolioDetailPage` 里 `<HoldingsTab holdings={data.holdings} />` 调用不变，`data.holdings` 现为带可选 `name` 的 `HoldingInput[]`。）

- [ ] **Step 4: 运行测试确认通过**

Run: `npx vitest run src/pages/PortfolioDetailPage.test.tsx`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add frontend/src/pages/PortfolioDetailPage.tsx frontend/src/pages/PortfolioDetailPage.test.tsx
git commit -m "feat(frontend): show holding name column on portfolio detail"
```

---

## Task 10: 编辑表单加可编辑「中文名」+ 改代码清空名字 + 提交带 name

**Files:**
- Modify: `frontend/src/pages/PortfolioFormPage.tsx`（`HoldingDraft` :20-26、`emptyHoldingDraft` :28-34、`toHoldingDrafts` :36-46、mutation 解析 :75-90、导出 `PortfolioForm` :60、持仓行 :192-227）
- Create: `frontend/src/pages/PortfolioFormPage.test.tsx`

- [ ] **Step 1: 写失败测试**

新建 `frontend/src/pages/PortfolioFormPage.test.tsx`：

```tsx
import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { PortfolioForm } from './PortfolioFormPage'
import * as api from '@/lib/portfolio-api'

vi.mock('@/lib/portfolio-api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/portfolio-api')>()
  return { ...actual, createPortfolio: vi.fn().mockResolvedValue({ id: 'new-1' }) }
})

function renderForm() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter>
        <PortfolioForm
          portfolioId={undefined}
          isEdit={false}
          initial={{
            name: 'My P',
            description: '',
            cash_amount: '0',
            risk_profile: 'balanced',
            holdings: [{ code: '600519', name: '贵州茅台', amount: '1000', cost_amount: '', yesterday_gain: '', holding_gain: '' }],
          }}
        />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('PortfolioForm Chinese name', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('clears the name when the code is edited', async () => {
    const user = userEvent.setup()
    renderForm()
    const nameInput = screen.getByPlaceholderText('中文名') as HTMLInputElement
    expect(nameInput.value).toBe('贵州茅台')

    const codeInput = screen.getByPlaceholderText('代码')
    await user.type(codeInput, '7') // edit code -> name should clear
    expect((screen.getByPlaceholderText('中文名') as HTMLInputElement).value).toBe('')
  })

  it('submits the holding name to the API', async () => {
    const user = userEvent.setup()
    renderForm()
    await user.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(api.createPortfolio).toHaveBeenCalled())
    const arg = (api.createPortfolio as unknown as ReturnType<typeof vi.fn>).mock.calls[0][0]
    expect(arg.holdings[0]).toMatchObject({ code: '600519', name: '贵州茅台', amount: 1000 })
  })
})
```

- [ ] **Step 2: 运行测试确认失败**

Run: `npx vitest run src/pages/PortfolioFormPage.test.tsx`
Expected: FAIL（`PortfolioForm` 未导出 / 无「中文名」输入 / 提交不含 name / 改代码不清名）。

- [ ] **Step 3: 给 draft / 转换 / 提交加 name**

把 `HoldingDraft` 改为：

```tsx
type HoldingDraft = {
  code: string
  name: string
  amount: string
  cost_amount: string
  yesterday_gain: string
  holding_gain: string
}
```

把 `emptyHoldingDraft` 改为：

```tsx
const emptyHoldingDraft = (): HoldingDraft => ({
  code: '',
  name: '',
  amount: '',
  cost_amount: '',
  yesterday_gain: '',
  holding_gain: '',
})
```

把 `toHoldingDrafts` 的映射改为带 name：

```tsx
function toHoldingDrafts(holdings: HoldingInput[]): HoldingDraft[] {
  return holdings.length
    ? holdings.map((h) => ({
        code: h.code,
        name: h.name ?? '',
        amount: String(h.amount),
        cost_amount: h.cost_amount ? String(h.cost_amount) : '',
        yesterday_gain: h.yesterday_gain ? String(h.yesterday_gain) : '',
        holding_gain: h.holding_gain ? String(h.holding_gain) : '',
      }))
    : [emptyHoldingDraft()]
}
```

在 mutation 的解析循环里，`parsed.push({ code, amount, ... })` 改为带 name：

```tsx
        parsed.push({
          code,
          name: h.name.trim() || undefined,
          amount,
          cost_amount: Number(h.cost_amount || '0') || undefined,
          yesterday_gain: Number(h.yesterday_gain || '0') || undefined,
          holding_gain: Number(h.holding_gain || '0') || undefined,
        })
```

> 注意 `applyImportedHoldings` 内构造的 draft 对象（约 :136-142）也要补 `name: ''`，否则 TS 报缺字段。把那段 `.map(([code, amount]) => ({ code, amount: ..., cost_amount: '', ... }))` 里加上 `name: '',`。

- [ ] **Step 4: 导出 `PortfolioForm` 并在持仓行加中文名输入 + 改代码清空名字**

把 `function PortfolioForm(...)` 改为 `export function PortfolioForm(...)`。

把代码输入框的 `onChange` 改为同时清空名字：

```tsx
                <Input
                  placeholder="代码"
                  value={h.code}
                  onChange={(e) => updateHolding(idx, { code: e.target.value, name: '' })}
                />
```

紧随代码输入框之后、金额输入框之前，插入中文名输入框：

```tsx
                <Input
                  placeholder="中文名"
                  value={h.name}
                  onChange={(e) => updateHolding(idx, { name: e.target.value })}
                />
```

把该持仓行的 grid 列数从 6 列扩为 7 列（代码 / 中文名 / 金额 / 成本 / 昨日收益 / 持有收益 / 删除）：

```tsx
              <div key={idx} className="grid grid-cols-1 gap-2 sm:grid-cols-[1.1fr_1.1fr_1fr_1fr_1fr_1fr_auto]">
```

- [ ] **Step 5: 运行测试确认通过**

Run: `npx vitest run src/pages/PortfolioFormPage.test.tsx`
Expected: PASS

- [ ] **Step 6: 全量前端测试 + 构建**

Run: `npm test && npm run build`
Expected: 所有测试 PASS，构建成功。

- [ ] **Step 7: 提交**

```bash
git add frontend/src/pages/PortfolioFormPage.tsx frontend/src/pages/PortfolioFormPage.test.tsx
git commit -m "feat(frontend): editable holding Chinese name, clears on code change"
```

---

## 收尾验证

- [ ] 后端全量：`cd backend && go build ./... && go test ./...` → 全绿
- [ ] 前端全量：`cd frontend && npm test && npm run build` → 全绿
- [ ] 手动冒烟（可选）：启动后端 + 前端，新建组合填代码不填中文名 → 保存后详情页显示中文名；编辑改代码 → 中文名清空 → 保存后显示新代码对应中文名；生成并执行一次推荐 → 新买入持仓带中文名。

---

## 自检备注（计划对照 spec）

- spec「数据模型」→ Task 1/2/8 覆盖。
- spec「中文名解析器」→ Task 3（已用真实接口验证 A股/美股/基金均可反查中文名）。
- spec「保存时回填（空的填）」→ Task 4/5。
- spec「应用推荐策略回填（新买入带 action.Name + 兜底）」→ Task 6。
- spec「代码变了重查」→ 前端 Task 10（改代码清空名字 → 落到后端「空的填」）。
- spec「展示」→ 详情页 Task 9、表单 Task 10。
- spec「失败不阻断保存」→ Task 4 helper 不返回错误、整体超时；Task 4 测试覆盖。
- 命名一致性核对：`HoldingNameResolver` / `ResolveName` / `fillMissingHoldingNames` / `NewNameResolver` / `NameResolver` 在各 Task 间一致。
