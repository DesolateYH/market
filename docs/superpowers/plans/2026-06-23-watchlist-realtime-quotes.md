# 观察名单实时报价 + 点击跳分析 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让观察名单的每个标的展示实时报价 + 涨跌幅，并支持点击标的跳到快速分析（代码预填）。

**Architecture:** 纯前端方案（方案 1）。新增两个无副作用的工具模块（`quote-api` 取报价、`quote-display` 派生展示数据），名单页用 react-query `useQueries` 为每个代码并发拉报价、按行渲染。涨跌幅复用现有 `Delta` 组件（已实现红涨绿跌 `text-up`/`text-down`），因此 `quote-display` 只产出 `value` 字符串 + `changePct` 数字，颜色/箭头交给 `Delta`——这是对 spec 中 `direction` 字段的简化（DRY 复用现成组件）。零后端改动。

**Tech Stack:** React 18 + TypeScript、@tanstack/react-query v5、react-router-dom v6、axios、vitest + @testing-library/react、Tailwind。

**测试命令：** 单文件 `cd frontend && npx vitest run <path>`；全量 `cd frontend && npm test`。

---

## 文件结构

| 文件 | 责任 |
|---|---|
| `frontend/src/lib/quote-api.ts`（新增） | 仅负责 HTTP：`getQuote(code, tushareToken?)` → `AssetQuote`。无 UI、无格式化。 |
| `frontend/src/lib/quote-display.ts`（新增） | 纯函数：从异构 `AssetQuote` 派生 `{ label, value, changePct }`，并导出 A股代码判定 `looksLikeAShare`。无网络、无副作用。 |
| `frontend/src/pages/QuickAnalyzePage.tsx`（修改） | 新增「从 `?code=` 预填首个 holding」的初始化逻辑，其余不变。 |
| `frontend/src/pages/WatchlistsPage.tsx`（修改） | 编排：取 settings token、`useQueries` 拉报价、按行渲染、点击跳分析、刷新行情按钮。 |

所有任务均为前端，互不阻塞数据库/后端。建议按 Task 1 → 2 → 3 → 4 顺序实现（Task 4 依赖 1、2 的导出）。

---

## Task 1: `quote-api.ts` — 报价 HTTP 客户端

**Files:**
- Create: `frontend/src/lib/quote-api.ts`
- Test: `frontend/src/lib/quote-api.test.ts`

- [ ] **Step 1: Write the failing test**

`frontend/src/lib/quote-api.test.ts`：
```ts
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('quote-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => vi.clearAllMocks())

  it('getQuote GETs /assets/quote with code and token params', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: { code: '600519', name: '贵州茅台', close: 1680, pct_chg: 1.23 } })
    const { getQuote } = await import('./quote-api')
    const result = await getQuote('600519', 'tok')
    expect(result.code).toBe('600519')
    expect(mockedAxios.get).toHaveBeenCalledWith('/assets/quote', { params: { code: '600519', tushare_token: 'tok' } })
  })

  it('defaults tushare_token to empty string', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: { code: 'NVDA', name: 'NVDA', price: 120.5 } })
    const { getQuote } = await import('./quote-api')
    await getQuote('NVDA')
    expect(mockedAxios.get).toHaveBeenCalledWith('/assets/quote', { params: { code: 'NVDA', tushare_token: '' } })
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd frontend && npx vitest run src/lib/quote-api.test.ts`
Expected: FAIL（`Cannot find module './quote-api'` 或解析错误）。

- [ ] **Step 3: Write minimal implementation**

`frontend/src/lib/quote-api.ts`：
```ts
import axios from 'axios'
import type { AssetQuote } from '@/types'

const client = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 30_000,
})

export async function getQuote(code: string, tushareToken = ''): Promise<AssetQuote> {
  const { data } = await client.get<AssetQuote>('/assets/quote', {
    params: { code, tushare_token: tushareToken },
  })
  return data
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd frontend && npx vitest run src/lib/quote-api.test.ts`
Expected: PASS（2 passed）。

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/quote-api.ts frontend/src/lib/quote-api.test.ts
git commit -m "feat(watchlist): add getQuote API client"
```

---

## Task 2: `quote-display.ts` — 派生展示数据（纯函数）

**Files:**
- Create: `frontend/src/lib/quote-display.ts`
- Test: `frontend/src/lib/quote-display.test.ts`

派生规则：
- 价格：`price`（美股）→ `close`（A股）→ `estimate_value`（基金）→ `net_value`（基金），均取第一个非空。
- 涨跌幅：`pct_chg`（A股）→ `estimate_growth`（基金，字符串转数字）→ 由 `price`/`close` 计算（美股，两者都有时）。
- 货币符号：A股 6 位数字 → `¥`；`currency === 'USD'` → `$`；`'HKD'` → `HK$`；否则空。
- `label`：`name` 非空则用 `name`，否则用 `code`。

- [ ] **Step 1: Write the failing test**

`frontend/src/lib/quote-display.test.ts`：
```ts
import { describe, expect, it } from 'vitest'
import { looksLikeAShare, toQuoteDisplay } from './quote-display'

describe('looksLikeAShare', () => {
  it('matches 6-digit numeric codes', () => {
    expect(looksLikeAShare('600519')).toBe(true)
    expect(looksLikeAShare('000001')).toBe(true)
  })
  it('rejects tickers and non-6-digit strings', () => {
    expect(looksLikeAShare('NVDA')).toBe(false)
    expect(looksLikeAShare('00700')).toBe(false)
  })
})

describe('toQuoteDisplay', () => {
  it('A-share: uses close + pct_chg with ¥', () => {
    const d = toQuoteDisplay({ code: '600519', name: '贵州茅台', close: 1680, pct_chg: 1.23 })
    expect(d).toEqual({ label: '贵州茅台', value: '¥1,680.00', changePct: 1.23 })
  })
  it('US stock: uses price with $, computes change from price/close', () => {
    const d = toQuoteDisplay({ code: 'NVDA', name: 'NVIDIA', price: 120.5, close: 121, currency: 'USD' })
    expect(d.label).toBe('NVIDIA')
    expect(d.value).toBe('$120.50')
    expect(d.changePct).toBeCloseTo(-0.413, 2)
  })
  it('fund: prefers estimate_value + estimate_growth with ¥', () => {
    const d = toQuoteDisplay({ code: '005827', name: '易方达蓝筹', net_value: '2.5430', estimate_value: '2.5600', estimate_growth: '0.67' })
    expect(d).toEqual({ label: '易方达蓝筹', value: '¥2.56', changePct: 0.67 })
  })
  it('falls back to code label and null fields when data is missing', () => {
    const d = toQuoteDisplay({ code: 'XYZ', name: '' })
    expect(d).toEqual({ label: 'XYZ', value: null, changePct: null })
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd frontend && npx vitest run src/lib/quote-display.test.ts`
Expected: FAIL（`Cannot find module './quote-display'`）。

- [ ] **Step 3: Write minimal implementation**

`frontend/src/lib/quote-display.ts`：
```ts
import type { AssetQuote } from '@/types'

export type QuoteDisplay = {
  label: string
  value: string | null
  changePct: number | null
}

/** A-share codes are 6-digit numeric (e.g. 600519, 000001). */
export function looksLikeAShare(code: string): boolean {
  return /^\d{6}$/.test(code)
}

function parseNum(value?: string): number | null {
  if (value == null || value === '') return null
  const n = Number(value)
  return Number.isFinite(n) ? n : null
}

function currencySymbol(quote: AssetQuote): string {
  if (looksLikeAShare(quote.code)) return '¥'
  if (quote.currency === 'USD') return '$'
  if (quote.currency === 'HKD') return 'HK$'
  return ''
}

function deriveValue(quote: AssetQuote): string | null {
  const num =
    quote.price ??
    quote.close ??
    parseNum(quote.estimate_value) ??
    parseNum(quote.net_value)
  if (num == null) return null
  const formatted = num.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
  return `${currencySymbol(quote)}${formatted}`
}

function deriveChangePct(quote: AssetQuote): number | null {
  if (typeof quote.pct_chg === 'number') return quote.pct_chg
  const growth = parseNum(quote.estimate_growth)
  if (growth != null) return growth
  if (typeof quote.price === 'number' && typeof quote.close === 'number' && quote.close !== 0) {
    return ((quote.price - quote.close) / quote.close) * 100
  }
  return null
}

export function toQuoteDisplay(quote: AssetQuote): QuoteDisplay {
  const label = quote.name && quote.name.trim() ? quote.name : quote.code
  return { label, value: deriveValue(quote), changePct: deriveChangePct(quote) }
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd frontend && npx vitest run src/lib/quote-display.test.ts`
Expected: PASS（looksLikeAShare 2 + toQuoteDisplay 4）。

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/quote-display.ts frontend/src/lib/quote-display.test.ts
git commit -m "feat(watchlist): add quote-display deriver"
```

---

## Task 3: QuickAnalyzePage 从 `?code=` 预填

**Files:**
- Modify: `frontend/src/pages/QuickAnalyzePage.tsx`（import 行 + holdings 初始化）
- Test: `frontend/src/pages/QuickAnalyzePage.test.tsx`（新建）

- [ ] **Step 1: Write the failing test**

`frontend/src/pages/QuickAnalyzePage.test.tsx`：
```tsx
import { describe, expect, it, vi, afterEach } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'

vi.mock('@/components/task-center-context', () => ({
  useTaskCenter: () => ({ enqueueQuickAnalysis: vi.fn(), getTask: () => undefined }),
}))
vi.mock('@/lib/settings-api', () => ({
  fetchSettings: vi.fn().mockResolvedValue({
    ai_config: { provider: 'openai_compatible', base_url: 'http://x', api_key: 'k', model_name: 'm', tushare_token: '' },
    source_config: { market_quotes_enabled: true, information_sources: [] },
  }),
  isAIConfigReady: () => true,
}))

import { QuickAnalyzePage } from './QuickAnalyzePage'

function renderAt(path: string) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[path]}>
        <QuickAnalyzePage />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

afterEach(() => cleanup())

describe('QuickAnalyzePage', () => {
  it('prefills the code input from ?code=', () => {
    renderAt('/quick-analyze?code=600519')
    expect(screen.getByDisplayValue('600519')).toBeInTheDocument()
  })
  it('leaves the code input empty without a query param', () => {
    renderAt('/quick-analyze')
    expect(screen.getByPlaceholderText(/代码/)).toHaveValue('')
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd frontend && npx vitest run src/pages/QuickAnalyzePage.test.tsx`
Expected: FAIL（首个用例找不到 displayValue `600519`，因为当前页固定初始化为空 code）。

- [ ] **Step 3: Write minimal implementation**

修改 `frontend/src/pages/QuickAnalyzePage.tsx`：

3a. 第 2 行 import 增加 `useSearchParams`：
```tsx
import { Link, useSearchParams } from 'react-router-dom'
```

3b. 将 holdings 初始化（当前为 `const [holdings, setHoldings] = useState<HoldingDraft[]>([{ code: '', amount: '' }])`）替换为读取 URL 参数：
```tsx
  const [searchParams] = useSearchParams()
  const [holdings, setHoldings] = useState<HoldingDraft[]>(() => [
    { code: searchParams.get('code') ?? '', amount: '' },
  ])
```
（`useSearchParams` 这行放在组件内、`useTaskCenter()` 调用之后即可；`useState` 用惰性初始化只读一次。）

- [ ] **Step 4: Run test to verify it passes**

Run: `cd frontend && npx vitest run src/pages/QuickAnalyzePage.test.tsx`
Expected: PASS（2 passed）。

- [ ] **Step 5: Commit**

```bash
git add frontend/src/pages/QuickAnalyzePage.tsx frontend/src/pages/QuickAnalyzePage.test.tsx
git commit -m "feat(quick-analyze): prefill holding code from ?code= query param"
```

---

## Task 4: WatchlistsPage — 报价行 + 刷新 + 点击跳分析

**Files:**
- Modify: `frontend/src/pages/WatchlistsPage.tsx`（整体重写，逻辑保留 create/delete，替换 items 渲染并新增报价编排）
- Test: `frontend/src/pages/WatchlistsPage.test.tsx`（新建）

注意：本任务依赖 Task 1 的 `getQuote`、Task 2 的 `toQuoteDisplay`/`looksLikeAShare`，以及 Task 3 中 `/quick-analyze` 已能读 `?code=`。

- [ ] **Step 1: Write the failing test**

`frontend/src/pages/WatchlistsPage.test.tsx`：
```tsx
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Routes, Route, useSearchParams } from 'react-router-dom'

vi.mock('@/lib/watchlist-api', () => ({
  listWatchlists: vi.fn(),
  createWatchlist: vi.fn(),
  deleteWatchlist: vi.fn(),
}))
vi.mock('@/lib/quote-api', () => ({ getQuote: vi.fn() }))
vi.mock('@/lib/settings-api', () => ({ fetchSettings: vi.fn() }))

import { listWatchlists } from '@/lib/watchlist-api'
import { getQuote } from '@/lib/quote-api'
import { fetchSettings } from '@/lib/settings-api'
import { WatchlistsPage } from './WatchlistsPage'

function AnalyzeStub() {
  const [sp] = useSearchParams()
  return <div>ANALYZE:{sp.get('code')}</div>
}

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={['/watchlists']}>
        <Routes>
          <Route path="/watchlists" element={<WatchlistsPage />} />
          <Route path="/quick-analyze" element={<AnalyzeStub />} />
          <Route path="/settings" element={<div>SETTINGS</div>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('WatchlistsPage', () => {
  beforeEach(() => {
    vi.mocked(fetchSettings).mockResolvedValue({
      ai_config: { provider: 'openai_compatible', base_url: '', api_key: '', model_name: '', tushare_token: '' },
      source_config: { market_quotes_enabled: true, information_sources: [] },
    } as never)
    vi.mocked(listWatchlists).mockResolvedValue([
      { id: 'w1', name: '科技股', items: [{ code: '600519', note: '' }, { code: 'NVDA', note: '' }], created_at: '', updated_at: '' },
    ])
    vi.mocked(getQuote).mockImplementation((code: string) =>
      code === 'NVDA'
        ? Promise.resolve({ code: 'NVDA', name: 'NVIDIA', price: 120.5, close: 121, currency: 'USD' })
        : Promise.reject(new Error('token required')),
    )
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('renders a quote row with value', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('NVIDIA')).toBeInTheDocument())
    expect(screen.getByText('$120.50')).toBeInTheDocument()
  })

  it('shows a token hint linking to /settings for A-share rows when no token', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByRole('link', { name: /需配置 token/ })).toBeInTheDocument())
    expect(screen.getByRole('link', { name: /需配置 token/ })).toHaveAttribute('href', '/settings')
  })

  it('navigates to quick-analyze with the code when a row is clicked', async () => {
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    fireEvent.click(screen.getByText('NVIDIA'))
    await waitFor(() => expect(screen.getByText('ANALYZE:NVDA')).toBeInTheDocument())
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd frontend && npx vitest run src/pages/WatchlistsPage.test.tsx`
Expected: FAIL（当前页把代码渲染成纯 chip，没有 `NVIDIA`/`$120.50`/`需配置 token`/导航行为）。

- [ ] **Step 3: Write implementation（整体替换文件）**

`frontend/src/pages/WatchlistsPage.tsx` 完整内容：
```tsx
import { useMemo, useState } from 'react'
import { useMutation, useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import type { UseQueryResult } from '@tanstack/react-query'
import { Link, useNavigate } from 'react-router-dom'
import { Plus, RefreshCw, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Delta } from '@/components/Delta'
import { getQuote } from '@/lib/quote-api'
import { looksLikeAShare, toQuoteDisplay } from '@/lib/quote-display'
import { fetchSettings } from '@/lib/settings-api'
import {
  createWatchlist,
  deleteWatchlist,
  listWatchlists,
  type WatchlistItem,
} from '@/lib/watchlist-api'
import type { AssetQuote } from '@/types'

function QuoteRow({
  code,
  query,
  hasToken,
}: {
  code: string
  query?: UseQueryResult<AssetQuote>
  hasToken: boolean
}) {
  if (!query || query.isPending) {
    return (
      <>
        <span className="min-w-0 truncate text-sm">{code}</span>
        <span className="text-xs text-muted-foreground">加载中…</span>
      </>
    )
  }
  if (query.isError) {
    return (
      <>
        <span className="min-w-0 truncate text-sm">{code}</span>
        {!hasToken && looksLikeAShare(code) ? (
          <Link
            to="/settings"
            onClick={(e) => e.stopPropagation()}
            className="text-xs text-muted-foreground underline"
          >
            需配置 token
          </Link>
        ) : (
          <span className="text-xs text-muted-foreground">获取失败</span>
        )}
      </>
    )
  }
  const display = toQuoteDisplay(query.data)
  return (
    <>
      <span className="min-w-0 truncate text-sm font-medium text-foreground">{display.label}</span>
      <span className="flex shrink-0 items-center gap-3 tabular-nums">
        {display.value && <span className="text-sm text-foreground">{display.value}</span>}
        {display.changePct != null && <Delta value={display.changePct} percent arrow />}
      </span>
    </>
  )
}

export function WatchlistsPage() {
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const { data, isLoading } = useQuery({ queryKey: ['watchlists'], queryFn: listWatchlists })
  const { data: settings } = useQuery({ queryKey: ['settings'], queryFn: fetchSettings })
  const token = settings?.ai_config.tushare_token ?? ''

  const codes = useMemo(
    () => Array.from(new Set((data ?? []).flatMap((wl) => wl.items.map((it) => it.code)))),
    [data],
  )

  const quoteQueries = useQueries({
    queries: codes.map((code) => ({
      queryKey: ['quote', code, token],
      queryFn: () => getQuote(code, token),
      staleTime: 30_000,
      retry: false,
    })),
  })
  const quoteByCode = new Map<string, UseQueryResult<AssetQuote>>(
    codes.map((code, i) => [code, quoteQueries[i]]),
  )

  const [name, setName] = useState('')
  const [codesInput, setCodesInput] = useState('')
  const [error, setError] = useState('')

  const create = useMutation({
    mutationFn: () => {
      if (!name.trim()) throw new Error('请填写名称')
      const items: WatchlistItem[] = codesInput
        .split(/[,\s]+/)
        .map((c) => c.trim())
        .filter(Boolean)
        .map((code) => ({ code, note: '' }))
      return createWatchlist({ name: name.trim(), items })
    },
    onSuccess: () => {
      setName('')
      setCodesInput('')
      queryClient.invalidateQueries({ queryKey: ['watchlists'] })
    },
    onError: (err) => setError(err instanceof Error ? err.message : '创建失败'),
  })

  const del = useMutation({
    mutationFn: (id: string) => deleteWatchlist(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['watchlists'] }),
  })

  const goAnalyze = (code: string) => navigate(`/quick-analyze?code=${encodeURIComponent(code)}`)

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-foreground">观察名单</h1>
        <Button
          variant="outline"
          size="sm"
          onClick={() => queryClient.invalidateQueries({ queryKey: ['quote'] })}
        >
          <RefreshCw className="h-4 w-4" /> 刷新行情
        </Button>
      </div>

      <Card className="max-w-2xl">
        <CardHeader><CardTitle>新建观察名单</CardTitle></CardHeader>
        <CardContent>
          <form
            className="space-y-3"
            onSubmit={(e) => {
              e.preventDefault()
              setError('')
              create.mutate()
            }}
          >
            <Input placeholder="名称" value={name} onChange={(e) => setName(e.target.value)} />
            <Input
              placeholder="代码，逗号或空格分隔 (如 NVDA, TSM, 000001)"
              value={codesInput}
              onChange={(e) => setCodesInput(e.target.value)}
            />
            {error && <p className="text-sm text-destructive">{error}</p>}
            <Button type="submit" disabled={create.isPending}>
              <Plus className="h-4 w-4" /> 创建
            </Button>
          </form>
        </CardContent>
      </Card>

      {isLoading && <Skeleton className="h-32 w-full" />}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {data?.map((wl) => (
          <Card key={wl.id}>
            <CardHeader className="flex-row items-center justify-between">
              <CardTitle>{wl.name}</CardTitle>
              <Button variant="ghost" size="icon" onClick={() => del.mutate(wl.id)}>
                <Trash2 className="h-4 w-4" />
              </Button>
            </CardHeader>
            <CardContent>
              {wl.items.length === 0 ? (
                <span className="text-sm text-muted-foreground">无标的</span>
              ) : (
                <ul className="divide-y divide-border">
                  {wl.items.map((it) => (
                    <li key={it.code}>
                      <div
                        role="button"
                        tabIndex={0}
                        onClick={() => goAnalyze(it.code)}
                        onKeyDown={(e) => {
                          if (e.key === 'Enter' || e.key === ' ') {
                            e.preventDefault()
                            goAnalyze(it.code)
                          }
                        }}
                        className="flex cursor-pointer items-center justify-between gap-3 rounded-md px-2 py-2 hover:bg-accent"
                      >
                        <QuoteRow code={it.code} query={quoteByCode.get(it.code)} hasToken={!!token} />
                      </div>
                    </li>
                  ))}
                </ul>
              )}
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  )
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd frontend && npx vitest run src/pages/WatchlistsPage.test.tsx`
Expected: PASS（3 passed）。

- [ ] **Step 5: Full suite + typecheck**

Run: `cd frontend && npm test`
Expected: 全部通过（含既有用例）。
若项目有类型检查脚本（如 `npm run build` 或 `tsc --noEmit`），一并运行确保无类型错误。

- [ ] **Step 6: Commit**

```bash
git add frontend/src/pages/WatchlistsPage.tsx frontend/src/pages/WatchlistsPage.test.tsx
git commit -m "feat(watchlist): show live quotes per holding and click-to-analyze"
```

---

## Self-Review（已执行）

- **Spec coverage：** 报价接口封装（Task 1）✓；异构报价归一 + 红涨绿跌（Task 2 + 复用 `Delta`）✓；名单页每行报价 + 页面级刷新 + 点击跳分析（Task 4）✓；无 token 时 A股行 `需配置 token` 跳 `/settings`（Task 4 `QuoteRow`）✓；快速分析 `?code=` 预填（Task 3）✓；基金/美股不受 token 影响（`getQuote` 透传空 token，后端忽略）✓。
- **与 spec 的有意偏差：** `QuoteDisplay` 去掉 `direction` 字段，改为复用既有 `Delta` 组件渲染方向与颜色（DRY）。`刷新行情` 用页面级一个按钮 `invalidateQueries(['quote'])`。
- **Placeholder scan：** 无 TBD/TODO，所有步骤含可运行的完整代码与命令。
- **Type consistency：** `getQuote(code, tushareToken?)`、`toQuoteDisplay → { label, value, changePct }`、`looksLikeAShare(code)` 在 Task 4 中调用签名一致；输入框 state 由 `codes` 改名为 `codesInput`，避免与报价用的 `codes` 变量冲突。
- **范围：** 不动 `note` 字段、不做自动轮询、不加后端批量接口、不做其它模块改动。
