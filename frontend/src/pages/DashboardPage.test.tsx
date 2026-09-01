import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, within } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { DashboardPage } from './DashboardPage'
import { withMobileViewport } from '@/test/viewport'

vi.mock('@/lib/dashboard-api', () => ({ getOverview: vi.fn() }))
vi.mock('@/lib/portfolio-api', () => ({ listPortfolios: vi.fn() }))
vi.mock('@/lib/news-api', async (importOriginal) => ({
  ...(await importOriginal() as object),
  getNewsDigest: vi.fn(),
  listRelevantNews: vi.fn().mockResolvedValue([]),
}))
vi.mock('@/lib/quote-api', () => ({ getQuote: vi.fn(), getQuotes: vi.fn() }))
// The industry card is lazy-loaded into this page and fetches on its own; left
// real it would make a request out of jsdom.
vi.mock('@/lib/look-through-api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/look-through-api')>()),
  fetchAccountIndustryMix: vi.fn(),
}))
import { getOverview } from '@/lib/dashboard-api'
import { getNewsDigest, listRelevantNews } from '@/lib/news-api'
import { listPortfolios } from '@/lib/portfolio-api'
import { getQuotes } from '@/lib/quote-api'
import { fetchAccountIndustryMix } from '@/lib/look-through-api'

const TODAY = (() => {
  const d = new Date()
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
})()


function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter><DashboardPage /></MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('DashboardPage', () => {
  beforeEach(() => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 2, total_invested: 300, total_cash: 500, recent_analysis_count: 4,
      unread_notifications: 1,
      latest_notifications: [{ id: 'n1', title: 'AAPL 告警', severity: 'warning', created_at: '2026-06-03T00:00:00Z' }],
      active_alert_count: 1, recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
    })
    vi.mocked(getNewsDigest).mockResolvedValue(null)
    vi.mocked(listPortfolios).mockResolvedValue([])
    vi.mocked(getQuotes).mockResolvedValue({})
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('shows a digest teaser card linking to the news page', async () => {
    vi.mocked(getNewsDigest).mockResolvedValue({
      id: 'd1', summary: '市场整体回暖，科技板块领涨。', article_count: 12, status: 'completed',
      industries: [
        { industry: '半导体', sentiment: 'positive', impact: 'x', articles: [] },
        { industry: '房地产', sentiment: 'negative', impact: 'y', articles: [] },
      ],
      warnings: [], model: 'm', window_from: 0, window_to: 0, created_at: '2026-07-23T00:00:00Z',
    })
    renderPage()
    await waitFor(() => expect(screen.getByText('资讯解读')).toBeInTheDocument())
    expect(screen.getByText(/市场整体回暖/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /查看解读/ })).toHaveAttribute('href', '/news')
  })

  it('hides the digest teaser when there is no digest', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('需要关注')).toBeInTheDocument())
    expect(screen.queryByText('资讯解读')).not.toBeInTheDocument()
  })

  it('renders the cockpit header and key stats', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('仪表盘')).toBeInTheDocument())
    expect(screen.getByText('近 7 天分析')).toBeInTheDocument()
    expect(screen.getByText('AAPL 告警')).toBeInTheDocument()
    expect(screen.getByText(/现金 500/)).toBeInTheDocument()
  })

  it('shows a "需要关注" attention card with the unread count', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('需要关注')).toBeInTheDocument())
  })

  // The numerator skips a holding whose quote is a previous session's NAV; the
  // denominator counted it in full, so a book that is half such funds reported
  // half the move it actually made.
  it('divides the day move by the priced book, not by every holding with a quote', async () => {
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: 'P', holdings: [{ code: 'AAPL', amount: 10000 }, { code: '110011', amount: 10000 }] },
    ] as never)
    vi.mocked(getQuotes).mockResolvedValue({
      AAPL: { code: 'AAPL', name: 'AAPL', price: 110, close: 100 },
      // Has a quote, but its NAV is last session's, so it contributes nothing.
      '110011': { code: '110011', name: '易方达', pct_chg: 2, date: '2026-01-01' },
    } as never)
    renderPage()
    const card = await screen.findByTestId('stat-今日盈亏')
    await waitFor(() => expect(within(card).getByText('+1,000')).toBeInTheDocument())
    expect(within(card).getByText('+10.00%')).toBeInTheDocument()
  })

  // A dash meant "loading", "the quote source is down" and "nothing could be
  // priced" all at once, so an outage looked like a flat market.
  it('says the quotes failed rather than showing a dash', async () => {
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: 'P', holdings: [{ code: 'AAPL', amount: 1000 }] },
    ] as never)
    vi.mocked(getQuotes).mockRejectedValue(new Error('upstream down'))
    renderPage()
    const card = await screen.findByTestId('stat-今日盈亏')
    await waitFor(() => expect(within(card).getByText(/行情获取失败/)).toBeInTheDocument())
    expect(within(card).getByRole('button', { name: '重试' })).toBeInTheDocument()
  })

  it('says how much of the book the quotes actually cover', async () => {
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: 'P', holdings: [{ code: 'AAPL', amount: 1000 }, { code: '600519', amount: 2000 }] },
    ] as never)
    vi.mocked(getQuotes).mockResolvedValue({
      AAPL: { code: 'AAPL', name: 'AAPL', price: 110, close: 100 },
    } as never)
    renderPage()
    const card = await screen.findByTestId('stat-今日盈亏')
    await waitFor(() => expect(within(card).getByText(/已覆盖 1\/2 个持仓/)).toBeInTheDocument())
  })

  // Enabled schedules and finished reports are not things to do, so the card
  // was permanently lit for anyone who uses the app, burying the one item that
  // does need action.
  it('does not count enabled schedules or completed reports as todos', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, total_invested: 100, total_cash: 0, recent_analysis_count: 0,
      unread_notifications: 0, latest_notifications: [], active_alert_count: 0,
      recent_alert_events: [],
      upcoming_jobs: [{ id: 'j1', name: '每日分析', cron_expr: '0 16 * * *' }],
      recent_reports: [{ id: 'r1', status: 'completed', output_format: 'markdown', generated_at: '2026-08-01T00:00:00Z' }],
    } as never)
    renderPage()
    const card = await screen.findByTestId('attention-card')
    expect(within(card).getByText(/暂无待办/)).toBeInTheDocument()
  })

  it('does surface a failed report', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, total_invested: 100, total_cash: 0, recent_analysis_count: 0,
      unread_notifications: 0, latest_notifications: [], active_alert_count: 0,
      recent_alert_events: [], upcoming_jobs: [],
      recent_reports: [{ id: 'r1', status: 'failed', output_format: 'markdown', generated_at: '2026-08-01T00:00:00Z' }],
    } as never)
    renderPage()
    const card = await screen.findByTestId('attention-card')
    expect(within(card).getByText(/1 份报表生成失败/)).toBeInTheDocument()
  })

  // A wall of zeros, five 「暂无」 cards and 「一切就绪」, with the only route to
  // a portfolio a small text link at the very bottom.
  it('guides a brand-new account to build a portfolio', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 0, total_invested: 0, total_cash: 0, recent_analysis_count: 0,
      unread_notifications: 0, latest_notifications: [], active_alert_count: 0,
      recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
    } as never)
    renderPage()
    expect(await screen.findByText('还没有组合')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /新建组合/ })).toHaveAttribute('href', '/portfolios/new')
    expect(screen.queryByText(/一切就绪/)).toBeNull()
  })

  it('links each mover to a quick analysis of that code', async () => {
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: 'A', holdings: [{ code: '300750', name: '宁德时代', amount: 1000 }] },
    ] as never)
    vi.mocked(getQuotes).mockResolvedValue({
      '300750': { code: '300750', name: '宁德时代', pct_chg: 3, date: TODAY },
    } as never)
    renderPage()
    // Scoped to the movers card: the account-holdings list links the same code to
    // its detail page, which is a different (and also correct) destination.
    const card = await screen.findByTestId('movers-card')
    const link = within(card).getByRole('link', { name: /宁德时代/ })
    expect(link.getAttribute('href')).toContain('/quick-analyze?code=300750')
  })

  // "How much do I have" is the question this page is opened for. It used to be
  // grey hint text under a bold portfolio count.
  it('leads with total assets, not the portfolio count', async () => {
    renderPage()
    const card = await screen.findByTestId('stat-总资产')
    expect(within(card).getByText('¥800')).toBeInTheDocument()
    expect(within(card).getByText(/持仓 300 · 现金 500/)).toBeInTheDocument()
  })

  it('shows the cumulative return against the recorded cost', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, total_invested: 1200, total_cash: 0, total_cost: 1000, total_gain: 200,
      recent_analysis_count: 0, unread_notifications: 0, latest_notifications: [],
      active_alert_count: 0, recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
    } as never)
    renderPage()
    const card = await screen.findByTestId('stat-累计收益')
    expect(within(card).getByText('+200')).toBeInTheDocument()
    expect(within(card).getByText('+20.00%')).toBeInTheDocument()
  })

  // Cost is optional per holding, so an imported book often has none. A 0%
  // return would read as "flat", which is a different claim from "unknown".
  it('hides the cumulative return when no holding carries a cost', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('仪表盘')).toBeInTheDocument())
    expect(screen.queryByTestId('stat-累计收益')).toBeNull()
  })

  it('shows banked profit from the ledger, naming what it left out', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, total_invested: 1200, total_cash: 0,
      realized_pnl: 340.5, ledger_portfolios: 2, realized_skipped_codes: ['110022'],
      recent_analysis_count: 0, unread_notifications: 0, latest_notifications: [],
      active_alert_count: 0, recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
    } as never)
    renderPage()
    const card = await screen.findByTestId('stat-已实现盈亏')
    expect(within(card).getByText('+341')).toBeInTheDocument()
    expect(within(card).getByText(/不含 1 个无法摊销成本的标的（110022）/)).toBeInTheDocument()
  })

  // 手续费一直只一行一行地出现过。合计是「我是不是交易太频繁」的答案，而提示必须
  // 说明它已经在已实现盈亏里面了——否则读起来像又扣了一笔。
  it('shows the fee total with its row count and says it is already inside the banked figure', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, total_invested: 1200, total_cash: 0,
      realized_pnl: 400, fee_total: 42.5, trade_count: 12, ledger_portfolios: 2,
      recent_analysis_count: 0, unread_notifications: 0, latest_notifications: [],
      active_alert_count: 0, recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
    } as never)
    renderPage()
    const card = await screen.findByTestId('stat-手续费合计')
    expect(within(card).getByText('42.50')).toBeInTheDocument()
    expect(within(card).getByText(/12 笔流水/)).toBeInTheDocument()
    expect(within(card).getByText(/相当于已实现盈亏的 10.6%/)).toBeInTheDocument()
    expect(within(card).getByText(/已包含在已实现盈亏里/)).toBeInTheDocument()
  })

  // 没有流水时不要报「手续费 0」——那读起来像「你从来没付过费用」。
  it('hides the fee card until some portfolio has a ledger', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('仪表盘')).toBeInTheDocument())
    expect(screen.queryByTestId('stat-手续费合计')).toBeNull()
  })

  // No ledger is not "you have banked 0". Showing a confident zero would tell a
  // user who has never recorded a trade that their selling made them nothing.
  it('hides the realized card until some portfolio has a ledger', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('仪表盘')).toBeInTheDocument())
    expect(screen.queryByTestId('stat-已实现盈亏')).toBeNull()
  })

  // The two halves were both on this page and never added. This is the question
  // the app exists to answer.
  it('adds banked and paper profit into one total', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, total_invested: 12000, total_cash: 0,
      total_cost: 10000, total_gain: 2000,
      realized_pnl: 500, ledger_portfolios: 1, total_pnl: 2500,
      recent_analysis_count: 0, unread_notifications: 0, latest_notifications: [],
      active_alert_count: 0, recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
    } as never)
    renderPage()
    const card = await screen.findByTestId('stat-累计总盈亏')
    expect(within(card).getByText('+2,500')).toBeInTheDocument()
    expect(within(card).getByText(/已实现 \+500/)).toBeInTheDocument()
    expect(within(card).getByText(/浮盈 \+2,000/)).toBeInTheDocument()
  })

  // The server withholds the total whenever a half is unknown. The card has to
  // disappear with it rather than fall back to 0, which would read as break-even.
  it('hides the total when the server could not compute one', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('仪表盘')).toBeInTheDocument())
    expect(screen.queryByTestId('stat-累计总盈亏')).toBeNull()
  })

  // A caveat without its size cannot be judged: 30,000 uncovered against a
  // 2,000 total means something very different from 300 uncovered.
  it('names the money the total does not cover', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, total_invested: 42000, total_cash: 0,
      total_cost: 10000, total_gain: 2000,
      realized_pnl: 0, ledger_portfolios: 1, total_pnl: 2000,
      uncosted_amount: 30000, uncosted_codes: ['159915'],
      recent_analysis_count: 0, unread_notifications: 0, latest_notifications: [],
      active_alert_count: 0, recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
    } as never)
    renderPage()
    const card = await screen.findByTestId('stat-累计总盈亏')
    expect(within(card).getByText(/未覆盖 30,000/)).toBeInTheDocument()
  })

  it('sums today\'s P&L across every portfolio', async () => {
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: 'A', holdings: [{ code: 'AAPL', amount: 1000 }] },
      { id: 'p2', name: 'B', holdings: [{ code: '600519', amount: 2000 }] },
    ] as never)
    vi.mocked(getQuotes).mockResolvedValue({
      AAPL: { code: 'AAPL', name: 'AAPL', pct_chg: 3, date: TODAY },
      '600519': { code: '600519', name: '600519', pct_chg: -1, date: TODAY },
    } as never)
    renderPage()
    // 1000 × +3% = +30, 2000 × -1% = -20 → +10
    expect(await screen.findByText('今日盈亏')).toBeInTheDocument()
    expect(await screen.findByText('+10')).toBeInTheDocument()
  })

  it('shows a dash for today\'s P&L when no quote is available', async () => {
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: 'A', holdings: [{ code: 'AAPL', amount: 1000 }] },
    ] as never)
    renderPage()
    await waitFor(() => expect(screen.getByText('今日盈亏')).toBeInTheDocument())
    await waitFor(() => expect(getQuotes).toHaveBeenCalled())
    // Scoped: the account-holdings rows dash their own unpriced day figures too.
    const stat = screen.getByTestId('stat-今日盈亏')
    expect(within(stat).getByText('—')).toBeInTheDocument()
  })

  it('ranks the day\'s biggest movers across portfolios', async () => {
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: 'A', holdings: [{ code: 'AAPL', name: '苹果', amount: 1000 }, { code: '600519', amount: 2000 }] },
    ] as never)
    // AAPL's quote only carries the ticker; the stored holding name wins.
    vi.mocked(getQuotes).mockResolvedValue({
      AAPL: { code: 'AAPL', name: 'AAPL', pct_chg: 3, date: TODAY },
      '600519': { code: '600519', name: '茅台', pct_chg: -1.5, date: TODAY },
    } as never)
    renderPage()
    const card = await screen.findByTestId('movers-card')
    expect(within(card).getByText('今日异动')).toBeInTheDocument()
    expect(within(card).getByText('苹果')).toBeInTheDocument()
    expect(within(card).getByText('+3.00%')).toBeInTheDocument()
    expect(within(card).getByText('-1.50%')).toBeInTheDocument()
  })

  it('hides the movers card when nothing could be priced', async () => {
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: 'A', holdings: [{ code: 'AAPL', amount: 1000 }] },
    ] as never)
    renderPage()
    await waitFor(() => expect(getQuotes).toHaveBeenCalled())
    expect(screen.queryByText('今日异动')).not.toBeInTheDocument()
  })

  it('surfaces news mentioning the holdings', async () => {
    vi.mocked(listRelevantNews).mockResolvedValue([
      { id: 'n9', title: '贵州茅台三季报超预期', url: 'https://x/9', source_key: 'sina', source_label: '新浪财经', category: '公司', published_at: 0, fetched_at: 0 },
    ])
    renderPage()
    expect(await screen.findByText('持仓相关资讯')).toBeInTheDocument()
    const link = await screen.findByRole('link', { name: /贵州茅台三季报超预期/ })
    expect(link).toHaveAttribute('href', 'https://x/9')
  })

  it('hides the holdings-news card when nothing matches', async () => {
    vi.mocked(listRelevantNews).mockResolvedValue([])
    renderPage()
    await waitFor(() => expect(listRelevantNews).toHaveBeenCalled())
    expect(screen.queryByText('持仓相关资讯')).not.toBeInTheDocument()
  })

  it('shows a skeleton while loading', () => {
    vi.mocked(getOverview).mockReturnValue(new Promise(() => {}))
    const { container } = renderPage()
    expect(container.querySelector('.animate-pulse')).not.toBeNull()
  })

  it('renders the lazily-loaded trend card once there are two days of data', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, total_invested: 10000, total_cash: 0, recent_analysis_count: 0,
      unread_notifications: 0, latest_notifications: [], active_alert_count: 0,
      recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
      asset_trend: [
        { date: '2026-03-02', value: 100000, portfolio_count: 1 },
        { date: '2026-03-03', value: 104000, portfolio_count: 1 },
      ],
    } as never)
    renderPage()
    // The card lives behind React.lazy so the chart library stays out of the
    // first-load bundle; it still has to actually arrive. The generous timeout is
    // for parsing the chart library on a cold dynamic import, which exceeds the
    // 1s default here.
    // ...which also has to fit inside the per-test budget, hence the third
    // argument to `it` — the default 5s cuts the 5s wait off before it elapses.
    expect(await screen.findByText('总资产走势', {}, { timeout: 15000 })).toBeInTheDocument()
  }, 20000)

  it('describes an upcoming job cadence in Chinese, keeping the raw cron in the tooltip', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, total_invested: 10000, total_cash: 0, recent_analysis_count: 0,
      unread_notifications: 0, latest_notifications: [], active_alert_count: 0,
      recent_alert_events: [], recent_reports: [],
      upcoming_jobs: [{ id: 'j1', name: '收盘复盘', cron_expr: '30 15 * * 1-5' }],
    } as never)
    renderPage()
    expect(await screen.findByText(/每周一至周五 15:30/)).toBeInTheDocument()
    expect(screen.getByTitle('30 15 * * 1-5')).toBeInTheDocument()
  })

  it('does not mount the trend card with a single day, so its chunk is never fetched', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, total_invested: 10000, total_cash: 0, recent_analysis_count: 0,
      unread_notifications: 0, latest_notifications: [], active_alert_count: 0,
      recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
      asset_trend: [{ date: '2026-03-02', value: 100000, portfolio_count: 1 }],
    } as never)
    renderPage()
    await waitFor(() => expect(screen.getByText('仪表盘')).toBeInTheDocument())
    expect(screen.queryByText('总资产走势')).not.toBeInTheDocument()
  })
})

describe('DashboardPage day P&L percentage', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('shows the day move as a share of the book, not just an amount', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, total_invested: 10000, total_cash: 0, recent_analysis_count: 0,
      unread_notifications: 0, latest_notifications: [], active_alert_count: 0,
      recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
    } as never)
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: 'P', holdings: [{ code: 'AAPL', amount: 10000 }] },
    ] as never)
    vi.mocked(getQuotes).mockResolvedValue({
      AAPL: { code: 'AAPL', name: 'AAPL', price: 110, close: 100 },
    } as never)

    renderPage()
    // 10000 × +10% = +1,000, i.e. +10.00% of the book. The same amount also
    // appears in the movers card, so scope to the stat card.
    // The card renders as soon as the overview resolves; the quotes are a
    // second request, so wait for the number rather than the card.
    const card = await screen.findByTestId('stat-今日盈亏')
    await waitFor(() => expect(within(card).getByText('+1,000')).toBeInTheDocument())
    expect(within(card).getByText(/\+10\.00%/)).toBeInTheDocument()
  })

  it('omits the percentage when nothing could be priced', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, total_invested: 10000, total_cash: 0, recent_analysis_count: 0,
      unread_notifications: 0, latest_notifications: [], active_alert_count: 0,
      recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
    } as never)
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: 'P', holdings: [{ code: 'AAPL', amount: 10000 }] },
    ] as never)
    vi.mocked(getQuotes).mockResolvedValue({})

    renderPage()
    const card = await screen.findByTestId('stat-今日盈亏')
    expect(within(card).queryByText(/%/)).toBeNull()
  })
})

describe('DashboardPage 行业分布', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // The account-level view is the one a per-portfolio card cannot give: the same
  // fund in two books is one exposure, and this is the page it shows up on.
  it('shows the account-wide industry mix once there are holdings', async () => {
    vi.mocked(fetchAccountIndustryMix).mockResolvedValue({
      total_amount: 10000,
      classified_amount: 3000,
      slices: [{ industry: '白酒Ⅱ', amount: 3000, weight_pct: 30, via_codes: ['600519'] }],
      uncategorized: [],
      findings: [],
      caveats: [],
    })
    renderPage()

    expect(await screen.findByText(/行业分布（全部组合）/)).toBeInTheDocument()
  })
})

describe('DashboardPage 各标的落袋盈亏', () => {
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([])
    vi.mocked(getQuotes).mockResolvedValue({})
    vi.mocked(getNewsDigest).mockResolvedValue(null)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // No ledger anywhere means the ranking has nothing to rank, and its request is
  // a whole-account amortization walk not worth making.
  it('没有任何流水时不挂载排行卡片', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, total_invested: 100, total_cash: 0, ledger_portfolios: 0,
      recent_analysis_count: 0, unread_notifications: 0, latest_notifications: [],
      active_alert_count: 0, recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
    } as never)
    renderPage()
    await waitFor(() => expect(screen.getByText('仪表盘')).toBeInTheDocument())

    expect(screen.queryByText('各标的落袋盈亏')).toBeNull()
  })
})

describe('DashboardPage 流水读取失败', () => {
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([])
    vi.mocked(getQuotes).mockResolvedValue({})
    vi.mocked(getNewsDigest).mockResolvedValue(null)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // Without this the failure is invisible: every ledger-derived card hides itself
  // exactly as it would for an account that has never recorded a trade.
  it('说出流水没读到，而不是像「还没有流水」一样安静', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, total_invested: 12000, total_cash: 0,
      total_cost: 10000, total_gain: 2000,
      ledger_portfolios: 0, ledger_error: '交易流水这次没读出来，已实现盈亏与总盈亏暂不显示',
      recent_analysis_count: 0, unread_notifications: 0, latest_notifications: [],
      active_alert_count: 0, recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
    } as never)
    renderPage()

    expect(await screen.findByText(/交易流水这次没读出来/)).toBeInTheDocument()
    // The paper gain is untouched by the ledger and stays on screen.
    expect(screen.getByTestId('stat-累计收益')).toBeInTheDocument()
  })
})

describe('DashboardPage 失效的告警', () => {
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([])
    vi.mocked(getQuotes).mockResolvedValue({})
    vi.mocked(getNewsDigest).mockResolvedValue(null)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // An alert on an archived book stops firing silently. Nothing on a page you
  // visit routinely would tell you, which is what this card is for.
  it('把归档组合上的告警列进需要关注', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, total_invested: 100, total_cash: 0, recent_analysis_count: 0,
      unread_notifications: 0, latest_notifications: [], active_alert_count: 2,
      dead_alert_count: 2, recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
    } as never)
    renderPage()

    const card = await screen.findByTestId('attention-card')
    expect(within(card).getByText(/2 条告警规则所属组合已归档/)).toBeInTheDocument()
  })

  it('没有失效告警时不提这件事', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, total_invested: 100, total_cash: 0, recent_analysis_count: 0,
      unread_notifications: 0, latest_notifications: [], active_alert_count: 2,
      recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
    } as never)
    renderPage()

    const card = await screen.findByTestId('attention-card')
    expect(within(card).getByText(/暂无待办/)).toBeInTheDocument()
  })
})

describe('DashboardPage 已归档的账', () => {
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([])
    vi.mocked(getQuotes).mockResolvedValue({})
    vi.mocked(getNewsDigest).mockResolvedValue(null)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // 总资产 no longer counts retired books, which is right — and a total that
  // silently shrank when a book was archived would read as money gone missing.
  it('说明总资产不含已归档的账', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, archived_count: 2, total_invested: 6000, total_cash: 1000,
      recent_analysis_count: 0, unread_notifications: 0, latest_notifications: [],
      active_alert_count: 0, recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
    } as never)
    renderPage()

    const card = await screen.findByTestId('stat-总资产')
    expect(within(card).getByText(/不含已归档的 2 本/)).toBeInTheDocument()
  })

  /**
   * On a phone the balance is the top of the screen, not the first of six cards.
   *
   * Six equal cards stacked is about 600px of scrolling before the page shows
   * anything else, and the reader opened the app for the first two. The balance
   * keeps its size on a tinted full-bleed band — full-bleed because a tinted box
   * inset by 16px reads as a stray panel rather than as the head of the page —
   * and the rest become label-left / value-right rows off a shared divider.
   *
   * Class strings rather than geometry: jsdom applies no stylesheet, so there is
   * nothing to measure. What can regress is the phone branch quietly collapsing
   * back into the desktop grid, and that is what this catches.
   */
  it('在手机上把总资产做成通栏的页头，其余figures收成行', async () => {
    await withMobileViewport(async () => {
      renderPage()
      const hero = await screen.findByTestId('stat-总资产')
      expect(hero.className).toContain('-mx-4')
      expect(screen.getByTestId('stat-今日盈亏').className).toContain('border-t')
    })
  })

  /**
   * And the wait has the same shape as what it becomes.
   *
   * The skeleton was four cards in a grid, which is the desktop layout: on a
   * phone the page arrived by throwing that away and rebuilding as a full-bleed
   * band plus a run of rows, so everything on screen moved at once. A placeholder
   * that lies about the layout is worse than no placeholder — it promises a
   * position and then takes it back.
   */
  it('在手机上让加载骨架和加载完的布局同形', async () => {
    vi.mocked(getOverview).mockImplementation(() => new Promise(() => {}))
    await withMobileViewport(async () => {
      const { container } = renderPage()
      const status = await screen.findByRole('status')
      expect(status).toHaveTextContent('正在加载仪表盘')
      // The hero band is full-bleed, so its placeholder has to be too.
      expect(container.querySelector('.-mx-4')).not.toBeNull()
      // And the figures under it are rows off a divider, not cards in a grid.
      expect(container.querySelectorAll('.border-t').length).toBeGreaterThanOrEqual(4)
    })
  })

  // 总资产 leaves retired books out and says so. 今日的两张卡did not: archiving a
  // 100k book dropped the balance by 100k while its swings kept moving 今日盈亏,
  // and codes only that book held kept showing up in 今日异动.
  const oneLiveOneArchived = () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, archived_count: 1, total_invested: 10000, total_cash: 0,
      recent_analysis_count: 0, unread_notifications: 0, latest_notifications: [],
      active_alert_count: 0, recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
    } as never)
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: '在用', holdings: [{ code: 'AAPL', name: '苹果', amount: 10000 }] },
      {
        id: 'p2', name: '退休', archived_at: '2026-08-01T00:00:00Z',
        holdings: [
          { code: '600519', name: '茅台', amount: 10000 },
          // No quote for this one, so it only ever showed up in the denominator.
          { code: '110011', name: '易方达', amount: 5000 },
        ],
      },
    ] as never)
    vi.mocked(getQuotes).mockResolvedValue({
      AAPL: { code: 'AAPL', name: 'AAPL', price: 110, close: 100 },
      '600519': { code: '600519', name: '茅台', price: 80, close: 100 },
    } as never)
  }

  it('今日盈亏的金额和覆盖分母都不含已归档的账', async () => {
    oneLiveOneArchived()
    renderPage()

    const card = await screen.findByTestId('stat-今日盈亏')
    // 10000 × +10% on the live book alone. Folding the retired one in read
    // −1,000 / −5.00%: a loss on money the user no longer manages here.
    await waitFor(() => expect(within(card).getByText('+1,000')).toBeInTheDocument())
    expect(within(card).getByText('+10.00%')).toBeInTheDocument()
    // The coverage line is over the live book too — 1 of 1, so it stays silent
    // rather than confessing to 「已覆盖 2/3」 about holdings it should not count.
    expect(within(card).queryByText(/已覆盖/)).toBeNull()
  })

  it('今日异动不列只在已归档账里持有的代码', async () => {
    oneLiveOneArchived()
    renderPage()

    const card = await screen.findByTestId('movers-card')
    await waitFor(() => expect(within(card).getByText('苹果')).toBeInTheDocument())
    expect(within(card).queryByText('茅台')).toBeNull()
  })

  it('没有归档的账时不提这件事', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, total_invested: 6000, total_cash: 1000,
      recent_analysis_count: 0, unread_notifications: 0, latest_notifications: [],
      active_alert_count: 0, recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
    } as never)
    renderPage()

    const card = await screen.findByTestId('stat-总资产')
    expect(within(card).queryByText(/已归档/)).toBeNull()
  })

  // Telling someone with a retired book to go and create their first one loses
  // their history behind a message that is simply wrong.
  it('全部归档时不说「还没有组合」', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 0, archived_count: 3, total_invested: 0, total_cash: 0,
      recent_analysis_count: 0, unread_notifications: 0, latest_notifications: [],
      active_alert_count: 0, recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
    } as never)
    renderPage()

    expect(await screen.findByText('在用的组合都已归档')).toBeInTheDocument()
    expect(screen.getByText(/已归档的 3 本还留着流水、快照和分析记录/)).toBeInTheDocument()
    expect(screen.queryByText('还没有组合')).toBeNull()
  })
})

describe('DashboardPage 近期告警', () => {
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([])
    vi.mocked(getQuotes).mockResolvedValue({})
    vi.mocked(getNewsDigest).mockResolvedValue(null)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // A message with no rule beside it leaves "which of my rules was that" as the
  // first question, and the answer was two pages away.
  it('说出是哪条规则响的，并链到那条规则的记录', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, total_invested: 100, total_cash: 0, recent_analysis_count: 0,
      unread_notifications: 0, latest_notifications: [], active_alert_count: 1,
      recent_alert_events: [{
        id: 'e1', message: '回撤超过 10%', severity: 'warning',
        fired_at: '2026-08-01T00:00:00Z', rule_id: 'a1', rule_name: '回撤看门狗',
      }],
      upcoming_jobs: [], recent_reports: [],
    } as never)
    renderPage()

    expect(await screen.findByRole('link', { name: '回撤看门狗' })).toHaveAttribute(
      'href',
      '/alert-events?rule=a1',
    )
  })

  // Events written before the name was stored carry neither field; the row still
  // reads, it just cannot say which rule.
  it('旧事件没有规则名时照常显示', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 1, total_invested: 100, total_cash: 0, recent_analysis_count: 0,
      unread_notifications: 0, latest_notifications: [], active_alert_count: 1,
      recent_alert_events: [{
        id: 'e1', message: '回撤超过 10%', severity: 'warning', fired_at: '2026-08-01T00:00:00Z',
      }],
      upcoming_jobs: [], recent_reports: [],
    } as never)
    renderPage()

    expect(await screen.findByText('回撤超过 10%')).toBeInTheDocument()
  })
})

describe('DashboardPage 持仓金额的新鲜度', () => {
  const base = {
    portfolio_count: 1, total_invested: 6000, total_cash: 1000, recent_analysis_count: 0,
    unread_notifications: 0, latest_notifications: [], active_alert_count: 0,
    recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
  }
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([])
    vi.mocked(getQuotes).mockResolvedValue({})
    vi.mocked(getNewsDigest).mockResolvedValue(null)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // 金额 is a market value the user typed in; nothing rewrites it from a quote. The
  // total was therefore presented as today's number whatever its actual age.
  it('总资产旁边说明金额是哪天录的', async () => {
    vi.mocked(getOverview).mockResolvedValue({ ...base, holdings_age_days: 9 } as never)
    renderPage()

    const card = await screen.findByTestId('stat-总资产')
    expect(within(card).getByText(/金额录入于 9 天前/)).toBeInTheDocument()
  })

  it('当天录入的不啰嗦', async () => {
    vi.mocked(getOverview).mockResolvedValue({ ...base, holdings_age_days: 0 } as never)
    renderPage()

    const card = await screen.findByTestId('stat-总资产')
    expect(within(card).queryByText(/金额录入于/)).toBeNull()
  })

  // Past two weeks it stops being a footnote and becomes something to do.
  it('放太久了就进「需要关注」，并说明为什么这个数不准', async () => {
    vi.mocked(getOverview).mockResolvedValue({ ...base, holdings_age_days: 40 } as never)
    renderPage()

    const card = await screen.findByTestId('attention-card')
    expect(within(card).getByText(/持仓金额已有 40 天没更新/)).toBeInTheDocument()
    expect(within(card).getByText(/不会自己跟着行情走/)).toBeInTheDocument()
    expect(within(card).queryByText(/一切就绪/)).toBeNull()
  })

  // A link to the list leaves the reader searching for which book, then for a folded
  // panel inside it. The warning should land on the fix.
  it('提醒直接点到那本账的按行情更新面板', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      ...base, holdings_age_days: 40,
      stalest_book_id: 'p9', stalest_book_name: '卫星组合',
    } as never)
    renderPage()

    const card = await screen.findByTestId('attention-card')
    const link = within(card).getByRole('link', { name: /「卫星组合」的持仓金额已有 40 天没更新/ })
    expect(link).toHaveAttribute('href', '/portfolios/p9?mark=1')
  })

  // Without an id there is nowhere specific to send them, and a broken link would be
  // worse than the list.
  it('说不出是哪本账时退回到组合列表', async () => {
    vi.mocked(getOverview).mockResolvedValue({ ...base, holdings_age_days: 40 } as never)
    renderPage()

    const card = await screen.findByTestId('attention-card')
    expect(within(card).getByRole('link', { name: /持仓金额已有 40 天没更新/ })).toHaveAttribute(
      'href',
      '/portfolios',
    )
  })

  it('刚更新过时「需要关注」保持干净', async () => {
    vi.mocked(getOverview).mockResolvedValue({ ...base, holdings_age_days: 3 } as never)
    renderPage()

    const card = await screen.findByTestId('attention-card')
    expect(within(card).getByText(/暂无待办/)).toBeInTheDocument()
  })

  // Nothing held means no total whose freshness could matter.
  it('没有持仓时完全不提这件事', async () => {
    vi.mocked(getOverview).mockResolvedValue(base as never)
    renderPage()

    await waitFor(() => expect(screen.getByTestId('stat-总资产')).toBeInTheDocument())
    expect(screen.queryByText(/金额录入于/)).toBeNull()
    expect(screen.queryByText(/没更新/)).toBeNull()
  })
})

describe('DashboardPage 坏掉的定时任务', () => {
  const base = {
    portfolio_count: 1, total_invested: 6000, total_cash: 1000, recent_analysis_count: 0,
    unread_notifications: 0, latest_notifications: [], active_alert_count: 0,
    recent_alert_events: [], recent_reports: [],
  }
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([])
    vi.mocked(getQuotes).mockResolvedValue({})
    vi.mocked(getNewsDigest).mockResolvedValue(null)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // The run history lives on a detail page nobody opens for a job they believe is
  // fine, so a nightly failure was invisible everywhere anyone actually looks.
  it('连续失败的任务进「需要关注」并链到它自己', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      ...base,
      upcoming_jobs: [{
        id: 'j1', name: '每日分析', cron_expr: '0 9 * * *',
        last_run_status: 'failed', last_run_streak: 12,
      }],
    } as never)
    renderPage()

    const card = await screen.findByTestId('attention-card')
    const link = within(card).getByRole('link', { name: /每日分析.*已连续 12 次失败/ })
    expect(link).toHaveAttribute('href', '/schedules/j1')
  })

  // A job that failed once and runs again tonight is not something to act on, and a
  // card that nags about it teaches people to ignore the card.
  it('只失败一次不算待办', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      ...base,
      upcoming_jobs: [{
        id: 'j1', name: '每日分析', cron_expr: '0 9 * * *',
        last_run_status: 'failed', last_run_streak: 1,
      }],
    } as never)
    renderPage()

    const card = await screen.findByTestId('attention-card')
    expect(within(card).getByText(/暂无待办/)).toBeInTheDocument()
  })

  // 已跳过 is a schedule whose target is archived; the dead-alert item already
  // covers that story and calling it a failure would be wrong.
  it('跳过的任务不算失败', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      ...base,
      upcoming_jobs: [{
        id: 'j1', name: '归档账上的分析', cron_expr: '0 9 * * *',
        last_run_status: 'skipped', last_run_streak: 30,
      }],
    } as never)
    renderPage()

    const card = await screen.findByTestId('attention-card')
    expect(within(card).getByText(/暂无待办/)).toBeInTheDocument()
  })

  // 下次 without 上次结果 reads as a promise the job has not been keeping.
  it('即将执行那张卡也标出上次的结果', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      ...base,
      upcoming_jobs: [{
        id: 'j1', name: '每日分析', cron_expr: '0 9 * * *',
        next_run_at: '2026-08-20T01:00:00Z', last_run_status: 'failed', last_run_streak: 3,
      }],
    } as never)
    renderPage()

    expect(await screen.findByText(/上次失败/)).toBeInTheDocument()
  })

  it('一切正常时即将执行不提上次结果', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      ...base,
      upcoming_jobs: [{
        id: 'j1', name: '每日分析', cron_expr: '0 9 * * *',
        next_run_at: '2026-08-20T01:00:00Z', last_run_status: 'completed', last_run_streak: 9,
      }],
    } as never)
    renderPage()

    await waitFor(() => expect(screen.getByText('每日分析')).toBeInTheDocument())
    expect(screen.queryByText(/上次已完成/)).toBeNull()
  })
})

describe('DashboardPage 买过但没记进持仓', () => {
  const base = {
    portfolio_count: 1, total_invested: 6000, total_cash: 1000, recent_analysis_count: 0,
    unread_notifications: 0, latest_notifications: [], active_alert_count: 0,
    recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
  }
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([])
    vi.mocked(getQuotes).mockResolvedValue({})
    vi.mocked(getNewsDigest).mockResolvedValue(null)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // A buy in the ledger that was never added to the holdings counts towards nothing —
  // not the total, not the industry mix, not a single alert — and no page said so.
  it('点名有几个标的买过却没进持仓，并链到能补的地方', async () => {
    vi.mocked(getOverview).mockResolvedValue({
      ...base, unlisted_positions: 2, unlisted_book_id: 'p9', unlisted_book_name: '卫星组合',
    } as never)
    renderPage()

    const card = await screen.findByTestId('attention-card')
    const link = within(card).getByRole('link', { name: /有 2 个标的买过但没记进持仓（卫星组合）/ })
    expect(link).toHaveAttribute('href', '/portfolios/p9?mark=1')
    expect(within(card).getByText(/不计入总资产、行业分布和告警/)).toBeInTheDocument()
  })

  it('没有漏记时不提这件事', async () => {
    vi.mocked(getOverview).mockResolvedValue(base as never)
    renderPage()

    const card = await screen.findByTestId('attention-card')
    expect(within(card).getByText(/暂无待办/)).toBeInTheDocument()
  })
})
