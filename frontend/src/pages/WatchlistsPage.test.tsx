import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Routes, Route, useSearchParams } from 'react-router-dom'

// toast is called both bare (toast('…')) and as toast.success/error.
vi.mock('sonner', () => ({ toast: Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() }) }))
vi.mock('@/lib/watchlist-api', () => ({
  listWatchlists: vi.fn(),
  createWatchlist: vi.fn(),
  updateWatchlist: vi.fn(),
  deleteWatchlist: vi.fn(),
}))
vi.mock('@/lib/quote-api', () => ({ getQuote: vi.fn(), getQuotes: vi.fn() }))
vi.mock('@/lib/portfolio-api', async (importOriginal) => ({
  ...(await importOriginal() as object),
  listPortfolios: vi.fn(),
  getPortfolio: vi.fn(),
  updatePortfolio: vi.fn(),
  addHolding: vi.fn(),
}))

import { toast } from 'sonner'
import { listWatchlists, updateWatchlist, deleteWatchlist } from '@/lib/watchlist-api'
import { listPortfolios, getPortfolio, updatePortfolio, addHolding } from '@/lib/portfolio-api'
import { getQuotes } from '@/lib/quote-api'
import { WatchlistsPage } from './WatchlistsPage'
import { withMobileViewport } from '@/test/viewport'
import { acceptConfirm, rejectConfirm } from '@/test/confirm'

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
    vi.mocked(listWatchlists).mockResolvedValue([
      { id: 'w1', name: '科技股', items: [{ code: '600519', note: '' }, { code: 'NVDA', note: '' }], created_at: '', updated_at: '' },
    ])
    // 600519 is deliberately missing: the server could not price it.
    vi.mocked(getQuotes).mockResolvedValue({
      NVDA: { code: 'NVDA', name: 'NVIDIA', price: 120.5, close: 121, currency: 'USD' },
    } as never)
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

  it('shows the absolute day change next to the percent change', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('NVIDIA')).toBeInTheDocument())
    expect(screen.getByText('-0.50')).toBeInTheDocument()
  })

  it('explains an unpriced A-share row', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText(/A 股需配置 TuShare token/)).toBeInTheDocument())
  })

  it('links to 账号管理 where the TuShare token actually lives', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText(/A 股需配置 TuShare token/)).toBeInTheDocument())
    expect(screen.getByRole('link', { name: /前往账号管理/ })).toHaveAttribute('href', '/accounts')
  })

  it('navigates to quick-analyze with the code when a row is clicked', async () => {
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    fireEvent.click(screen.getByText('NVIDIA'))
    await waitFor(() => expect(screen.getByText('ANALYZE:NVDA')).toBeInTheDocument())
  })

  it('removes a single code without navigating away', async () => {
    vi.mocked(updateWatchlist).mockResolvedValue()
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    fireEvent.click(screen.getByRole('button', { name: '移除 NVDA' }))
    await waitFor(() =>
      expect(updateWatchlist).toHaveBeenCalledWith('w1', {
        name: '科技股',
        items: [{ code: '600519', note: '' }],
      }),
    )
    expect(screen.queryByText(/ANALYZE:/)).not.toBeInTheDocument()
  })

  it('appends a code to an existing watchlist', async () => {
    vi.mocked(updateWatchlist).mockResolvedValue()
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    fireEvent.change(screen.getByLabelText('添加代码到 科技股'), { target: { value: 'TSM' } })
    fireEvent.click(screen.getByRole('button', { name: '添加' }))
    await waitFor(() =>
      expect(updateWatchlist).toHaveBeenCalledWith('w1', {
        name: '科技股',
        items: [
          { code: '600519', note: '' },
          { code: 'NVDA', note: '' },
          { code: 'TSM', note: '' },
        ],
      }),
    )
  })

  it('edits an item note inline and saves it', async () => {
    vi.mocked(updateWatchlist).mockResolvedValue()
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    fireEvent.click(screen.getByRole('button', { name: '编辑备注 NVDA' }))
    const input = screen.getByLabelText('备注 NVDA')
    fireEvent.change(input, { target: { value: '等回调再买' } })
    fireEvent.keyDown(input, { key: 'Enter' })
    await waitFor(() =>
      expect(updateWatchlist).toHaveBeenCalledWith('w1', {
        name: '科技股',
        items: [
          { code: '600519', note: '' },
          { code: 'NVDA', note: '等回调再买' },
        ],
      }),
    )
  })

  it('discards a note edit on Escape', async () => {
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    fireEvent.click(screen.getByRole('button', { name: '编辑备注 NVDA' }))
    const input = screen.getByLabelText('备注 NVDA')
    fireEvent.change(input, { target: { value: '算了' } })
    fireEvent.keyDown(input, { key: 'Escape' })
    expect(screen.queryByLabelText('备注 NVDA')).not.toBeInTheDocument()
    expect(updateWatchlist).not.toHaveBeenCalled()
  })

  it('shows an empty state when there are no watchlists', async () => {
    vi.mocked(listWatchlists).mockResolvedValue([])
    renderPage()
    expect(await screen.findByText('还没有观察名单')).toBeInTheDocument()
  })

  it('takes an amount and an optional cost in a form, not a browser prompt', async () => {
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: '核心组合', description: '', cash_amount: 0, risk_profile: 'balanced', holdings_count: 1, invested_amount: 0, holdings: [], created_at: 0, updated_at: 0 },
    ])
    vi.mocked(addHolding).mockResolvedValue()
    const promptSpy = vi.spyOn(window, 'prompt')
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    fireEvent.change(screen.getByLabelText('加入组合目标'), { target: { value: 'p1' } })
    fireEvent.click(screen.getByRole('button', { name: '加入组合 NVDA' }))

    // A cost basis is what the stop-loss alert needs, and a window.prompt can
    // only ask for one number.
    fireEvent.change(await screen.findByLabelText('买入金额 NVDA'), { target: { value: '1000' } })
    fireEvent.change(screen.getByLabelText('成本 NVDA'), { target: { value: '900' } })
    fireEvent.click(screen.getByRole('button', { name: '确认加入 NVDA' }))

    await waitFor(() =>
      expect(addHolding).toHaveBeenCalledWith('p1', {
        code: 'NVDA', amount: 1000, cost_amount: 900, holding_gain: 100,
      }),
    )
    expect(promptSpy).not.toHaveBeenCalled()
    expect(updatePortfolio).not.toHaveBeenCalled()
    expect(getPortfolio).not.toHaveBeenCalled()
  })

  it('omits the cost fields when no cost was entered', async () => {
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: '核心组合', description: '', cash_amount: 0, risk_profile: 'balanced', holdings_count: 1, invested_amount: 0, holdings: [], created_at: 0, updated_at: 0 },
    ])
    vi.mocked(addHolding).mockResolvedValue()
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    fireEvent.change(screen.getByLabelText('加入组合目标'), { target: { value: 'p1' } })
    fireEvent.click(screen.getByRole('button', { name: '加入组合 NVDA' }))
    fireEvent.change(await screen.findByLabelText('买入金额 NVDA'), { target: { value: '1000' } })
    fireEvent.click(screen.getByRole('button', { name: '确认加入 NVDA' }))
    await waitFor(() => expect(addHolding).toHaveBeenCalledWith('p1', { code: 'NVDA', amount: 1000 }))
  })

  it('refuses a non-positive amount before calling the server', async () => {
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: '核心组合', description: '', cash_amount: 0, risk_profile: 'balanced', holdings_count: 1, invested_amount: 0, holdings: [], created_at: 0, updated_at: 0 },
    ])
    vi.mocked(addHolding).mockClear()
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    fireEvent.change(screen.getByLabelText('加入组合目标'), { target: { value: 'p1' } })
    fireEvent.click(screen.getByRole('button', { name: '加入组合 NVDA' }))
    fireEvent.change(await screen.findByLabelText('买入金额 NVDA'), { target: { value: '0' } })
    fireEvent.click(screen.getByRole('button', { name: '确认加入 NVDA' }))
    await waitFor(() => expect(toast.error).toHaveBeenCalled())
    expect(addHolding).not.toHaveBeenCalled()
  })

  it('cancelling the form calls nothing', async () => {
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: '核心组合', description: '', cash_amount: 0, risk_profile: 'balanced', holdings_count: 1, invested_amount: 0, holdings: [], created_at: 0, updated_at: 0 },
    ])
    vi.mocked(addHolding).mockClear()
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    fireEvent.change(screen.getByLabelText('加入组合目标'), { target: { value: 'p1' } })
    fireEvent.click(screen.getByRole('button', { name: '加入组合 NVDA' }))
    fireEvent.click(await screen.findByRole('button', { name: '取消加入 NVDA' }))
    await waitFor(() => expect(screen.queryByLabelText('买入金额 NVDA')).not.toBeInTheDocument())
    expect(addHolding).not.toHaveBeenCalled()
  })

  it('ignores adding a code that is already in the list', async () => {
    vi.mocked(updateWatchlist).mockResolvedValue()
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    fireEvent.change(screen.getByLabelText('添加代码到 科技股'), { target: { value: 'NVDA' } })
    fireEvent.click(screen.getByRole('button', { name: '添加' }))
    await waitFor(() => expect(screen.getByLabelText('添加代码到 科技股')).toHaveValue(''))
    expect(updateWatchlist).not.toHaveBeenCalled()
  })

  it('says so when the code is already in the list, instead of just clearing the input', async () => {
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    fireEvent.change(screen.getByLabelText('添加代码到 科技股'), { target: { value: 'NVDA' } })
    fireEvent.click(screen.getByRole('button', { name: '添加' }))
    await waitFor(() => expect(vi.mocked(toast)).toHaveBeenCalledWith(expect.stringContaining('NVDA')))
  })

  it('gives the row icon buttons a hover title, not just an aria-label', async () => {
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    expect(screen.getByRole('button', { name: '编辑备注 NVDA' })).toHaveAttribute('title', '编辑备注')
    expect(screen.getByRole('button', { name: '加入组合 NVDA' })).toHaveAttribute('title', '加入组合')
    expect(screen.getByRole('button', { name: '移除 NVDA' })).toHaveAttribute('title', '从名单移除')
  })

  it('offers an undo after removing a code', async () => {
    vi.mocked(updateWatchlist).mockResolvedValue()
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    fireEvent.click(screen.getByRole('button', { name: '移除 NVDA' }))
    await waitFor(() => expect(vi.mocked(toast.success)).toHaveBeenCalled())

    const [message, options] = vi.mocked(toast.success).mock.calls[0] as unknown as [
      string,
      { action: { label: string; onClick: () => void } },
    ]
    expect(message).toContain('NVDA')
    expect(options.action.label).toBe('撤销')
    options.action.onClick()
    await waitFor(() =>
      expect(updateWatchlist).toHaveBeenLastCalledWith('w1', {
        name: '科技股',
        items: [{ code: '600519', note: '' }, { code: 'NVDA', note: '' }],
      }),
    )
  })

  it('shows an error state with a retry when the list fails to load', async () => {
    vi.mocked(listWatchlists).mockRejectedValueOnce(new Error('boom'))
    renderPage()
    expect(await screen.findByText('加载失败')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: '重试' }))
    await waitFor(() => expect(screen.getByText('科技股')).toBeInTheDocument())
  })

  it('dates the quote and says when quotes were last refreshed', async () => {
    vi.mocked(getQuotes).mockResolvedValue({
      NVDA: { code: 'NVDA', name: 'NVIDIA', price: 120.5, close: 121, currency: 'USD', trade_date: '20260727' },
    } as never)
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    expect(screen.getByText('2026-07-27')).toBeInTheDocument()
    expect(screen.getByText(/行情更新于/)).toBeInTheDocument()
  })

  it('disables the refresh button while the quotes are in flight', async () => {
    renderPage()
    const refresh = () => screen.getByRole('button', { name: /刷新行情/ })
    // A rendered quote means the first request settled and the button is idle.
    await waitFor(() => screen.getByText('NVIDIA'))
    let release: (value: unknown) => void = () => {}
    vi.mocked(getQuotes).mockReturnValueOnce(new Promise((resolve) => { release = resolve }) as never)
    fireEvent.click(refresh())
    await waitFor(() => expect(refresh()).toBeDisabled())
    release({})
    await waitFor(() => expect(refresh()).toBeEnabled())
  })

  it('sorts items by daily change when toggled', async () => {
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    // default order is insertion order: 600519 (no quote) first
    fireEvent.click(screen.getByRole('button', { name: /涨跌幅/ }))
    // after sorting, the item with a resolved quote (NVDA) ranks above the
    // A-share row whose quote failed
    const items = screen.getAllByRole('listitem')
    expect(items[0]).toHaveTextContent('NVIDIA')
  })

  // The label changes, but nothing said whether the sort was currently on.
  it('announces whether the change sort is on', async () => {
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    expect(screen.getByRole('button', { name: /涨跌幅/ })).toHaveAttribute('aria-pressed', 'false')
    fireEvent.click(screen.getByRole('button', { name: /涨跌幅/ }))
    expect(screen.getByRole('button', { name: '默认排序' })).toHaveAttribute('aria-pressed', 'true')
  })

  it('renames a watchlist, preserving its items', async () => {
    vi.mocked(updateWatchlist).mockResolvedValue()
    renderPage()
    await waitFor(() => screen.getByText('科技股'))
    fireEvent.click(screen.getByRole('button', { name: '重命名' }))
    fireEvent.change(screen.getByLabelText('重命名观察名单'), { target: { value: '成长股' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() =>
      expect(updateWatchlist).toHaveBeenCalledWith('w1', {
        name: '成长股',
        items: [{ code: '600519', note: '' }, { code: 'NVDA', note: '' }],
      }),
    )
  })

  it('shows the stored note (e.g. fund name) for a watched code', async () => {
    vi.mocked(listWatchlists).mockResolvedValue([
      { id: 'w1', name: '基金', items: [{ code: '161725', note: '招商中证白酒指数C' }], created_at: '', updated_at: '' },
    ])
    renderPage()
    await waitFor(() => expect(screen.getByText('招商中证白酒指数C')).toBeInTheDocument())
  })

  it('confirms before deleting a whole watchlist and skips when cancelled', async () => {
    vi.mocked(deleteWatchlist).mockResolvedValue()
    renderPage()
    await waitFor(() => screen.getByText('科技股'))
    fireEvent.click(screen.getByRole('button', { name: '删除' }))
    await screen.findByRole('dialog')
    rejectConfirm()
    expect(vi.mocked(deleteWatchlist)).not.toHaveBeenCalled()

    fireEvent.click(screen.getByRole('button', { name: '删除' }))
    await screen.findByRole('dialog')
    acceptConfirm()
    await waitFor(() => expect(vi.mocked(deleteWatchlist)).toHaveBeenCalledWith('w1'))
  })

  it('surfaces an error toast when deleting a watchlist fails', async () => {
    vi.mocked(deleteWatchlist).mockRejectedValue(new Error('boom'))
    renderPage()
    await waitFor(() => screen.getByText('科技股'))
    fireEvent.click(screen.getByRole('button', { name: '删除' }))
    await screen.findByRole('dialog')
    acceptConfirm()
    await waitFor(() => expect(vi.mocked(toast.error)).toHaveBeenCalled())
  })
})

describe('WatchlistsPage quote states', () => {
  beforeEach(() => {
    vi.mocked(listWatchlists).mockResolvedValue([
      { id: 'w1', name: '关注', items: [{ code: '600519', note: '' }] },
    ] as never)
    vi.mocked(listPortfolios).mockResolvedValue([] as never)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('says the quote failed instead of spinning forever', async () => {
    vi.mocked(getQuotes).mockRejectedValue(new Error('upstream down'))
    renderPage()
    expect(await screen.findByText(/获取失败/)).toBeInTheDocument()
    expect(screen.queryByText('加载中…')).toBeNull()
  })

  it('stops loading when the server priced nothing', async () => {
    vi.mocked(getQuotes).mockResolvedValue({} as never)
    renderPage()
    await waitFor(() => expect(screen.queryByText('加载中…')).toBeNull())
  })

  it('refreshes quotes with the key the quote query actually uses', async () => {
    vi.mocked(getQuotes).mockResolvedValue({} as never)
    renderPage()
    await waitFor(() => expect(getQuotes).toHaveBeenCalledTimes(1))
    // The button is disabled while a request is in flight, so wait for the
    // first one to settle before asking for another.
    await waitFor(() => expect(screen.getByRole('button', { name: /刷新行情/ })).toBeEnabled())
    fireEvent.click(screen.getByRole('button', { name: /刷新行情/ }))
    await waitFor(() => expect(getQuotes).toHaveBeenCalledTimes(2))
  })
})

describe('WatchlistsPage 今日涨跌口径', () => {
  const pad = (n: number) => String(n).padStart(2, '0')
  const dayStamp = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
  const yesterday = dayStamp(new Date(Date.now() - 24 * 60 * 60 * 1000))

  beforeEach(() => {
    vi.mocked(listWatchlists).mockResolvedValue([
      { id: 'w1', name: '混合', items: [{ code: '161725', note: '' }, { code: 'NVDA', note: '' }] },
    ] as never)
    vi.mocked(listPortfolios).mockResolvedValue([] as never)
    vi.mocked(getQuotes).mockResolvedValue({
      // A fund's NAV change belongs to the previous session, not to today.
      '161725': { code: '161725', name: '白酒指数', net_value: '1.2340', pct_chg: 1.82, date: yesterday },
      NVDA: { code: 'NVDA', name: 'NVIDIA', price: 110, close: 109, currency: 'USD' },
    } as never)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('does not pass a stale NAV change off as today, but keeps it in the tooltip', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('白酒指数')).toBeInTheDocument())
    expect(screen.queryByText(/\+1\.82%/)).toBeNull()
    expect(screen.getByTitle(`最新净值 ${yesterday} +1.82%`)).toBeInTheDocument()
  })

  it("sorts a live stock above a fund whose change is yesterday's", async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('白酒指数')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: /涨跌幅/ }))
    const items = screen.getAllByRole('listitem')
    expect(items[0]).toHaveTextContent('NVIDIA')
    expect(items[1]).toHaveTextContent('白酒指数')
  })
})

describe('WatchlistsPage 批量添加', () => {
  beforeEach(() => {
    vi.mocked(listWatchlists).mockResolvedValue([
      { id: 'w1', name: '科技股', items: [{ code: '600519', note: '' }], created_at: '', updated_at: '' },
    ])
    vi.mocked(getQuotes).mockResolvedValue({} as never)
    vi.mocked(updateWatchlist).mockResolvedValue(undefined as never)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // Pasting a screener's output was twenty separate submits.
  it('一次粘贴多个代码', async () => {
    renderPage()
    const box = await screen.findByLabelText('添加代码到 科技股')
    fireEvent.change(box, { target: { value: '110022 消费\n005827\n159915' } })
    fireEvent.submit(box.closest('form')!)

    await waitFor(() => expect(updateWatchlist).toHaveBeenCalled())
    const items = vi.mocked(updateWatchlist).mock.calls[0][1].items!
    expect(items.map((i) => i.code)).toEqual(['600519', '110022', '005827', '159915'])
    expect(items[1].note).toBe('消费')
  })

  // Clearing the box silently looks exactly like a successful add.
  it('说出哪些代码没加进去', async () => {
    renderPage()
    const box = await screen.findByLabelText('添加代码到 科技股')
    fireEvent.change(box, { target: { value: '600519\n110022' } })
    fireEvent.submit(box.closest('form')!)

    await waitFor(() => expect(updateWatchlist).toHaveBeenCalled())
    expect(vi.mocked(toast).mock.calls.flat().join(' ')).toMatch(/600519 已在该名单中/)
  })

  it('全部都是重复时不发请求，但要说明原因', async () => {
    renderPage()
    const box = await screen.findByLabelText('添加代码到 科技股')
    fireEvent.change(box, { target: { value: '600519' } })
    fireEvent.submit(box.closest('form')!)

    await waitFor(() => expect(vi.mocked(toast).mock.calls.length).toBeGreaterThan(0))
    expect(updateWatchlist).not.toHaveBeenCalled()
  })
})

describe('WatchlistsPage 已持有标记', () => {
  beforeEach(() => {
    vi.mocked(listWatchlists).mockResolvedValue([
      { id: 'w1', name: '科技股', items: [{ code: '600519', note: '' }, { code: 'NVDA', note: '' }], created_at: '', updated_at: '' },
    ])
    vi.mocked(getQuotes).mockResolvedValue({} as never)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // A watchlist is "tracked but not held". The most common thing that happens to
  // an entry is that you buy it, after which nothing said so and it went on being
  // watched as if it were still a candidate.
  it('标出已经买了的标的和金额', async () => {
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: '核心组合', holdings: [{ code: '600519', amount: 12000 }] },
    ] as never)
    renderPage()

    expect(await screen.findByText(/已持有 ¥12,000/)).toBeInTheDocument()
  })

  it('没买的标的不加这个标记', async () => {
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: '核心组合', holdings: [{ code: '600519', amount: 12000 }] },
    ] as never)
    renderPage()
    await waitFor(() => expect(screen.getByText(/已持有/)).toBeInTheDocument())

    // NVDA is watched but not held, so exactly one badge is on the page.
    expect(screen.getAllByText(/已持有/)).toHaveLength(1)
  })

  // An archived book's holdings are excluded by aggregatePositions, and they must
  // stay excluded here: a code you held in a retired book is a candidate again.
  it('已归档账里的持仓不算已持有', async () => {
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: '已结束', archived_at: '2026-05-01T00:00:00Z', holdings: [{ code: '600519', amount: 12000 }] },
    ] as never)
    renderPage()
    await waitFor(() => expect(listPortfolios).toHaveBeenCalled())

    expect(screen.queryByText(/已持有/)).toBeNull()
  })

  describe('在手机上', () => {
    // Three 36px icon buttons at the end of a ~310px row is a third of the width
    // spent before the fund has been named — and the name and the quote are what
    // the list is for.
    it('三个图标按钮收进一个菜单，行里只剩名称和报价', async () => {
      await withMobileViewport(async () => {
        renderPage()
        expect(await screen.findByRole('button', { name: 'NVDA 的操作' })).toBeInTheDocument()
        expect(screen.queryByRole('button', { name: '移除 NVDA' })).toBeNull()
        expect(screen.queryByRole('button', { name: '加入组合 NVDA' })).toBeNull()
        expect(screen.queryByRole('button', { name: '编辑备注 NVDA' })).toBeNull()
      })
    })

    it('菜单里三件事都能做，且名字是写出来的', async () => {
      const user = userEvent.setup()
      await withMobileViewport(async () => {
        renderPage()
        // Radix opens on pointerdown, which fireEvent.click does not produce.
        await user.click(await screen.findByRole('button', { name: 'NVDA 的操作' }))
        expect(await screen.findByRole('menuitem', { name: /编辑备注/ })).toBeInTheDocument()
        expect(screen.getByRole('menuitem', { name: /加入组合/ })).toBeInTheDocument()

        await user.click(screen.getByRole('menuitem', { name: /从名单移除/ }))
        await waitFor(() =>
          expect(updateWatchlist).toHaveBeenCalledWith('w1', {
            name: '科技股',
            items: [{ code: '600519', note: '' }],
          }),
        )
      })
    })

    // 「已在哪几本账里持有」 was a title attribute, which is a tooltip no phone
    // can open — and it is the difference between a position and a big one.
    it('把「已在哪几本账里持有」写出来，不再藏在 tooltip 里', async () => {
      vi.mocked(listPortfolios).mockResolvedValue([
        { id: 'p1', name: '核心组合', holdings: [{ code: 'NVDA', amount: 12000 }] },
      ] as never)
      await withMobileViewport(async () => {
        renderPage()
        expect(await screen.findByText(/已持有 ¥12,000（核心组合）/)).toBeInTheDocument()
      })
    })
  })
})
