# 持仓编码中文名解析修复 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 修复手动录入持仓时编码解析出错误中文名的问题：后端只接受精确代码匹配并按市场约定消歧，前端录入时实时回显解析出的名称。

**Architecture:** 后端改造 `marketdata.NameResolver`（剥离 `.SS/.SZ` 后缀查询、只保留 `Code` 精确相等的候选、按 Classify/QuoteID 消歧），新增薄端点 `GET /api/securities/resolve-name` 复用同一 resolver；前端新增 API client 与 `HoldingsEditor` 行内防抖回显。保存链路（`Create/Update → fillMissingHoldingNames`）不变。

**Tech Stack:** Go (gin, resty, httptest)；React + TypeScript (vite, vitest, @testing-library/react, axios)。

**Spec:** `docs/superpowers/specs/2026-07-09-holding-name-resolution-design.md`

**背景知识（workers 必读）：**
- EastMoney suggest 接口是模糊搜索：输入 `000001` 会返回 平安银行(AStock, QuoteID `0.000001`)、上证指数(Index, `1.000001`)、华夏成长混合(OTCFUND, `150.000001`)，甚至 LYFT 等英股（面值 "USD0.00001" 含该数字串）。现有代码盲取 `Data[0]`，这就是 bug 根因。
- QuoteID 前缀约定（实测验证）：`1.` = 沪市，`0.` = 深市，`150.` = 场外基金，`105.` = 美股，`116.` = 港股。
- 本 app 行情路由约定（`provider.go`）：裸 6 位数字 → 基金净值接口；A 股必须带 `.SS/.SZ` 后缀。名称解析要与此一致。
- 后端测试跑法：`cd backend && go test ./... `。前端：`cd frontend && npm test`（vitest run）。
- 后端 handler 测试有现成辅助 `newTestRouter(RouterArgs)`（`testauth_test.go:14`），自动注入测试登录态。

## File Structure

| 文件 | 操作 | 职责 |
|---|---|---|
| `backend/internal/infrastructure/marketdata/name_resolver.go` | Modify | 精确匹配 + 后缀剥离 + 消歧 |
| `backend/internal/infrastructure/marketdata/name_resolver_test.go` | Modify | 新增消歧/精确匹配单测 |
| `backend/internal/interfaces/http/handlers_security_name.go` | Create | `GET /api/securities/resolve-name` handler |
| `backend/internal/interfaces/http/handlers_security_name_test.go` | Create | handler 单测 |
| `backend/internal/interfaces/http/router.go` | Modify | RouterArgs 加字段 + 注册路由 |
| `backend/main.go` | Modify | 注入 nameResolver 到新 handler |
| `frontend/src/lib/security-name-api.ts` | Create | resolveSecurityName API client |
| `frontend/src/lib/security-name-api.test.ts` | Create | client 单测 |
| `frontend/src/components/HoldingsEditor.tsx` | Modify | 行内名称防抖回显 |
| `frontend/src/components/HoldingsEditor.test.tsx` | Create | 回显组件测试 |

---

### Task 1: NameResolver 精确匹配 + 后缀剥离 + 消歧

**Files:**
- Modify: `backend/internal/infrastructure/marketdata/name_resolver.go`
- Modify: `backend/internal/infrastructure/marketdata/name_resolver_test.go`

- [ ] **Step 1: 写失败的测试**

在 `name_resolver_test.go` 末尾追加（保留现有 3 个测试，它们改造后必须继续通过）：

```go
// suggest000001 模拟 EastMoney 对 "000001" 的真实响应：同码多资产 + 模糊命中的英股。
const suggest000001 = `{"QuotationCodeTable":{"Data":[
{"Code":"000001","Name":"平安银行","Classify":"AStock","QuoteID":"0.000001"},
{"Code":"000001","Name":"上证指数","Classify":"Index","QuoteID":"1.000001"},
{"Code":"000001","Name":"华夏成长混合","Classify":"OTCFUND","QuoteID":"150.000001"},
{"Code":"0A2O","Name":"LYFT INC","Classify":"LSE","QuoteID":"155.0A2O"}],"Status":0}}`

func newSuggestServer(t *testing.T, body string, gotInput *string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gotInput != nil {
			*gotInput = r.URL.Query().Get("input")
		}
		_, _ = w.Write([]byte(body))
	}))
}

func resolve(t *testing.T, srv *httptest.Server, code string) string {
	t.Helper()
	r := NameResolver{client: resty.New().SetTimeout(2 * time.Second), baseURL: srv.URL}
	name, err := r.ResolveName(context.Background(), code)
	if err != nil {
		t.Fatalf("ResolveName(%q): %v", code, err)
	}
	return name
}

// 模糊结果里没有与输入精确相等的代码 → 宁缺毋错，返回空。
func TestNameResolverNoExactMatchReturnsEmpty(t *testing.T) {
	srv := newSuggestServer(t, `{"QuotationCodeTable":{"Data":[{"Code":"600519","Name":"贵州茅台","Classify":"AStock","QuoteID":"1.600519"}],"Status":0}}`, nil)
	defer srv.Close()
	if name := resolve(t, srv, "00519"); name != "" {
		t.Fatalf("expected empty for fuzzy-only match, got %q", name)
	}
}

// 裸 6 位数字与行情路由一致：优先场外基金。
func TestNameResolverBareSixDigitPrefersFund(t *testing.T) {
	srv := newSuggestServer(t, suggest000001, nil)
	defer srv.Close()
	if name := resolve(t, srv, "000001"); name != "华夏成长混合" {
		t.Fatalf("expected 华夏成长混合, got %q", name)
	}
}

// .SZ 后缀：剥离后查询，且只取深市 A 股。
func TestNameResolverSZSuffixPicksShenzhenAStock(t *testing.T) {
	var gotInput string
	srv := newSuggestServer(t, suggest000001, &gotInput)
	defer srv.Close()
	if name := resolve(t, srv, "000001.SZ"); name != "平安银行" {
		t.Fatalf("expected 平安银行, got %q", name)
	}
	if gotInput != "000001" {
		t.Fatalf("expected suffix stripped in query, got input=%q", gotInput)
	}
}

// .SS 后缀但没有沪市 A 股精确命中（000001 沪市那条是指数）→ 返回空。
func TestNameResolverSSSuffixNoAStockReturnsEmpty(t *testing.T) {
	srv := newSuggestServer(t, suggest000001, nil)
	defer srv.Close()
	if name := resolve(t, srv, "000001.SS"); name != "" {
		t.Fatalf("expected empty for .SS with no SH AStock, got %q", name)
	}
}

// 字母代码：大小写不敏感精确匹配，过滤 AAPL22 等模糊命中。
func TestNameResolverAlphaCodeExactMatch(t *testing.T) {
	srv := newSuggestServer(t, `{"QuotationCodeTable":{"Data":[
{"Code":"AAPL","Name":"苹果","Classify":"UsStock","QuoteID":"105.AAPL"},
{"Code":"AAPL22","Name":"Apple Inc Notes 2022","Classify":"UsStock","QuoteID":"105.AAPL22"}],"Status":0}}`, nil)
	defer srv.Close()
	if name := resolve(t, srv, "aapl"); name != "苹果" {
		t.Fatalf("expected 苹果, got %q", name)
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `cd backend && go test ./internal/infrastructure/marketdata/ -run TestNameResolver -v`
Expected: 新增 5 个测试 FAIL（`TestNameResolverNoExactMatchReturnsEmpty` 得到 "贵州茅台"、`TestNameResolverBareSixDigitPrefersFund` 得到 "平安银行" 等）；现有 3 个 PASS。

- [ ] **Step 3: 实现**

替换 `name_resolver.go` 中 `ResolveName` 函数及响应类型（第 33-67 行），文件其余部分不动：

```go
// ResolveName returns the Chinese name for code, or "" when nothing matches
// exactly. Suggest is fuzzy, so only candidates whose Code equals the input
// (after stripping the .SS/.SZ market suffix) are accepted; ambiguous codes
// are disambiguated to stay consistent with the quote routing in provider.go
// (bare 6-digit → fund, .SS/.SZ → the exchange's A-share).
// Network/parse failures are returned as errors so callers can decide; a blank
// code returns ("", nil).
func (r NameResolver) ResolveName(ctx context.Context, code string) (string, error) {
	query := strings.ToUpper(strings.TrimSpace(code))
	if query == "" {
		return "", nil
	}
	bare, market := splitMarketSuffix(query)
	endpoint := fmt.Sprintf("%s?input=%s&type=14&token=%s&count=5",
		r.baseURL, url.QueryEscape(bare), eastMoneySuggestToken)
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

	var exact []eastMoneySuggestItem
	for _, item := range data.QuotationCodeTable.Data {
		if strings.EqualFold(strings.TrimSpace(item.Code), bare) {
			exact = append(exact, item)
		}
	}
	if len(exact) == 0 {
		return "", nil
	}
	item, ok := pickSuggestItem(exact, bare, market)
	if !ok {
		return "", nil
	}
	return strings.TrimSpace(item.Name), nil
}

// splitMarketSuffix strips the quote-input market suffix: "600519.SS" → ("600519", "SS").
func splitMarketSuffix(code string) (bare, market string) {
	for _, suffix := range []string{".SS", ".SZ"} {
		if strings.HasSuffix(code, suffix) {
			return strings.TrimSuffix(code, suffix), suffix[1:]
		}
	}
	return code, ""
}

// pickSuggestItem disambiguates exact-code candidates. An explicit market
// suffix only accepts that exchange's A-share (QuoteID prefix "1." = SH,
// "0." = SZ); a bare 6-digit code prefers funds to match provider.go routing.
func pickSuggestItem(exact []eastMoneySuggestItem, bare, market string) (eastMoneySuggestItem, bool) {
	switch market {
	case "SS":
		return findAStock(exact, "1.")
	case "SZ":
		return findAStock(exact, "0.")
	}
	if isSixDigits(bare) {
		for _, classify := range []string{"OTCFUND", "Fund"} {
			for _, item := range exact {
				if item.Classify == classify {
					return item, true
				}
			}
		}
	}
	return exact[0], true
}

func findAStock(items []eastMoneySuggestItem, quoteIDPrefix string) (eastMoneySuggestItem, bool) {
	for _, item := range items {
		if item.Classify == "AStock" && strings.HasPrefix(item.QuoteID, quoteIDPrefix) {
			return item, true
		}
	}
	return eastMoneySuggestItem{}, false
}

func isSixDigits(code string) bool {
	if len(code) != 6 {
		return false
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

type eastMoneySuggestItem struct {
	Code     string `json:"Code"`
	Name     string `json:"Name"`
	Classify string `json:"Classify"`
	QuoteID  string `json:"QuoteID"`
}

type eastMoneySuggestResponse struct {
	QuotationCodeTable struct {
		Data []eastMoneySuggestItem `json:"Data"`
	} `json:"QuotationCodeTable"`
}
```

注意：`httpStatusBadRequest` 是包内已有常量，不要重复定义。

- [ ] **Step 4: 跑测试确认全部通过**

Run: `cd backend && go test ./internal/infrastructure/marketdata/ -v`
Expected: 全部 PASS（含原有 fund_searcher / fund_validator / provider 测试）。

- [ ] **Step 5: Commit**

```bash
git add backend/internal/infrastructure/marketdata/name_resolver.go backend/internal/infrastructure/marketdata/name_resolver_test.go
git commit -m "fix(marketdata): 持仓名称解析只接受精确代码匹配并按市场消歧"
```

---

### Task 2: 后端端点 GET /api/securities/resolve-name

**Files:**
- Create: `backend/internal/interfaces/http/handlers_security_name.go`
- Create: `backend/internal/interfaces/http/handlers_security_name_test.go`
- Modify: `backend/internal/interfaces/http/router.go`（RouterArgs 约第 44 行前加字段；约第 97 行后注册路由）
- Modify: `backend/main.go`（约第 321 行 RouterArgs 字面量内加一行）

- [ ] **Step 1: 写失败的测试**

创建 `handlers_security_name_test.go`：

```go
package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeNameResolver struct {
	name string
	err  error
}

func (f fakeNameResolver) ResolveName(_ context.Context, _ string) (string, error) {
	return f.name, f.err
}

func newSecurityNameRouter(resolver fakeNameResolver) http.Handler {
	return newTestRouter(RouterArgs{
		SecurityNameHandler: NewSecurityNameHandler(resolver),
		AllowedOrigins:      []string{"http://localhost:5173"},
	})
}

func TestSecurityNameResolveOK(t *testing.T) {
	router := newSecurityNameRouter(fakeNameResolver{name: "贵州茅台"})
	req := httptest.NewRequest(http.MethodGet, "/api/securities/resolve-name?code=600519", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "贵州茅台") {
		t.Fatalf("resolve: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestSecurityNameResolveMissingCode(t *testing.T) {
	router := newSecurityNameRouter(fakeNameResolver{})
	req := httptest.NewRequest(http.MethodGet, "/api/securities/resolve-name", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestSecurityNameResolveUpstreamError(t *testing.T) {
	router := newSecurityNameRouter(fakeNameResolver{err: errors.New("boom")})
	req := httptest.NewRequest(http.MethodGet, "/api/securities/resolve-name?code=600519", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", rec.Code)
	}
}
```

- [ ] **Step 2: 跑测试确认编译失败**

Run: `cd backend && go test ./internal/interfaces/http/ -run TestSecurityName -v`
Expected: 编译错误 `undefined: NewSecurityNameHandler` / `SecurityNameHandler`。

- [ ] **Step 3: 实现 handler**

创建 `handlers_security_name.go`：

```go
package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// SecurityNameResolver resolves a security code to its Chinese display name.
// Satisfied by marketdata.NameResolver.
type SecurityNameResolver interface {
	ResolveName(ctx context.Context, code string) (string, error)
}

type SecurityNameHandler struct {
	resolver SecurityNameResolver
}

func NewSecurityNameHandler(resolver SecurityNameResolver) SecurityNameHandler {
	return SecurityNameHandler{resolver: resolver}
}

// Resolve 供前端录入持仓时实时回显中文名；解析不到时 name 为空字符串。
func (h SecurityNameHandler) Resolve(c *gin.Context) {
	code := strings.TrimSpace(c.Query("code"))
	if code == "" {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "code is required")
		return
	}
	name, err := h.resolver.ResolveName(c.Request.Context(), code)
	if err != nil {
		writeError(c, http.StatusBadGateway, "UPSTREAM_ERROR", "name resolution failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"name": name})
}
```

修改 `router.go`：RouterArgs 结构体在 `NewsHandler NewsHandler` 一行后加：

```go
	SecurityNameHandler    SecurityNameHandler
```

路由注册：在 `api.GET("/assets/quote", handler.GetQuote)`（约第 97 行）后加：

```go
		api.GET("/securities/resolve-name", args.SecurityNameHandler.Resolve)
```

- [ ] **Step 4: 跑测试确认通过**

Run: `cd backend && go test ./internal/interfaces/http/ -run TestSecurityName -v`
Expected: 3 个测试 PASS。

- [ ] **Step 5: 接线 main.go**

`backend/main.go` 约第 321 行的 `httpapi.RouterArgs{...}` 字面量中（`NewsHandler:` 附近）加一行：

```go
		SecurityNameHandler: httpapi.NewSecurityNameHandler(nameResolver),
```

`nameResolver` 已在 main.go:76 创建，`marketdata.NameResolver.ResolveName` 的签名与接口一致，无需适配。

- [ ] **Step 6: 全量后端测试 + 编译**

Run: `cd backend && go build ./... && go test ./...`
Expected: 编译通过，全部 PASS。

- [ ] **Step 7: Commit**

```bash
git add backend/internal/interfaces/http/handlers_security_name.go backend/internal/interfaces/http/handlers_security_name_test.go backend/internal/interfaces/http/router.go backend/main.go
git commit -m "feat(api): 新增 /securities/resolve-name 供前端回显持仓中文名"
```

---

### Task 3: 前端 API client

**Files:**
- Create: `frontend/src/lib/security-name-api.ts`
- Create: `frontend/src/lib/security-name-api.test.ts`

- [ ] **Step 1: 写失败的测试**

创建 `security-name-api.test.ts`（沿用 `portfolio-import-api.test.ts` 的 axios mock 模式）：

```ts
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('security-name-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => vi.clearAllMocks())

  it('resolves a code to its name', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: { name: '贵州茅台' } })
    const { resolveSecurityName } = await import('./security-name-api')
    await expect(resolveSecurityName('600519')).resolves.toBe('贵州茅台')
    expect(mockedAxios.get).toHaveBeenCalledWith('/securities/resolve-name', { params: { code: '600519' } })
  })

  it('returns empty string when name missing', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: {} })
    const { resolveSecurityName } = await import('./security-name-api')
    await expect(resolveSecurityName('ZZZZ')).resolves.toBe('')
  })
})
```

- [ ] **Step 2: 跑测试确认失败**

Run: `cd frontend && npx vitest run src/lib/security-name-api.test.ts`
Expected: FAIL（模块不存在）。

- [ ] **Step 3: 实现**

创建 `security-name-api.ts`：

```ts
import { createClient } from './http'

const client = createClient(10_000)

// 录入持仓时实时回显中文名；后端解析不到时返回空字符串。
export async function resolveSecurityName(code: string): Promise<string> {
  const { data } = await client.get<{ name: string }>('/securities/resolve-name', { params: { code } })
  return data.name ?? ''
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `cd frontend && npx vitest run src/lib/security-name-api.test.ts`
Expected: 2 个测试 PASS。

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/security-name-api.ts frontend/src/lib/security-name-api.test.ts
git commit -m "feat(frontend): resolveSecurityName API client"
```

---

### Task 4: HoldingsEditor 名称回显

**Files:**
- Modify: `frontend/src/components/HoldingsEditor.tsx`
- Create: `frontend/src/components/HoldingsEditor.test.tsx`

- [ ] **Step 1: 写失败的测试**

创建 `HoldingsEditor.test.tsx`：

```tsx
import { describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'

import { HoldingsEditor } from './HoldingsEditor'
import type { HoldingDraft } from '../types'

vi.mock('@/lib/security-name-api', () => ({
  resolveSecurityName: vi.fn(async (code: string) => (code === '600519' ? '贵州茅台' : '')),
}))

function Wrapper() {
  const [holdings, setHoldings] = useState<HoldingDraft[]>([{ code: '', amount: '' }])
  return <HoldingsEditor holdings={holdings} error="" isAnalyzing={false} onChange={setHoldings} onAnalyze={() => {}} />
}

describe('HoldingsEditor name hint', () => {
  it('shows the resolved name after typing a code', async () => {
    const user = userEvent.setup()
    render(<Wrapper />)
    await user.type(screen.getByPlaceholderText('代码，如 005827 / AAPL'), '600519')
    // 防抖 500ms 后出现回显
    await waitFor(() => expect(screen.getByText('贵州茅台')).toBeTruthy(), { timeout: 3000 })
  })

  it('shows 未识别 when nothing matches', async () => {
    const user = userEvent.setup()
    render(<Wrapper />)
    await user.type(screen.getByPlaceholderText('代码，如 005827 / AAPL'), 'ZZZZ')
    await waitFor(() => expect(screen.getByText('未识别')).toBeTruthy(), { timeout: 3000 })
  })
})
```

注意：若 `HoldingDraft` 不在 `frontend/src/types`（import 报错），用 `grep -rn "HoldingDraft" frontend/src/types*` 找到实际路径修正 import。

- [ ] **Step 2: 跑测试确认失败**

Run: `cd frontend && npx vitest run src/components/HoldingsEditor.test.tsx`
Expected: FAIL（找不到 `贵州茅台` / `未识别` 文本）。

- [ ] **Step 3: 实现回显**

修改 `HoldingsEditor.tsx`：

文件顶部 import 区改为：

```tsx
import { useEffect, useState } from 'react'
import { Loader2, Plus, Trash2 } from 'lucide-react'

import { resolveSecurityName } from '@/lib/security-name-api'
import type { HoldingDraft } from '../types'
```

在文件末尾（`HoldingsEditor` 组件之后）加子组件：

```tsx
// 代码输入防抖 500ms 后回显解析出的中文名；effect cleanup 同时承担
// 防抖取消与过期响应丢弃（旧 code 的响应不会覆盖新输入）。
function HoldingNameHint({ code }: { code: string }) {
  const [name, setName] = useState<string | null>(null)

  useEffect(() => {
    setName(null)
    const trimmed = code.trim()
    if (!trimmed) return
    let cancelled = false
    const timer = setTimeout(() => {
      resolveSecurityName(trimmed.toUpperCase())
        .then((resolved) => {
          if (!cancelled) setName(resolved)
        })
        .catch(() => {
          if (!cancelled) setName(null)
        })
    }, 500)
    return () => {
      cancelled = true
      clearTimeout(timer)
    }
  }, [code])

  if (name === null) return null
  return name ? (
    <p className="mt-1 truncate text-xs text-muted-foreground">{name}</p>
  ) : (
    <p className="mt-1 text-xs text-muted-foreground">未识别</p>
  )
}
```

行内 JSX：把第一个 `<input ... value={holding.code} ... />`（原第 40-46 行）包进一个 div 并挂上 hint，同时给行容器加 `items-start`（防止回显撑高时删除按钮拉伸）：

```tsx
          <div key={index} className="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_40px] items-start gap-2">
            <div className="min-w-0">
              <input
                type="text"
                placeholder="代码，如 005827 / AAPL"
                className="w-full min-w-0 rounded-md border border-input px-3 py-2 text-sm uppercase outline-none focus:border-ring"
                value={holding.code}
                onChange={(event) => updateHolding(index, 'code', event.target.value)}
              />
              <HoldingNameHint code={holding.code} />
            </div>
```

（金额输入与删除按钮不变。）

- [ ] **Step 4: 跑测试确认通过**

Run: `cd frontend && npx vitest run src/components/HoldingsEditor.test.tsx`
Expected: 2 个测试 PASS。

- [ ] **Step 5: Commit**

```bash
git add frontend/src/components/HoldingsEditor.tsx frontend/src/components/HoldingsEditor.test.tsx
git commit -m "feat(frontend): 持仓录入实时回显中文名"
```

---

### Task 5: 全量验证

- [ ] **Step 1: 后端全量**

Run: `cd backend && go build ./... && go test ./...`
Expected: 全部 PASS。

- [ ] **Step 2: 前端全量 + lint + build**

Run: `cd frontend && npm test && npm run lint && npm run build`
Expected: 测试全 PASS、lint 无 error、tsc + vite build 成功。
（注意：WSL 里需使用 nvm 的 Linux Node 22，勿用 Windows node.exe。）

- [ ] **Step 3: 端到端冒烟（可选但推荐）**

启动后端后（注意先 `unset http_proxy https_proxy` 再 curl 本地）：

```bash
curl -s "http://localhost:8080/api/securities/resolve-name?code=000001" -H "Authorization: Bearer <token>"
# 期望: {"name":"华夏成长混合"}
curl -s "http://localhost:8080/api/securities/resolve-name?code=000001.SZ" -H "Authorization: Bearer <token>"
# 期望: {"name":"平安银行"}
```

- [ ] **Step 4: 如有遗漏文件则补 commit**

```bash
git status --short   # 应为空；有遗漏则 add + commit
```
