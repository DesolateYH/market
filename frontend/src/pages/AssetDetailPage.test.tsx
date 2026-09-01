import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { AssetDetailPage } from './AssetDetailPage'
import { withMobileViewport } from '@/test/viewport'
import { fetchAssetDetail, type AssetDetail } from '@/lib/ask-api'

vi.mock('@/lib/ask-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/ask-api')>('@/lib/ask-api')
  return { ...actual, fetchAssetDetail: vi.fn() }
})

const detail: AssetDetail = {
  code: '110022',
  name: '易方达消费行业股票',
  quote: {
    code: '110022',
    name: '易方达消费行业股票',
    net_value: '3.9210',
    accumulated_net_value: '5.1230',
    date: '2026-08-11',
    today_change_pct: 1.24,
  },
  held_in: [
    { portfolio_id: 'p1', portfolio_name: '核心组合', amount: 6000, weight_pct: 60 },
    { portfolio_id: 'p2', portfolio_name: '卫星组合', amount: 1000, weight_pct: 10 },
  ],
  total_amount: 7000,
  disclosure: {
    fund_code: '110022',
    report_date: '2026-06-30',
    holdings: [{ stock_code: '600519', stock_name: '贵州茅台', weight_pct: 9.77 }],
  },
  verdicts: [],
  news: [],
}

function renderPage(data: AssetDetail = detail) {
  vi.mocked(fetchAssetDetail).mockResolvedValue(data)
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={['/assets/110022']}>
        <Routes>
          <Route path="/assets/:code" element={<AssetDetailPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('AssetDetailPage', () => {
  it('汇总行情、持仓、重仓披露', async () => {
    renderPage()

    expect(await screen.findByRole('heading', { name: '易方达消费行业股票' })).toBeInTheDocument()
    expect(screen.getByText('3.9210')).toBeInTheDocument()
    expect(screen.getByText('5.1230')).toBeInTheDocument()
    expect(screen.getByText('核心组合')).toBeInTheDocument()
    expect(screen.getByText('贵州茅台')).toBeInTheDocument()
  })

  // The same ¥1,000 is a rounding error in one book and a tenth of another, so
  // the weight is stated per portfolio and the page says why.
  it('各组合内的占比分别给出，并说明为什么这样算', async () => {
    renderPage()

    expect(await screen.findByText('60.0%')).toBeInTheDocument()
    expect(screen.getByText('10.0%')).toBeInTheDocument()
    expect(screen.getByText(/同样一笔钱在小组合里是重仓/)).toBeInTheDocument()
  })

  it('披露区块带上报告期与覆盖率', async () => {
    renderPage()

    expect(await screen.findByText(/截至 2026-06-30 的十大重仓/)).toBeInTheDocument()
    expect(screen.getByText(/基金按季度披露，这之后的调仓看不到/)).toBeInTheDocument()
  })

  // One upstream being down leaves a gap, not a blank page.
  it('行情取不到时其他区块照常显示', async () => {
    renderPage({ ...detail, quote: undefined, quote_error: '上游超时' })

    expect(await screen.findByText(/这次没能取到行情：上游超时/)).toBeInTheDocument()
    expect(screen.getByText('核心组合')).toBeInTheDocument()
    expect(screen.getByText('贵州茅台')).toBeInTheDocument()
  })

  // Reachable from the watchlist and from a recommendation, neither of which
  // implies a position — "你没持有" is the answer, not an error.
  it('未持有时给出下一步，而不是报错', async () => {
    renderPage({ ...detail, held_in: [], total_amount: 0 })

    expect(await screen.findByText(/任何组合里都没有这只标的/)).toBeInTheDocument()
  })

  // 合计持有 excludes archived books, and a number that quietly shrank would read
  // as a position having gone missing.
  it('交代归档账里还剩多少', async () => {
    renderPage({ ...detail, archived_amount: 5000, archived_books: 1 })

    expect(await screen.findByText(/另有 ¥5,000 在已归档的 1 本账里，未计入合计/)).toBeInTheDocument()
  })

  it('没有归档持仓时不提这件事', async () => {
    renderPage()

    await waitFor(() => expect(screen.getByText(/合计持有/)).toBeInTheDocument())
    expect(screen.queryByText(/已归档/)).toBeNull()
  })

  // "You don't hold this" is wrong when the position is sitting in a retired book,
  // and the ledger right below it is full of trades in the code.
  it('只在归档账里持有时不说「任何组合里都没有」', async () => {
    renderPage({ ...detail, held_in: [], total_amount: 0, archived_amount: 5000, archived_books: 1 })

    expect(await screen.findByText(/已归档的 1 本里还记着 ¥5,000/)).toBeInTheDocument()
    expect(screen.queryByText(/任何组合里都没有这只标的/)).toBeNull()
  })

  // A timeline of confident-sounding calls with no outcomes beside them reads as a
  // record of insight whether or not any of it was right.
  it('每条判断旁边标出它后来对没对', async () => {
    renderPage({
      ...detail,
      verdicts: [{
        id: 'v1', run_id: 'r1', code: '110022', name: '易方达消费', action: 'add',
        confidence: 80, horizon_days: 20, key_assumption: '动销回暖', rationale: '估值合理',
        nav_at_verdict: 3.5, verdict_date: '2026-06-01', created_at: '2026-06-01T00:00:00Z',
      }] as never,
      verdict_score: {
        total: 1, scored: 1, correct_count: 1, wrong_count: 0, flat_count: 0,
        not_directional: 0, pending_count: 0, unscorable_count: 0,
        excess_compared_count: 0, scan_truncated: false,
        outcomes: [{ verdict_id: 'v1', return_pct: 6.2, correct: true, eval_trade_date: '2026-06-30' }],
      },
    })

    expect(await screen.findByText(/判对 \+6.2%/)).toBeInTheDocument()
    expect(screen.getByText(/判对 1/)).toBeInTheDocument()
  })

  // Every excluded judgement is named: shrinking the denominator quietly would make
  // either a good or a bad record out of whatever happened to survive.
  it('说明有多少次判断没被计入', async () => {
    renderPage({
      ...detail,
      verdicts: [{
        id: 'v1', run_id: 'r1', code: '110022', name: '易方达消费', action: 'hold',
        confidence: 50, horizon_days: 20, key_assumption: '', rationale: '',
        nav_at_verdict: 3.5, verdict_date: '2026-06-01', created_at: '2026-06-01T00:00:00Z',
      }] as never,
      verdict_score: {
        total: 5, scored: 0, correct_count: 0, wrong_count: 0, flat_count: 0,
        not_directional: 2, pending_count: 2, unscorable_count: 1,
        excess_compared_count: 0, scan_truncated: false, outcomes: [],
      },
    })

    expect(await screen.findByText(/5 次判断还没有一次可以评估/)).toBeInTheDocument()
    expect(screen.getByText(/2 次维持\/观察不计方向/)).toBeInTheDocument()
    expect(screen.getByText(/2 次还没到评估时点/)).toBeInTheDocument()
    expect(screen.getByText(/1 次取不到净值无法评估/)).toBeInTheDocument()
  })

  /**
   * 我在它上面判对过几次 is really asking whether any of it beat holding the
   * market: a run of adds through a rising quarter answers the raw average on
   * its own. And past the scan cap the count beside it is the rows that were
   * read, not this code's history.
   */
  it('把大盘涨跌从这只标的的平均收益里分出来，并说出扫描上限', async () => {
    renderPage({
      ...detail,
      verdicts: [{
        id: 'v1', run_id: 'r1', code: '110022', name: '易方达消费', action: 'add',
        confidence: 80, horizon_days: 20, key_assumption: '动销回暖', rationale: '估值合理',
        nav_at_verdict: 3.5, verdict_date: '2026-06-01', created_at: '2026-06-01T00:00:00Z',
      }] as never,
      verdict_score: {
        total: 50, scored: 6, correct_count: 4, wrong_count: 2, flat_count: 0,
        not_directional: 0, pending_count: 0, unscorable_count: 0,
        avg_return_pct: 3.2, avg_excess_return_pct: -1.4, excess_compared_count: 6,
        scan_truncated: true, scan_limit: 50,
        outcomes: [{ verdict_id: 'v1', return_pct: 6.2, correct: true, eval_trade_date: '2026-06-30' }],
      },
    })

    expect(await screen.findByText(/同期大盘之上 -1.4%，6 次可比/)).toBeInTheDocument()
    expect(screen.getByText(/只统计了最近 50 次判断/)).toBeInTheDocument()
  })

  // An average over two calls looks like a measurement and is an anecdote, so the
  // server withholds it — and the line must simply not mention it.
  it('没有平均收益时不硬凑一个数', async () => {
    renderPage({
      ...detail,
      verdicts: [{
        id: 'v1', run_id: 'r1', code: '110022', name: '易方达消费', action: 'add',
        confidence: 80, horizon_days: 20, key_assumption: '', rationale: '',
        nav_at_verdict: 3.5, verdict_date: '2026-06-01', created_at: '2026-06-01T00:00:00Z',
      }] as never,
      verdict_score: {
        total: 1, scored: 1, correct_count: 1, wrong_count: 0, flat_count: 0,
        not_directional: 0, pending_count: 0, unscorable_count: 0,
        excess_compared_count: 0, scan_truncated: false,
        outcomes: [{ verdict_id: 'v1', return_pct: 6.2, correct: true, eval_trade_date: '2026-06-30' }],
      },
    })

    await waitFor(() => expect(screen.getByText(/判对 1/)).toBeInTheDocument())
    expect(screen.queryByText(/平均/)).toBeNull()
  })

  it('没有披露时说明可能的原因', async () => {
    renderPage({ ...detail, disclosure: undefined })

    expect(await screen.findByText(/可能是场内标的、也可能上游暂时不可用/)).toBeInTheDocument()
  })

  it('取数失败时给可重试的错误态', async () => {
    vi.mocked(fetchAssetDetail).mockRejectedValue(new Error('boom'))
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={client}>
        <MemoryRouter initialEntries={['/assets/110022']}>
          <Routes>
            <Route path="/assets/:code" element={<AssetDetailPage />} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    )

    expect(await screen.findByText('未能取到该标的的信息')).toBeInTheDocument()
  })
})

describe('AssetDetailPage 流水', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('给出这个代码上买了多少、卖了多少、落袋多少', async () => {
    renderPage({
      ...detail,
      ledger: {
        trade_count: 3,
        buy_amount: 11000,
        sell_amount: 6000,
        dividend_amount: 0,
        fee_amount: 0,
        realized_pnl: 1000,
        first_date: '2025-03-01',
        last_date: '2026-02-01',
        trades: [
          { portfolio_id: 'p1', portfolio_name: '核心组合', side: 'sell', trade_date: '2026-02-01', amount: 6000, shares: 2500 },
          { portfolio_id: 'p1', portfolio_name: '核心组合', side: 'buy', trade_date: '2025-03-01', amount: 10000 },
        ],
        books: [
          {
            portfolio_id: 'p1',
            portfolio_name: '核心组合',
            trade_count: 2,
            realized_pnl: 1000,
            buy_amount: 10000,
            sell_amount: 6000,
            dividend_amount: 0,
          },
          {
            portfolio_id: 'p2',
            portfolio_name: '卫星组合',
            trade_count: 1,
            realized_pnl: 0,
            buy_amount: 1000,
            sell_amount: 0,
            dividend_amount: 0,
          },
        ],
      },
    })

    expect(await screen.findByText('我在它上面赚到了多少')).toBeInTheDocument()
    expect(screen.getByText(/共 3 笔流水/)).toBeInTheDocument()
    expect(screen.getAllByText(/2025-03-01/).length).toBeGreaterThan(0)
  })

  // A total that silently drops the books it could not amortize reads as
  // complete — the same rule the ledger tab and the mailed report follow.
  it('点名无法摊销成本的账，而不是把它算成 0', async () => {
    renderPage({
      ...detail,
      ledger: {
        trade_count: 2,
        buy_amount: 1000,
        sell_amount: 1500,
        dividend_amount: 0,
        fee_amount: 0,
        realized_pnl: 0,
        unamortized_books: ['核心组合'],
        trades: [],
        books: [
          {
            portfolio_id: 'p1',
            portfolio_name: '核心组合',
            trade_count: 2,
            unknown: '有卖出记录但缺少份额，无法摊销成本',
            buy_amount: 1000,
            sell_amount: 1500,
            dividend_amount: 0,
          },
        ],
      },
    })

    expect(await screen.findByText(/不含 核心组合/)).toBeInTheDocument()
    expect(screen.getByText(/有卖出记录但缺少份额/)).toBeInTheDocument()
  })

  // No ledger is not a realized P&L of 0. The block explains where trades come
  // from rather than printing a zero the data does not support.
  it('从没交易过时不显示 0，而是说去哪里录', async () => {
    renderPage({ ...detail, ledger: undefined })

    expect(await screen.findByText(/还没有这个代码的交易流水/)).toBeInTheDocument()
    expect(screen.queryByText(/共 0 笔流水/)).toBeNull()
  })
})

describe('AssetDetailPage 行业', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // "什么行业的" is the first question about a share, and every other thing the
  // app knows about the code is already gathered on this page.
  it('names the industry a share trades under', async () => {
    renderPage({ ...detail, industry: '白酒Ⅱ' })
    expect(await screen.findByText(/白酒Ⅱ/)).toBeInTheDocument()
  })

  // A fund has no industry board; an empty label would read as a lookup that failed.
  it('shows no industry line for a code that has none', async () => {
    renderPage({ ...detail, industry: undefined })
    await waitFor(() => expect(fetchAssetDetail).toHaveBeenCalled())
    expect(screen.queryByText(/所属行业/)).toBeNull()
  })
})

describe('AssetDetailPage 下一步动作', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // The page gathered everything known about the code and offered nothing to do
  // with it: every next step meant navigating away and re-finding the code.
  it('给出快速分析入口', async () => {
    renderPage()
    const link = await screen.findByRole('link', { name: /快速分析/ })
    expect(link).toHaveAttribute('href', '/quick-analyze?code=110022')
  })

  // An alert rule belongs to a portfolio, so the shortcut targets the book with
  // the most money in this code rather than whichever came back first.
  it('止损入口预填持仓最多的那本账', async () => {
    renderPage()
    const link = await screen.findByRole('link', { name: /设置止损/ })
    // p1 holds 6000, p2 holds 1000.
    expect(link.getAttribute('href')).toContain('portfolio_id=p1')
    expect(link.getAttribute('href')).toContain('metric=holding_gain_pct')
    expect(link.getAttribute('href')).toContain('threshold=-10')
  })

  // A rule with no portfolio cannot be created, and the form would land on an
  // empty picker with no explanation.
  it('未持有时不给止损入口', async () => {
    renderPage({ ...detail, held_in: [], total_amount: 0 })
    await waitFor(() => expect(fetchAssetDetail).toHaveBeenCalled())
    expect(screen.queryByRole('link', { name: /设置止损/ })).toBeNull()
  })
})

describe('AssetDetailPage 流水明细', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // The roll-up answers "how much"; only the rows answer "when did I buy this".
  it('列出最近的流水，并标出哪本账', async () => {
    renderPage({
      ...detail,
      ledger: {
        trade_count: 2, buy_amount: 10000, sell_amount: 6000, dividend_amount: 0,
        fee_amount: 0, realized_pnl: 1000, books: [],
        trades: [
          { portfolio_id: 'p1', portfolio_name: '核心组合', side: 'sell', trade_date: '2026-02-01', amount: 6000, shares: 2500 },
          { portfolio_id: 'p2', portfolio_name: '卫星组合', side: 'buy', trade_date: '2025-03-01', amount: 10000 },
        ],
      },
    })

    expect(await screen.findByText('2026-02-01')).toBeInTheDocument()
    // 卫星组合 appears in the holdings table above as well, so this only asserts
    // the row exists at all.
    expect(screen.getAllByText('卫星组合').length).toBeGreaterThan(0)
    expect(screen.getAllByText('卖出').length).toBeGreaterThan(0)
  })

  // The list is capped, so it has to say the total rather than let the reader
  // count the rows and conclude that is everything.
  it('被截断时说明总共有多少笔', async () => {
    renderPage({
      ...detail,
      ledger: {
        trade_count: 40, buy_amount: 10000, sell_amount: 0, dividend_amount: 0,
        fee_amount: 0, realized_pnl: 0, books: [],
        trades: [{ portfolio_id: 'p1', portfolio_name: '核心组合', side: 'buy', trade_date: '2025-03-01', amount: 100 }],
      },
    })

    expect(await screen.findByText(/共 40 笔，这里只列最近 1 笔/)).toBeInTheDocument()
  })

  describe('在手机上', () => {
    const withLedger: AssetDetail = {
      ...detail,
      ledger: {
        trade_count: 3, buy_amount: 10000, sell_amount: 4000, dividend_amount: 120,
        fee_amount: 2, realized_pnl: 800,
        unamortized_books: ['卫星组合'],
        books: [
          { portfolio_id: 'p1', portfolio_name: '核心组合', trade_count: 2, realized_pnl: 800, buy_amount: 8000, sell_amount: 4000, dividend_amount: 120 },
          { portfolio_id: 'p2', portfolio_name: '卫星组合', trade_count: 1, buy_amount: 2000, sell_amount: 0, dividend_amount: 0, unknown: '卖出时没记份额，成本摊销不出来' },
        ],
        trades: [
          { portfolio_id: 'p1', portfolio_name: '核心组合', side: 'sell', trade_date: '2026-07-20', amount: 4000, shares: 1000 },
          { portfolio_id: 'p2', portfolio_name: '卫星组合', side: 'buy', trade_date: '2026-01-05', amount: 2000 },
        ],
      },
    }

    // Every section here is a Card, and a Card's 24px each side plus the shell's
    // 16px leaves a 390px screen ~310px — narrower than three of the four tables
    // the page holds.
    it('四张表全部换成列表行', async () => {
      await withMobileViewport(async () => {
        renderPage(withLedger)
        await screen.findByText('我在哪里持有它')
        expect(screen.queryByRole('table')).toBeNull()
      })
    })

    it('持有分布的每一行指向那本账', async () => {
      await withMobileViewport(async () => {
        renderPage()
        const row = await screen.findByRole('link', { name: /核心组合/ })
        expect(row).toHaveAttribute('href', '/portfolios/p1')
        expect(row).toHaveTextContent('占该组合 60.0%')
        expect(row).toHaveTextContent('¥6,000')
      })
    })

    // The desktop hid this reason in a `title` attribute, which a phone has no
    // way to show, and repeated it as a paragraph under the table. It belongs to
    // the row it explains.
    it('摊销不出成本的那本账，把理由写在它自己那一行下面', async () => {
      await withMobileViewport(async () => {
        renderPage(withLedger)
        const reason = await screen.findByText('卖出时没记份额，成本摊销不出来')
        // Once, not twice.
        expect(screen.getAllByText('卖出时没记份额，成本摊销不出来')).toHaveLength(1)
        expect(reason.previousElementSibling).toHaveTextContent('卫星组合')
      })
    })

    // A share count of 0 would drive the cost amortization the figures above
    // come from, so "not recorded" has to read as that and not as zero.
    it('没记份额的流水说「份额未记」，不是 0', async () => {
      await withMobileViewport(async () => {
        renderPage(withLedger)
        const row = await screen.findByRole('link', { name: /买入 · 2026-01-05/ })
        expect(row).toHaveTextContent('份额未记')
        expect(row).toHaveTextContent('卫星组合')
        // And it reaches the ledger it came out of, which the desktop table named
        // without offering a way to open.
        expect(row).toHaveAttribute('href', '/portfolios/p2?tab=trades')
      })
    })

    // The fund's underlying is a listed share with a page of its own, which the
    // desktop table never offered.
    it('十大重仓的每一行能点进那只股票', async () => {
      await withMobileViewport(async () => {
        renderPage()
        const row = await screen.findByRole('link', { name: /贵州茅台/ })
        expect(row).toHaveAttribute('href', '/assets/600519')
        expect(row).toHaveTextContent('9.77%')
      })
    })

    it('行情的三个数字收成行，口径说明还在', async () => {
      await withMobileViewport(async () => {
        renderPage()
        const cumulative = await screen.findByTestId('stat-累计净值')
        expect(cumulative).toHaveTextContent('5.1230')
        expect(cumulative).toHaveTextContent('含分红再投，收益按这个口径算')
        expect(screen.getByTestId('stat-当日涨跌')).toHaveTextContent('+1.24%')
      })
    })
  })
})
