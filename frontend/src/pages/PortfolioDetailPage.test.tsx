import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type React from 'react'
import { MemoryRouter, Routes, Route } from 'react-router-dom'
import { PortfolioDetailPage, HoldingsTab } from './PortfolioDetailPage'
import { withMobileViewport } from '@/test/viewport'

vi.mock('@/lib/portfolio-api', () => ({
  getPortfolio: vi.fn(),
  deletePortfolio: vi.fn(),
  createPortfolio: vi.fn(),
  listRuns: vi.fn().mockResolvedValue([]),
  deleteRun: vi.fn(),
  portfolioExportUrl: (id: string, format: 'json' | 'csv' = 'json') =>
    `/api/portfolios/${id}/export${format === 'csv' ? '?format=csv' : ''}`,
  setPortfolioArchived: vi.fn(),
  // The overview mounts the position-changes card, which fetches on its own.
  getPositionChanges: vi.fn().mockResolvedValue({
    from_date: '', to_date: '', changes: [], unchanged: 0, unattributed: 0, snapshot_count: 0,
    note: '这段时间内只有不到两天的市值记录，无法比较。',
  }),
}))
vi.mock('@/lib/performance-api', () => ({ getPerformance: vi.fn().mockResolvedValue({ points: [], cumulative_return_pct: 0, max_drawdown_pct: 0, start_value: 0, end_value: 0, count: 0 }) }))
import { getPerformance } from '@/lib/performance-api'
vi.mock('@/lib/alert-api', async (importOriginal) => ({ ...(await importOriginal() as object), listAlerts: vi.fn().mockResolvedValue([]) }))
vi.mock('@/components/RecommendationTab', () => ({ RecommendationTab: () => <div>调仓建议内容</div> }))
vi.mock('@/lib/quote-api', () => ({ getQuote: vi.fn().mockRejectedValue(new Error('no quote')) }))
vi.mock('@/lib/news-api', async (importOriginal) => ({
  ...(await importOriginal() as object),
  listRelevantNews: vi.fn().mockResolvedValue([]),
}))
vi.mock('@/lib/trade-api', async (importOriginal) => ({
  ...(await importOriginal() as object),
  listTrades: vi.fn().mockResolvedValue({ trades: [], basis: { by_code: [], net_invested: 0, realized_pnl: 0 } }),
  // The overview tab reads it for this book's P&L card; left real it would make a
  // request out of jsdom.
  listRealizedByPortfolio: vi.fn().mockResolvedValue([]),
}))
// The download is a button that fetches a short-lived ticket first, so the URL is
// never in the DOM — asserting on what it asks to download is the real contract.
vi.mock('@/lib/auth-token', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/auth-token')>()),
  openDownload: vi.fn(),
}))
import { getPortfolio, createPortfolio, listRuns, deleteRun, setPortfolioArchived } from '@/lib/portfolio-api'
import { listRelevantNews } from '@/lib/news-api'
import { listRealizedByPortfolio, listTrades } from '@/lib/trade-api'
import { acceptConfirm, rejectConfirm } from '@/test/confirm'
import { openDownload } from '@/lib/auth-token'

const TODAY = (() => {
  const d = new Date()
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
})()


function renderAt(path: string) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[path]}>
        <Routes><Route path="/portfolios/:id" element={<PortfolioDetailPage />} /></Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

// HoldingsTab links each code to its asset detail page, so it needs Router
// context even when rendered on its own.
function renderHoldings(ui: React.ReactElement) {
  return render(<MemoryRouter>{ui}</MemoryRouter>)
}

describe('PortfolioDetailPage workbench', () => {
  beforeEach(() => {
    vi.mocked(getPortfolio).mockResolvedValue({
      id: 'p1', name: '核心组合', description: '长期',
      cash_amount: 300, risk_profile: 'balanced',
      holdings: [{ code: '110011', amount: 1000 }, { code: '600519', amount: 2000 }],
    } as never)
  })
  afterEach(() => cleanup())

  it('renders portfolio name and the overview tab by default', async () => {
    renderAt('/portfolios/p1')
    await waitFor(() => expect(screen.getByText('核心组合')).toBeInTheDocument())
    expect(screen.getByText('110011')).toBeInTheDocument()
  })

  it('duplicates the portfolio with a copied name and holdings', async () => {
    vi.mocked(createPortfolio).mockResolvedValue({ id: 'p2' })
    renderAt('/portfolios/p1')
    await waitFor(() => expect(screen.getByText('核心组合')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '更多操作' }))
    fireEvent.click(screen.getByRole('button', { name: /复制/ }))
    await waitFor(() =>
      expect(createPortfolio).toHaveBeenCalledWith({
        name: '核心组合 副本',
        description: '长期',
        cash_amount: 300,
        risk_profile: 'balanced',
        holdings: [{ code: '110011', amount: 1000 }, { code: '600519', amount: 2000 }],
      }),
    )
  })

  /**
   * The Android back gesture closes whatever is open before it navigates, and it
   * finds the open layer in the DOM. This menu has no `role="menu"` — on purpose,
   * it does not implement arrow-key navigation — so it says so with an
   * attribute instead. Without it, backing out of an open 删除组合 menu took the
   * page away underneath it, or exited the app with the menu still on screen.
   */
  it('打开的操作菜单让安卓返回键找得到，并被 Escape 关掉', async () => {
    renderAt('/portfolios/p1')
    await waitFor(() => expect(screen.getByText('核心组合')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '更多操作' }))

    expect(screen.getByRole('button', { name: /删除组合/ })).toBeInTheDocument()
    expect(document.querySelector('[data-back-dismissable]')).not.toBeNull()

    // The same event useAndroidBack dispatches.
    fireEvent.keyDown(document, { key: 'Escape' })

    await waitFor(() => expect(document.querySelector('[data-back-dismissable]')).toBeNull())
  })

  // Buttons, not links: each URL needs a short-lived ticket fetched first, so the
  // session token never reaches a query string nginx would log.
  it('offers JSON and CSV exports', async () => {
    renderAt('/portfolios/p1')
    await waitFor(() => expect(screen.getByText('核心组合')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '更多操作' }))

    fireEvent.click(screen.getByRole('button', { name: /导出 JSON/ }))
    expect(vi.mocked(openDownload).mock.calls.at(-1)?.[0]).toContain('/portfolios/p1/export')

    fireEvent.click(screen.getByRole('button', { name: '更多操作' }))
    fireEvent.click(screen.getByRole('button', { name: /导出 CSV/ }))
    expect(vi.mocked(openDownload).mock.calls.at(-1)?.[0]).toContain('format=csv')
  })

  // Six buttons in one row, with 删除 sitting immediately after 导出 CSV.
  // Only the first two are things anyone does more than once.
  it('keeps only the two everyday actions in the header row', async () => {
    renderAt('/portfolios/p1')
    await waitFor(() => expect(screen.getByText('核心组合')).toBeInTheDocument())
    expect(screen.getByRole('link', { name: /发起分析/ })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '编辑' })).toBeInTheDocument()
    // Everything destructive or occasional is behind the overflow.
    expect(screen.queryByRole('button', { name: /删除/ })).toBeNull()
    expect(screen.queryByRole('link', { name: /导出 CSV/ })).toBeNull()
  })

  it('closes the overflow menu on Escape', async () => {
    renderAt('/portfolios/p1')
    await waitFor(() => expect(screen.getByText('核心组合')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '更多操作' }))
    expect(screen.getByRole('button', { name: /删除/ })).toBeInTheDocument()
    fireEvent.keyDown(document, { key: 'Escape' })
    expect(screen.queryByRole('button', { name: /删除/ })).toBeNull()
  })

  // The page opened to answer "how is this book doing", and printed the name,
  // the description, and six buttons. The money was in the table footer.
  it('puts the book value in the header', async () => {
    renderAt('/portfolios/p1')
    const header = await screen.findByTestId('portfolio-summary')
    expect(within(header).getByText('¥3,300')).toBeInTheDocument()
    expect(within(header).getByText(/持仓 ¥3,000 · 现金 ¥300/)).toBeInTheDocument()
  })

  it('adds cumulative return to the header when the holdings carry a cost', async () => {
    vi.mocked(getPortfolio).mockResolvedValue({
      id: 'p1', name: '核心组合', description: '', cash_amount: 0, risk_profile: 'balanced',
      holdings: [
        { code: '110011', amount: 1200, cost_amount: 1000, holding_gain: 200 },
        { code: '600519', amount: 500 },
      ],
    } as never)
    renderAt('/portfolios/p1')
    const header = await screen.findByTestId('portfolio-summary')
    expect(within(header).getByText('+200')).toBeInTheDocument()
    expect(within(header).getByText('+20.00%')).toBeInTheDocument()
  })

  it('leaves cumulative return out when no holding carries a cost', async () => {
    renderAt('/portfolios/p1')
    const header = await screen.findByTestId('portfolio-summary')
    expect(within(header).queryByText('累计收益')).toBeNull()
  })

  it('switches to the 绩效 tab', async () => {
    const user = userEvent.setup()
    renderAt('/portfolios/p1')
    await waitFor(() => expect(screen.getByText('核心组合')).toBeInTheDocument())
    await user.click(screen.getByRole('tab', { name: '绩效' }))
    await waitFor(() => expect(screen.getByRole('tab', { name: '绩效' })).toHaveAttribute('data-state', 'active'))
  })

  it('honors ?tab=history from the URL', async () => {
    renderAt('/portfolios/p1?tab=history')
    await waitFor(() => expect(screen.getByRole('tab', { name: '历史' })).toHaveAttribute('data-state', 'active'))
  })

  it('honors ?tab=recommendations from the URL', async () => {
    renderAt('/portfolios/p1?tab=recommendations')
    await waitFor(() => expect(screen.getByRole('tab', { name: '调仓建议' })).toHaveAttribute('data-state', 'active'))
    expect(screen.getByText('调仓建议内容')).toBeInTheDocument()
  })

  // 累计收益 is paper gain on what is still held; a summary that omits banked
  // profit reads as the whole picture when it is half of it.
  it('shows realized P&L in the summary once a ledger exists', async () => {
    vi.mocked(listTrades).mockResolvedValue({
      trades: [{
        id: 't1', portfolio_id: 'p1', code: '005827', side: 'sell',
        trade_date: '2026-07-01', amount: 900, created_at: '2026-07-01T00:00:00Z',
      }],
      basis: { by_code: [], net_invested: -300, realized_pnl: 406.86, skipped_codes: ['110022'] },
    } as never)
    renderAt('/portfolios/p1')
    const header = await screen.findByTestId('portfolio-summary')
    await waitFor(() => expect(within(header).getByText('已实现盈亏')).toBeInTheDocument())
    expect(within(header).getByText('+407')).toBeInTheDocument()
    expect(within(header).getByText(/不含 1 个无法摊销成本的标的/)).toBeInTheDocument()
  })

  it('hides it entirely when the portfolio has no ledger', async () => {
    // mockResolvedValue, not Once, in the test above — reset it here rather than
    // inherit a ledger from a neighbour.
    vi.mocked(listTrades).mockResolvedValue({
      trades: [], basis: { by_code: [], net_invested: 0, realized_pnl: 0 },
    } as never)
    renderAt('/portfolios/p1')
    const header = await screen.findByTestId('portfolio-summary')
    await waitFor(() => expect(within(header).getByText('总资产')).toBeInTheDocument())
    expect(within(header).queryByText('已实现盈亏')).toBeNull()
  })
})

describe('HoldingsTab', () => {
  afterEach(() => cleanup())

  // The table is eight columns and `minWidth={720}`, so the page opened most
  // often opened onto a sideways swipe. What can regress is the phone branch
  // quietly collapsing back into it — the row list has its own tests.
  it('在手机上换成列表行，不再是要横滑的宽表', async () => {
    await withMobileViewport(() => {
      renderHoldings(<HoldingsTab holdings={[{ code: '600519', name: '贵州茅台', amount: 1000 }]} />)
      expect(screen.queryByRole('table')).toBeNull()
      expect(screen.getByRole('link', { name: /贵州茅台/ })).toHaveAttribute('href', '/assets/600519')
    })
  })

  it('renders a name column with a dash fallback for empty names', () => {

    renderHoldings(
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

  it('lets the holdings table scroll on its own instead of stretching the page', () => {
    renderHoldings(<HoldingsTab holdings={[{ code: '600519', name: '贵州茅台', amount: 1000 }]} />)
    expect(screen.getByRole('table').closest('.overflow-x-auto')).not.toBeNull()
  })

  it('right-aligns the numeric columns so digits line up', () => {
    renderHoldings(
      <HoldingsTab
        holdings={[
          { code: '600519', name: '贵州茅台', amount: 1000 },
          { code: '110011', name: '易方达', amount: 300000 },
        ]}
      />,
    )
    for (const text of ['1,000', '300,000', '301,000']) {
      const cell = screen.getByText(text)
      expect(cell.className, `${text} 单元格`).toMatch(/text-right/)
      expect(cell.className, `${text} 单元格`).toMatch(/tabular-nums/)
    }
    // The header has to move with the column or it drifts off the numbers.
    expect(screen.getByText('占比').closest('th')?.className).toMatch(/text-right/)
  })

  const withCost = [
    { code: '600519', name: '贵州茅台', amount: 3000, cost_amount: 2000, holding_gain: 1000 },
    { code: '110011', name: '易方达', amount: 1000, cost_amount: 1500, holding_gain: -500 },
  ]

  it('shows each holding own gain and return, not just the total', () => {
    renderHoldings(<HoldingsTab holdings={withCost} />)
    expect(screen.getByText('持有收益')).toBeInTheDocument()
    expect(screen.getByText('收益率')).toBeInTheDocument()
    expect(screen.getByText('+50.0%')).toBeInTheDocument() // 1000 / 2000
    expect(screen.getByText('-33.3%')).toBeInTheDocument() // -500 / 1500
  })

  it('sorts by gain so the drag on the portfolio surfaces', async () => {
    const user = userEvent.setup()
    renderHoldings(<HoldingsTab holdings={withCost} />)
    await user.click(screen.getByRole('button', { name: /持有收益/ }))  // desc
    const codesDesc = screen.getAllByRole('row').slice(1, 3).map((r) => r.textContent?.slice(0, 6))
    expect(codesDesc).toEqual(['600519', '110011'])
    await user.click(screen.getByRole('button', { name: /持有收益/ }))  // asc
    const codesAsc = screen.getAllByRole('row').slice(1, 3).map((r) => r.textContent?.slice(0, 6))
    expect(codesAsc).toEqual(['110011', '600519'])
  })

  it('leaves the gain columns out when no holding has cost data', () => {
    renderHoldings(<HoldingsTab holdings={[{ code: 'AAPL', amount: 500 }]} />)
    expect(screen.queryByText('持有收益')).toBeNull()
  })

  it('links each holding to a prefilled alert rule', () => {
    render(
      <MemoryRouter>
        <HoldingsTab holdings={[{ code: '600519', name: '贵州茅台', amount: 1000 }]} portfolioId="p1" />
      </MemoryRouter>,
    )
    const link = screen.getByRole('link', { name: '为 600519 设置告警' })
    expect(link).toHaveAttribute(
      'href',
      '/alerts/new?portfolio_id=p1&code=600519&name=%E8%B4%B5%E5%B7%9E%E8%8C%85%E5%8F%B0',
    )
  })

  it('offers a stop-loss link that carries the metric, direction and sign', () => {
    render(
      <MemoryRouter>
        <HoldingsTab holdings={[{ code: '600519', name: '贵州茅台', amount: 1000 }]} portfolioId="p1" />
      </MemoryRouter>,
    )
    const href = screen.getByRole('link', { name: '为 600519 设置止损' }).getAttribute('href') ?? ''
    const params = new URLSearchParams(href.slice(href.indexOf('?')))
    expect(params.get('metric')).toBe('holding_gain_pct')
    expect(params.get('comparator')).toBe('lt')
    // A stop-loss threshold must be negative; a positive one is a take-profit
    // that would fire the moment the position is up at all.
    expect(Number(params.get('threshold'))).toBeLessThan(0)
    expect(params.get('code')).toBe('600519')
    // The generic 设置告警 link stays alongside it.
    expect(screen.getByRole('link', { name: '为 600519 设置告警' })).toBeInTheDocument()
  })

  const manyHoldings = Array.from({ length: 9 }, (_, i) => ({
    code: `${600000 + i}`,
    name: i === 3 ? '贵州茅台' : `标的${i}`,
    amount: 1000 + i,
  }))

  it('offers a filter once the book is long enough to need one', async () => {
    const user = userEvent.setup()
    renderHoldings(<HoldingsTab holdings={manyHoldings} />)
    const box = screen.getByPlaceholderText('筛选代码或名称')

    await user.type(box, '茅台')
    const rows = screen.getAllByRole('row').slice(1, -1) // drop header + total
    expect(rows).toHaveLength(1)
    expect(rows[0].textContent).toContain('贵州茅台')
  })

  it('matches on code as well, case-insensitively', async () => {
    const user = userEvent.setup()
    renderHoldings(<HoldingsTab holdings={[...manyHoldings, { code: 'AAPL', name: '苹果', amount: 500 }]} />)
    await user.type(screen.getByPlaceholderText('筛选代码或名称'), 'aapl')
    const rows = screen.getAllByRole('row').slice(1, -1)
    expect(rows).toHaveLength(1)
    expect(rows[0].textContent).toContain('AAPL')
  })

  it('says so when the filter matches nothing', async () => {
    const user = userEvent.setup()
    renderHoldings(<HoldingsTab holdings={manyHoldings} />)
    await user.type(screen.getByPlaceholderText('筛选代码或名称'), 'zzzz')
    expect(screen.getByText(/没有匹配的持仓/)).toBeInTheDocument()
  })

  it('stays out of the way for a short book', () => {
    renderHoldings(<HoldingsTab holdings={[{ code: '600519', name: '贵州茅台', amount: 1000 }]} />)
    expect(screen.queryByPlaceholderText('筛选代码或名称')).toBeNull()
  })

  it('takes the day percent from the same source as the day amount', () => {
    // deriveChangePct prefers pct_chg — a fund's NAVCHGRT, i.e. the PREVIOUS
    // session — while the amount uses the intraday estimate. Same cell, and
    // during a session the two can carry opposite signs.
    const quotes = new Map([
      ['110011', { code: '110011', name: 'F', pct_chg: 0.67, date: '2026-07-27', estimate_growth: '-1.2' } as never],
    ])
    renderHoldings(<HoldingsTab holdings={[{ code: '110011', name: 'F', amount: 10000 }]} quoteByCode={quotes} />)
    // Row and footer both show it (single holding).
    expect(screen.getAllByText('-120').length).toBeGreaterThan(0) // 10000 × -1.2%
    expect(screen.getByText(/-1\.20%/)).toBeInTheDocument()
    expect(screen.queryByText(/\+0\.67%/)).toBeNull() // yesterday's NAV move
  })

  it('leaves the day total unknown when no holding could be priced today', () => {
    // Quotes arrived, but all of them are from a previous session: each row
    // shows — so the total must not claim a confident 0.
    const quotes = new Map([
      ['110011', { code: '110011', name: 'F', pct_chg: 5, date: '2020-01-01' } as never],
    ])
    renderHoldings(<HoldingsTab holdings={[{ code: '110011', name: 'F', amount: 10000 }]} quoteByCode={quotes} />)
    const footer = screen.getByText('总额').closest('tr')!
    expect(within(footer).queryByText('0')).toBeNull()
  })

  it('does not divide the total gain by a partial cost base', () => {
    // cost_amount and holding_gain are independent optional fields, so a book
    // where only some rows carry cost is normal. Putting a cost-less row's gain
    // in the numerator without its cost in the denominator inflates the return.
    renderHoldings(
      <HoldingsTab
        holdings={[
          { code: 'A', amount: 11000, cost_amount: 10000, holding_gain: 1000 },
          { code: 'B', amount: 5000, holding_gain: 5000 }, // gain, no cost
        ]}
      />,
    )
    const footer = screen.getByText('总额').closest('tr')!
    // 1000/10000 = +10.0%, not (1000+5000)/10000 = +60.0%
    expect(within(footer).getByText('+10.0%')).toBeInTheDocument()
    expect(within(footer).queryByText('+60.0%')).toBeNull()
  })

  it('shows per-holding weight and a total row', () => {
    renderHoldings(
      <HoldingsTab
        holdings={[
          { code: '110011', name: '易方达', amount: 1000 },
          { code: '600519', name: '贵州茅台', amount: 3000 },
        ]}
      />,
    )
    expect(screen.getByText('占比')).toBeInTheDocument()
    expect(screen.getByText('25.0%')).toBeInTheDocument()
    expect(screen.getByText('75.0%')).toBeInTheDocument()
    expect(screen.getByText('总额')).toBeInTheDocument()
    expect(screen.getByText((4000).toLocaleString())).toBeInTheDocument()
  })

  it('shows dash weights when the total amount is zero', () => {
    renderHoldings(<HoldingsTab holdings={[{ code: '600519', name: '贵州茅台', amount: 0 }]} />)
    expect(screen.getByText('占比')).toBeInTheDocument()
    // weight cells (row + total) fall back to the em dash instead of NaN%
    expect(screen.getAllByText('—').length).toBeGreaterThan(0)
    expect(screen.queryByText('NaN%')).not.toBeInTheDocument()
  })

  it('shows an estimated day P&L per holding and a portfolio total when quotes are given', () => {
    const quotes = new Map([
      ['110011', { code: '110011', pct_chg: 2, date: TODAY }],
      ['600519', { code: '600519', pct_chg: -1, date: TODAY }],
    ])
    renderHoldings(
      <HoldingsTab
        holdings={[
          { code: '110011', name: '易方达', amount: 1000 },
          { code: '600519', name: '贵州茅台', amount: 3000 },
        ]}
        quoteByCode={quotes as never}
      />,
    )
    expect(screen.getByText('今日')).toBeInTheDocument()
    expect(screen.getByText('+20')).toBeInTheDocument() // 1000 × +2%
    expect(screen.getByText('-30')).toBeInTheDocument() // 3000 × -1%
    expect(screen.getByText('-10')).toBeInTheDocument() // portfolio total day P&L
  })

  it('shows total holding gain and cumulative return when cost data is present', () => {
    renderHoldings(
      <HoldingsTab
        holdings={[
          { code: '110011', name: '易方达', amount: 1000, cost_amount: 1000, holding_gain: 100 },
          { code: '600519', name: '茅台', amount: 3000, cost_amount: 2000, holding_gain: -50 },
        ]}
      />,
    )
    // total gain = 100 + (-50) = 50; total cost = 3000; return = 50/3000 ≈ 1.7%
    const footer = screen.getByText('总额').closest('tr')!
    expect(within(footer).getByText('+50')).toBeInTheDocument()
    expect(within(footer).getByText('+1.7%')).toBeInTheDocument()
  })

  it('sorts holdings by amount (desc then asc) when the 金额 header is clicked', () => {
    renderHoldings(
      <HoldingsTab
        holdings={[
          { code: 'SMALL', name: '小', amount: 1000 },
          { code: 'BIG', name: '大', amount: 3000 },
        ]}
      />,
    )
    // default = input order: SMALL first
    let rows = screen.getAllByRole('row')
    expect(rows[1]).toHaveTextContent('SMALL')

    // first click → descending: BIG (3000) first
    fireEvent.click(screen.getByRole('button', { name: /金额/ }))
    rows = screen.getAllByRole('row')
    expect(rows[1]).toHaveTextContent('BIG')

    // second click → ascending: SMALL first again
    fireEvent.click(screen.getByRole('button', { name: /金额/ }))
    rows = screen.getAllByRole('row')
    expect(rows[1]).toHaveTextContent('SMALL')
  })

  it('shows cash and total assets when a cash amount is provided', () => {
    renderHoldings(<HoldingsTab holdings={[{ code: 'A', name: 'A', amount: 1000 }]} cash={500} />)
    expect(screen.getByText(/现金/)).toBeInTheDocument()
    // total assets = holdings 1000 + cash 500
    expect(screen.getByText(/1,500/)).toBeInTheDocument()
  })

  it('omits the return summary when no holding has cost data', () => {
    renderHoldings(<HoldingsTab holdings={[{ code: 'AAPL', amount: 500 }]} />)
    expect(screen.queryByText(/持有收益/)).not.toBeInTheDocument()
  })

  it('hides the day column entirely when no quotes resolved (empty map)', () => {
    renderHoldings(
      <HoldingsTab
        holdings={[{ code: '600519', name: '贵州茅台', amount: 1000 }]}
        quoteByCode={new Map() as never}
      />,
    )
    // An empty map means every quote query failed; showing an all-dash "今日"
    // column with a "0" total would imply a real zero P&L. Hide it instead.
    expect(screen.queryByText('今日')).not.toBeInTheDocument()
  })

  it('shows each holding day change percent alongside the ¥ P&L', () => {
    const quotes = new Map([['110011', { code: '110011', pct_chg: 2, date: TODAY }]])
    renderHoldings(
      <HoldingsTab holdings={[{ code: '110011', name: '易方达', amount: 1000 }]} quoteByCode={quotes as never} />,
    )
    expect(screen.getAllByText('+20').length).toBeGreaterThan(0) // 1000 × +2% in ¥
    expect(screen.getByText('+2.00%')).toBeInTheDocument() // the underlying day change %
  })

  it('summarises concentration and flags a dominant holding', () => {
    renderHoldings(
      <HoldingsTab
        holdings={[
          { code: 'BIG', name: '大', amount: 7000 },
          { code: 'MID', name: '中', amount: 2000 },
          { code: 'SMALL', name: '小', amount: 1000 },
        ]}
      />,
    )
    expect(screen.getByText(/最大持仓 BIG 70.0%/)).toBeInTheDocument()
    expect(screen.getByText(/有效持仓数 1.9/)).toBeInTheDocument()
    expect(screen.getByText('集中度偏高')).toBeInTheDocument()
  })

  it('shows no concentration warning for an evenly spread book', () => {
    renderHoldings(
      <HoldingsTab
        holdings={['A', 'B', 'C', 'D', 'E'].map((code) => ({ code, name: code, amount: 1000 }))}
      />,
    )
    expect(screen.getByText(/最大持仓 A 20.0%/)).toBeInTheDocument()
    expect(screen.queryByText('集中度偏高')).not.toBeInTheDocument()
  })

  it('omits the concentration line for a single holding', () => {
    renderHoldings(<HoldingsTab holdings={[{ code: 'ONLY', name: '独', amount: 1000 }]} />)
    expect(screen.queryByText(/最大持仓/)).not.toBeInTheDocument()
  })

  it('renders a dash in the day column when a holding has no quote', () => {
    const quotes = new Map([['110011', { code: '110011', pct_chg: 2, date: TODAY }]])
    renderHoldings(
      <HoldingsTab
        holdings={[
          { code: '110011', name: '易方达', amount: 1000 },
          { code: 'AAPL', name: '苹果', amount: 500 },
        ]}
        quoteByCode={quotes as never}
      />,
    )
    // 110011 row and the total both read +20 (AAPL contributes 0 to the total)
    expect(screen.getAllByText('+20').length).toBe(2)
    // AAPL has no quote → its day cell is a dash
    expect(screen.getAllByText('—').length).toBeGreaterThan(0)
  })
})

describe('PortfolioDetailPage holdings news', () => {
  afterEach(() => cleanup())

  it('lists news mentioning this portfolio\'s holdings', async () => {
    vi.mocked(getPortfolio).mockResolvedValue({
      id: 'p1', name: '核心组合', description: '', cash_amount: 0, risk_profile: 'balanced',
      holdings: [{ code: '600519', name: '贵州茅台', amount: 1000 }],
    } as never)
    vi.mocked(listRelevantNews).mockResolvedValue([
      { id: 'n1', title: '贵州茅台三季报超预期', url: 'https://x/1', source_key: 'sina', source_label: '新浪财经', category: '公司', published_at: 0, fetched_at: 0 },
    ])
    renderAt('/portfolios/p1')
    expect(await screen.findByText('相关资讯')).toBeInTheDocument()
    expect(await screen.findByRole('link', { name: /贵州茅台三季报超预期/ })).toHaveAttribute('href', 'https://x/1')
    expect(listRelevantNews).toHaveBeenCalledWith(5, 'p1')
  })

  it('hides the news card when nothing mentions the holdings', async () => {
    vi.mocked(listRelevantNews).mockResolvedValue([])
    renderAt('/portfolios/p1')
    await waitFor(() => expect(screen.getByText('核心组合')).toBeInTheDocument())
    await waitFor(() => expect(listRelevantNews).toHaveBeenCalled())
    expect(screen.queryByText('相关资讯')).not.toBeInTheDocument()
  })


  it('shows this month and the index comparison on the performance tab', async () => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: [{ t: '2026-03-01T00:00:00Z', value: 1000, cumulative_return_pct: 12, drawdown_pct: 2 }],
      cumulative_return_pct: 12, max_drawdown_pct: 2, start_value: 1000, end_value: 1120, count: 5,
      monthly_returns: [{ month: '2026-02', return_pct: 3 }, { month: '2026-03', return_pct: -1.25 }],
      benchmark: {
        code: 'sh000300', name: '沪深300', cumulative_return_pct: 4, excess_return_pct: 8,
        points: [{ t: '2026-03-01T00:00:00Z', return_pct: 4 }],
      },
    } as never)
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <MemoryRouter initialEntries={['/portfolios/p1?tab=performance']}>
          <Routes><Route path="/portfolios/:id" element={<PortfolioDetailPage />} /></Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    )
    // The comparison and the current month are the two numbers a daily visitor
    // wants; both previously required navigating to the full 绩效 page.
    expect(await screen.findByText('超额收益 (对比沪深300)')).toBeInTheDocument()
    expect(screen.getByText('+8.00%')).toBeInTheDocument()
    expect(screen.getByText('本月收益')).toBeInTheDocument()
    expect(screen.getByText('-1.25%')).toBeInTheDocument()
  })

  it('asks for the benchmark so the tab can show a comparison at all', async () => {
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <MemoryRouter initialEntries={['/portfolios/p1?tab=performance']}>
          <Routes><Route path="/portfolios/:id" element={<PortfolioDetailPage />} /></Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    )
    await waitFor(() => expect(getPerformance).toHaveBeenCalledWith('p1', 'all', expect.stringMatching(/^sh|sz/)))
  })
})

// Half a year of a 16:00 daily schedule is 180 identical-looking rows with a
// dozen AI timeouts buried in them. The tab has to let those be read apart and
// cleared out — the standalone 分析历史 page that could do it was unreachable.
describe('PortfolioDetailPage history tab', () => {
  const runs = [
    { id: 'r1', portfolio_id: 'p1', triggered_by: 'scheduled', status: 'completed', started_at: '2026-01-02T08:00:00Z', holdings_count: 7, warnings_count: 3, error_message: '' },
    { id: 'r2', portfolio_id: 'p1', triggered_by: 'manual', status: 'failed', started_at: '2026-01-01T08:00:00Z', holdings_count: 5, warnings_count: 0, error_message: 'AI 超时' },
  ]

  beforeEach(() => {
    vi.mocked(getPortfolio).mockResolvedValue({
      id: 'p1', name: '核心组合', description: '', cash_amount: 0, risk_profile: 'balanced', holdings: [],
    } as never)
    vi.mocked(listRuns).mockResolvedValue(runs as never)
  })
  afterEach(() => {
    cleanup()
    vi.mocked(listRuns).mockResolvedValue([])
  })

  it('shows the holdings and warning counts the old page had', async () => {
    renderAt('/portfolios/p1?tab=history')
    await waitFor(() => expect(screen.getByRole('cell', { name: '3' })).toBeInTheDocument())
    expect(screen.getByRole('columnheader', { name: '持仓' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: '警告' })).toBeInTheDocument()
    expect(screen.getByRole('cell', { name: '7' })).toBeInTheDocument()
    expect(screen.getByRole('cell', { name: '5' })).toBeInTheDocument()
  })

  it('marks a failed run so it can be picked out of a wall of rows', async () => {
    renderAt('/portfolios/p1?tab=history')
    const failed = await screen.findByRole('cell', { name: '失败' })
    expect(failed.className).toMatch(/text-destructive/)
    expect(screen.getByRole('cell', { name: '已完成' }).className).not.toMatch(/text-destructive/)
  })

  it('deletes a run after confirming, and leaves it alone when dismissed', async () => {
    vi.mocked(deleteRun).mockResolvedValue()
    renderAt('/portfolios/p1?tab=history')
    await waitFor(() => expect(screen.getAllByRole('button', { name: /删除/ })).toHaveLength(2))

    // The failed run is the second row; deleting it is the whole point.
    fireEvent.click(screen.getAllByRole('button', { name: /删除/ })[1])
    await screen.findByRole('dialog')
    rejectConfirm()
    expect(deleteRun).not.toHaveBeenCalled()

    fireEvent.click(screen.getAllByRole('button', { name: /删除/ })[1])
    await screen.findByRole('dialog')
    acceptConfirm()
    await waitFor(() => expect(deleteRun).toHaveBeenCalledWith('r2'))
  })

  it('refetches the list once a run is gone', async () => {
    vi.mocked(deleteRun).mockResolvedValue()
    renderAt('/portfolios/p1?tab=history')
    await waitFor(() => expect(screen.getAllByRole('button', { name: /删除/ })).toHaveLength(2))
    vi.mocked(listRuns).mockClear()
    fireEvent.click(screen.getAllByRole('button', { name: /删除/ })[0])
    await screen.findByRole('dialog')
    acceptConfirm()
    await waitFor(() => expect(listRuns).toHaveBeenCalled())
  })

  describe('在手机上', () => {
    // Six columns at minWidth={600}: 持仓 and 警告 — what tells one run from the
    // next — were off a 390px screen, and so was the delete that clears a failed
    // run out.
    it('换成列表行，持仓数、警告数和状态都还在', async () => {
      await withMobileViewport(async () => {
        renderAt('/portfolios/p1?tab=history')
        const row = await screen.findByRole('link', { name: /2026-01-02/ })
        expect(screen.queryByRole('table')).toBeNull()
        expect(row).toHaveAttribute('href', '/portfolios/p1/runs/r1')
        expect(row).toHaveTextContent('定时 · 持仓 7 · 警告 3')
        expect(row).toHaveTextContent('已完成')
      })
    })

    // Clearing a failed run out is the only thing this tab can do, so it cannot
    // be the control that gets dropped.
    it('删除仍在每行上，且仍要确认', async () => {
      vi.mocked(deleteRun).mockResolvedValue()
      await withMobileViewport(async () => {
        renderAt('/portfolios/p1?tab=history')
        const button = await screen.findByRole('button', { name: /删除 2026-01-01 .* 的分析记录/ })
        fireEvent.click(button)
        await screen.findByRole('dialog')
        acceptConfirm()
        await waitFor(() => expect(deleteRun).toHaveBeenCalledWith('r2'))
      })
    })
  })
})


describe('PortfolioDetailPage 这本账赚了多少', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // The list page shows both halves on every card; the detail page showed neither
  // — the paper half was a column total, the banked half was one tab over.
  it('概览里给出已实现、浮盈与合计', async () => {
    vi.mocked(getPortfolio).mockResolvedValue({
      id: 'p1', name: '核心组合', cash_amount: 0, risk_profile: 'balanced',
      holdings: [{ code: '110022', amount: 12000, cost_amount: 10000, holding_gain: 2000 }],
      created_at: 0, updated_at: 0,
    } as never)
    vi.mocked(listRealizedByPortfolio).mockResolvedValue([
      { portfolio_id: 'p1', realized_pnl: 500, trade_count: 4, unrealized_pnl: 2000, total_pnl: 2500 },
    ])
    renderAt('/portfolios/p1')

    expect(await screen.findByText('这本账赚了多少')).toBeInTheDocument()
    expect(screen.getByText('+500')).toBeInTheDocument()
    expect(screen.getByText('+2,500')).toBeInTheDocument()
  })

  // A book with no ledger and no recorded cost has nothing to add up, and a card
  // of three dashes is worse than no card.
  it('两个半边都没有时不显示这张卡', async () => {
    vi.mocked(getPortfolio).mockResolvedValue({
      id: 'p1', name: '核心组合', cash_amount: 0, risk_profile: 'balanced',
      holdings: [{ code: '110022', amount: 12000 }], created_at: 0, updated_at: 0,
    } as never)
    vi.mocked(listRealizedByPortfolio).mockResolvedValue([{ portfolio_id: 'p1', trade_count: 0 }])
    renderAt('/portfolios/p1')

    await waitFor(() => expect(screen.getByText('核心组合')).toBeInTheDocument())
    expect(screen.queryByText('这本账赚了多少')).toBeNull()
  })
})

describe('PortfolioDetailPage 归档', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // 删除组合 was the only exit for a finished book, and it takes the ledger, the
  // snapshots and the analysis history with it.
  it('提供归档入口，并说明保留什么、停掉什么', async () => {
    vi.mocked(getPortfolio).mockResolvedValue({
      id: 'p1', name: '核心组合', cash_amount: 0, risk_profile: 'balanced',
      holdings: [{ code: '110022', amount: 1000 }], created_at: 0, updated_at: 0,
    } as never)
    vi.mocked(setPortfolioArchived).mockResolvedValue(undefined)
    renderAt('/portfolios/p1')

    await waitFor(() => expect(screen.getByText('核心组合')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: /更多|操作/ }))
    fireEvent.click(await screen.findByRole('button', { name: '归档组合' }))

    // The confirm has to say the ledger survives, or it reads like a soft delete.
    expect(await screen.findByText(/持仓、流水、分析记录和快照都会保留/)).toBeInTheDocument()
    await acceptConfirm()
    await waitFor(() => expect(setPortfolioArchived).toHaveBeenCalledWith('p1', true))
  })

  // Restoring is one column write back, so it needs no confirmation.
  it('已归档的账给的是取消归档', async () => {
    vi.mocked(getPortfolio).mockResolvedValue({
      id: 'p1', name: '核心组合', cash_amount: 0, risk_profile: 'balanced',
      holdings: [{ code: '110022', amount: 1000 }], created_at: 0, updated_at: 0,
      archived_at: '2026-05-01T00:00:00Z',
    } as never)
    vi.mocked(setPortfolioArchived).mockResolvedValue(undefined)
    renderAt('/portfolios/p1')

    await waitFor(() => expect(screen.getByText('核心组合')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: /更多|操作/ }))
    // Two now: the banner offers the same way out without opening the menu.
    fireEvent.click((await screen.findAllByRole('button', { name: '取消归档' }))[1])

    await waitFor(() => expect(setPortfolioArchived).toHaveBeenCalledWith('p1', false))
  })

  // The page looked identical to a live book: the only sign was a menu item you had
  // to open the menu to see, while every number on it still read as current.
  it('归档的账在页面顶部就说明自己已归档', async () => {
    vi.mocked(getPortfolio).mockResolvedValue({
      id: 'p1', name: '核心组合', cash_amount: 0, risk_profile: 'balanced',
      holdings: [{ code: '110022', amount: 1000 }], created_at: 0, updated_at: 0,
      archived_at: '2026-05-01T00:00:00Z',
    } as never)
    renderAt('/portfolios/p1')

    expect(await screen.findByText(/这本账已于 2026-05-01 归档/)).toBeInTheDocument()
    // And what that costs: no snapshots, no alerts, out of the account totals.
    expect(screen.getByText(/不计入账户总资产与全部持仓/)).toBeInTheDocument()
  })

  it('在用的账不显示归档提示', async () => {
    vi.mocked(getPortfolio).mockResolvedValue({
      id: 'p1', name: '核心组合', cash_amount: 0, risk_profile: 'balanced',
      holdings: [{ code: '110022', amount: 1000 }], created_at: 0, updated_at: 0,
    } as never)
    renderAt('/portfolios/p1')

    await waitFor(() => expect(screen.getByText('核心组合')).toBeInTheDocument())
    expect(screen.queryByText(/归档：不再记快照/)).toBeNull()
  })

  // Deleting a book no longer takes its fired alert events: they survived the
  // cascade removal, and a confirmation that still promises otherwise is a lie
  // someone reads at the exact moment it matters.
  it('删除组合的确认里不再声称会删掉告警事件', async () => {
    vi.mocked(getPortfolio).mockResolvedValue({
      id: 'p1', name: '核心组合', cash_amount: 0, risk_profile: 'balanced',
      holdings: [{ code: '110022', amount: 1000 }], created_at: 0, updated_at: 0,
    } as never)
    renderAt('/portfolios/p1')

    await waitFor(() => expect(screen.getByText('核心组合')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: /更多|操作/ }))
    fireEvent.click(await screen.findByRole('button', { name: '删除组合' }))

    expect(await screen.findByText(/已经触发过的告警事件会保留/)).toBeInTheDocument()
    // And it points at the reversible option instead of only the destructive one.
    expect(screen.getByText(/可以改用归档/)).toBeInTheDocument()
  })
})
