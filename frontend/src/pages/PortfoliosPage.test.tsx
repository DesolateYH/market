import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, within, fireEvent } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { PortfoliosPage } from './PortfoliosPage'
import { withMobileViewport } from '@/test/viewport'

// Partial mock: only the requests are stubbed, constants like RISK_LABELS stay real.
vi.mock('@/lib/portfolio-api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/portfolio-api')>()),
  listPortfolios: vi.fn(),
  // No credential in the URL: openDownload attaches a short-lived ticket at click time.
  backupUrl: () => '/api/backup',
  restoreBackup: vi.fn(),
}))
vi.mock('@/lib/quote-api', () => ({ getQuote: vi.fn(), getQuotes: vi.fn() }))
vi.mock('@/lib/trade-api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/trade-api')>()),
  listRealizedByPortfolio: vi.fn(),
}))
// The download is a button that fetches a short-lived ticket first, so the URL is
// never in the DOM — asserting on what it asks to download is the real contract.
vi.mock('@/lib/auth-token', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/auth-token')>()),
  openDownload: vi.fn(),
}))
import { listPortfolios, restoreBackup } from '@/lib/portfolio-api'
import { getQuotes } from '@/lib/quote-api'
import { listRealizedByPortfolio } from '@/lib/trade-api'
import { acceptConfirm } from '@/test/confirm'
import { openDownload } from '@/lib/auth-token'

const TODAY = (() => {
  const d = new Date()
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
})()


function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter>
        <PortfoliosPage />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('PortfoliosPage', () => {
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([
      {
        id: 'p1',
        name: 'Growth',
        description: 'tech',
        cash_amount: 200,
        risk_profile: 'balanced',
        holdings_count: 3,
        invested_amount: 1000,
        holdings: [{ code: 'AAPL', amount: 600 }, { code: '600519', amount: 400 }],
        created_at: 0,
        updated_at: 0,
      },
    ] as never)
    vi.mocked(getQuotes).mockResolvedValue({})
    vi.mocked(listRealizedByPortfolio).mockResolvedValue([])
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // Banked P&L is the one number the card cannot be derived from what it already
  // shows, and it arrives for every book in one request rather than N.
  it('shows realized P&L on the card once the ledger totals arrive', async () => {
    vi.mocked(listRealizedByPortfolio).mockResolvedValue([
      { portfolio_id: 'p1', realized_pnl: 1234.5, trade_count: 8 },
    ])
    renderPage()
    await waitFor(() => expect(screen.getByText('Growth')).toBeInTheDocument())

    expect(await screen.findByText(/已实现/)).toBeInTheDocument()
    expect(screen.getByText('+1,235')).toBeInTheDocument()
  })

  // A book with no ledger says nothing. "已实现 0" would tell someone who has
  // never recorded a trade that they broke even.
  it('says nothing about realized P&L for a book with no ledger', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('Growth')).toBeInTheDocument())
    await waitFor(() => expect(listRealizedByPortfolio).toHaveBeenCalled())

    expect(screen.queryByText(/已实现/)).not.toBeInTheDocument()
  })

  // The server now answers for every book, with realized_pnl absent where there
  // is no ledger. The card has to key off the field rather than the entry.
  it('stays quiet about realized P&L when the entry exists but the figure does not', async () => {
    vi.mocked(listRealizedByPortfolio).mockResolvedValue([
      { portfolio_id: 'p1', trade_count: 0, unrealized_pnl: 200 },
    ])
    renderPage()
    await waitFor(() => expect(screen.getByText('Growth')).toBeInTheDocument())

    expect(await screen.findByText(/浮盈/)).toBeInTheDocument()
    expect(screen.queryByText(/已实现/)).not.toBeInTheDocument()
  })

  // Banked plus paper is what "how is this book doing" means. Both halves arrive
  // in the same request the card already makes.
  it('shows the combined total for a book once both halves are known', async () => {
    vi.mocked(listRealizedByPortfolio).mockResolvedValue([
      { portfolio_id: 'p1', realized_pnl: 100, trade_count: 4, unrealized_pnl: 900, total_pnl: 1000 },
    ])
    renderPage()

    expect(await screen.findByText(/合计/)).toBeInTheDocument()
    expect(screen.getByText('+1,000')).toBeInTheDocument()
  })

  // The paper half covers only the positions that carry a cost, so the money it
  // skipped is stated rather than folded in as zero.
  it('names the money the paper half could not cover', async () => {
    vi.mocked(listRealizedByPortfolio).mockResolvedValue([
      { portfolio_id: 'p1', realized_pnl: 0, trade_count: 4, unrealized_pnl: 100, total_pnl: 100, uncosted_amount: 400 },
    ])
    renderPage()

    expect(await screen.findByText(/未覆盖 ¥400/)).toBeInTheDocument()
  })

  // The total is only over the codes that could be amortized. Showing it next to
  // codes it silently dropped is how a partial sum gets read as the whole story.
  it('flags the codes the realized total leaves out', async () => {
    vi.mocked(listRealizedByPortfolio).mockResolvedValue([
      { portfolio_id: 'p1', realized_pnl: 100, trade_count: 4, skipped_codes: ['110022'] },
    ])
    renderPage()

    expect(await screen.findByText(/不含 110022/)).toBeInTheDocument()
  })

  it('renders portfolio cards', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('Growth')).toBeInTheDocument())
    expect(screen.getByText(/3 个持仓/)).toBeInTheDocument()
  })

  it('shows invested and cash totals on the card', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('Growth')).toBeInTheDocument())
    expect(screen.getByText(/持仓 ¥1,000/)).toBeInTheDocument()
    expect(screen.getByText(/现金 ¥200/)).toBeInTheDocument()
  })

  it('shows the risk-profile badge on the card', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('Growth')).toBeInTheDocument())
    expect(screen.getByText('平衡')).toBeInTheDocument()
  })

  it('shows the estimated day P&L once quotes resolve', async () => {
    vi.mocked(getQuotes).mockResolvedValue({
      AAPL: { code: 'AAPL', name: 'AAPL', pct_chg: 2, date: TODAY },
      '600519': { code: '600519', name: '600519', pct_chg: -1, date: TODAY },
    } as never)
    renderPage()
    // 600 × +2% = +12, 400 × -1% = -4 → +8
    expect(await screen.findByText('+8')).toBeInTheDocument()
  })

  it('omits the day P&L when no quote could be fetched', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('Growth')).toBeInTheDocument())
    await waitFor(() => expect(getQuotes).toHaveBeenCalled())
    expect(screen.queryByText(/今日/)).not.toBeInTheDocument()
  })

  it('shows new-portfolio link', async () => {
    renderPage()
    await waitFor(() => screen.getByText('新建组合'))
    expect(screen.getByRole('link', { name: /新建组合/ })).toHaveAttribute('href', '/portfolios/new')
  })
})

describe('PortfoliosPage comparison', () => {
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([
      {
        id: 'p1', name: 'Growth', description: '', cash_amount: 200, risk_profile: 'balanced',
        holdings_count: 2, invested_amount: 1000,
        holdings: [{ code: 'AAPL', amount: 600 }, { code: '600519', amount: 400 }],
        created_at: 0, updated_at: 0,
      },
      {
        id: 'p2', name: 'Steady', description: '', cash_amount: 0, risk_profile: 'conservative',
        holdings_count: 1, invested_amount: 5000,
        holdings: [{ code: '600519', amount: 5000 }],
        created_at: 0, updated_at: 0,
      },
    ] as never)
    vi.mocked(getQuotes).mockResolvedValue({})
    vi.mocked(listRealizedByPortfolio).mockResolvedValue([])
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('compares the portfolios that are ticked', async () => {
    const user = userEvent.setup()
    renderPage()
    await waitFor(() => expect(screen.getByText('Growth')).toBeInTheDocument())

    // One selection is not a comparison yet.
    await user.click(screen.getByLabelText('对比 Growth'))
    expect(screen.queryByRole('table')).toBeNull()

    await user.click(screen.getByLabelText('对比 Steady'))
    const table = await screen.findByRole('table')
    expect(within(table).getByText('1,200')).toBeInTheDocument() // Growth total assets
    expect(within(table).getByText('5,000')).toBeInTheDocument() // Steady total assets
    // 600519 is held by both.
    expect(screen.getByText(/共同持仓/)).toHaveTextContent('600519')
  })

  it('clears the comparison', async () => {
    const user = userEvent.setup()
    renderPage()
    await waitFor(() => expect(screen.getByText('Growth')).toBeInTheDocument())
    await user.click(screen.getByLabelText('对比 Growth'))
    await user.click(screen.getByLabelText('对比 Steady'))
    expect(await screen.findByRole('table')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '清除对比' }))
    expect(screen.queryByRole('table')).toBeNull()
  })

  describe('在手机上', () => {
    // The checkbox that feeds the comparison lives in the corner of a desktop
    // card, and the phone list has no cards — so comparison could not be
    // reached at all from a phone.
    it('先有一个进得去的入口，选中后行变成开关', async () => {
      const user = userEvent.setup()
      await withMobileViewport(async () => {
        renderPage()
        await waitFor(() => expect(screen.getByText('Growth')).toBeInTheDocument())
        // Not a checkbox on every row: that costs the reading view 28px per book.
        expect(screen.queryByLabelText('对比 Growth')).toBeNull()
        // Until the mode is on, a row still goes to its book.
        expect(screen.getByRole('link', { name: /Growth/ })).toHaveAttribute('href', '/portfolios/p1')

        await user.click(screen.getByRole('button', { name: '对比组合' }))
        const row = screen.getByRole('button', { name: /Growth/ })
        expect(row).toHaveAttribute('aria-pressed', 'false')
        await user.click(row)
        expect(screen.getByRole('button', { name: /Growth/ })).toHaveAttribute('aria-pressed', 'true')
      })
    })

    // Transposed: the two figures being compared have to sit on one line, or the
    // reader is doing in their head the thing they opened a comparison to avoid.
    it('对比表转置：一行一个指标，一列一本账', async () => {
      const user = userEvent.setup()
      await withMobileViewport(async () => {
        renderPage()
        await waitFor(() => expect(screen.getByText('Growth')).toBeInTheDocument())
        await user.click(screen.getByRole('button', { name: '对比组合' }))
        await user.click(screen.getByRole('button', { name: /Growth/ }))
        await user.click(screen.getByRole('button', { name: /Steady/ }))

        // No table at all — 640px of columns is what this replaces.
        expect(screen.queryByRole('table')).toBeNull()
        const totals = screen.getByText('总资产').parentElement!
        expect(totals).toHaveTextContent('1,200')
        expect(totals).toHaveTextContent('5,000')
        expect(screen.getByText(/共同持仓/)).toHaveTextContent('600519')
      })
    })

    // Four columns on a 390px screen is ~70px each, which is not enough for a
    // money figure — say so rather than render something illegible.
    it('超过三个组合时说清楚要去掉几个，而不是挤成一团', async () => {
      const user = userEvent.setup()
      vi.mocked(listPortfolios).mockResolvedValue(
        Array.from({ length: 4 }, (_, i) => ({
          id: `p${i}`, name: `账${i}`, cash_amount: 0, risk_profile: 'balanced',
          holdings_count: 1, invested_amount: 1000,
          holdings: [{ code: '600519', amount: 1000 }], created_at: 0, updated_at: 0,
        })) as never,
      )
      await withMobileViewport(async () => {
        renderPage()
        await waitFor(() => expect(screen.getByText('账0')).toBeInTheDocument())
        await user.click(screen.getByRole('button', { name: '对比组合' }))
        for (const name of ['账0', '账1', '账2', '账3']) {
          await user.click(screen.getByRole('button', { name: new RegExp(name) }))
        }
        expect(screen.getByText(/一次最多对比 3 个组合/)).toHaveTextContent('去掉 1 个再看')
      })
    })

    // Leaving the mode is also how the selection is dropped: two controls for
    // one state is how they end up disagreeing.
    it('「完成对比」既退出模式也清掉选择', async () => {
      const user = userEvent.setup()
      await withMobileViewport(async () => {
        renderPage()
        await waitFor(() => expect(screen.getByText('Growth')).toBeInTheDocument())
        await user.click(screen.getByRole('button', { name: '对比组合' }))
        await user.click(screen.getByRole('button', { name: /Growth/ }))
        await user.click(screen.getByRole('button', { name: /Steady/ }))
        expect(screen.getByText('总资产')).toBeInTheDocument()

        await user.click(screen.getByRole('button', { name: '完成对比' }))
        expect(screen.queryByText('总资产')).toBeNull()
        expect(screen.getByRole('link', { name: /Growth/ })).toBeInTheDocument()
      })
    })
  })
})

describe('PortfoliosPage backup', () => {
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([] as never)
    vi.mocked(getQuotes).mockResolvedValue({})
    vi.mocked(listRealizedByPortfolio).mockResolvedValue([])
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('offers a whole-account backup download', async () => {
    renderPage()
    fireEvent.click(await screen.findByRole('button', { name: /导出备份/ }))
    // A button, not a link: the URL needs a short-lived ticket fetched first, so the
    // session token never reaches a query string nginx would log.
    expect(vi.mocked(openDownload).mock.calls.at(-1)?.[0]).toMatch(/\/backup/)
  })
})

describe('PortfoliosPage restore', () => {
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([] as never)
    vi.mocked(getQuotes).mockResolvedValue({})
    vi.mocked(listRealizedByPortfolio).mockResolvedValue([])
    vi.mocked(restoreBackup).mockResolvedValue({
      portfolios: 2, watchlists: 1, alerts: 3, trades: 7,
      report_templates: 2, schedules: 4, skipped: [],
    })
  })
  afterEach(() => {
    cleanup()
    vi.restoreAllMocks()
    vi.clearAllMocks()
  })

  it('restores a backup file and reports what came back', async () => {
    renderPage()
    const input = await screen.findByLabelText('恢复备份')
    const file = new File([JSON.stringify({ version: 1, portfolios: [] })], 'backup.json', { type: 'application/json' })
    fireEvent.change(input, { target: { files: [file] } })
    await screen.findByRole('dialog')
    acceptConfirm()
    await waitFor(() => expect(restoreBackup).toHaveBeenCalled())
    // react-query passes a context alongside the variables, so check arg 0.
    expect(vi.mocked(restoreBackup).mock.calls[0][0]).toEqual({ version: 1, portfolios: [] })
    // The ledger count is part of the report: a restore that silently dropped it
    // would look complete.
    expect(await screen.findByText(/组合 2 · 观察名单 1 · 告警 3 · 流水 7/)).toBeInTheDocument()
    // Templates and schedules were missing from the backup entirely; now that they
    // are in it, a report that omits them would look complete while hiding them.
    expect(screen.getByText(/报表模板 2 · 定时任务 4/)).toBeInTheDocument()
  })

  // A backup nobody can enumerate is one nobody can rely on.
  it('names what the backup file contains, and what it does not', async () => {
    renderPage()
    const button = await screen.findByRole('button', { name: /导出备份/ })
    const title = button.getAttribute('title') ?? ''
    for (const part of ['交易流水', '告警规则', '报表模板', '定时任务']) {
      expect(title).toContain(part)
    }
    expect(title).toContain('不含')
  })

  // An enabled schedule starts running again on restore, which is right and is
  // also a surprise if nobody said so.
  it('warns that restored schedules start running again', async () => {
    renderPage()
    const input = await screen.findByLabelText('恢复备份')
    const file = new File([JSON.stringify({ version: 1, portfolios: [] })], 'backup.json', { type: 'application/json' })
    fireEvent.change(input, { target: { files: [file] } })
    await screen.findByRole('dialog')
    expect(screen.getByText(/原来开着的会重新开始按时运行/)).toBeInTheDocument()
  })

  it('refuses a file that is not a backup', async () => {
    renderPage()
    const input = await screen.findByLabelText('恢复备份')
    fireEvent.change(input, { target: { files: [new File(['not json'], 'x.json', { type: 'application/json' })] } })
    expect(await screen.findByText(/不是有效的备份文件/)).toBeInTheDocument()
    expect(restoreBackup).not.toHaveBeenCalled()
  })
})

describe('PortfoliosPage long names', () => {
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([
      {
        id: 'p1', name: '组'.repeat(100), description: '描'.repeat(200), cash_amount: 0,
        risk_profile: 'balanced', holdings_count: 0, invested_amount: 0, holdings: [],
        created_at: 0, updated_at: 0,
      },
    ] as never)
    vi.mocked(getQuotes).mockResolvedValue({})
    vi.mocked(listRealizedByPortfolio).mockResolvedValue([])
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('truncates a long portfolio name instead of stretching the card', async () => {
    renderPage()
    const title = await screen.findByText('组'.repeat(100))
    expect(title.className).toMatch(/truncate/)
  })
})

describe('PortfoliosPage 全账号流水导出', () => {
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: 'Growth', description: '', cash_amount: 0, risk_profile: 'balanced',
        holdings_count: 1, invested_amount: 100, holdings: [], created_at: 0, updated_at: 0 },
    ] as never)
    vi.mocked(getQuotes).mockResolvedValue({})
    vi.mocked(listRealizedByPortfolio).mockResolvedValue([])
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // One download per book was the only way to answer "what did I trade last
  // year", and there was nothing to hand an accountant.
  it('提供一个下载所有组合流水的入口', async () => {
    renderPage()
    fireEvent.click(await screen.findByRole('button', { name: /导出全部流水/ }))
    expect(vi.mocked(openDownload).mock.calls.at(-1)?.[0]).toContain('/trades/export')
  })
})

describe('PortfoliosPage 对比表盈亏', () => {
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: 'Growth', description: '', cash_amount: 0, risk_profile: 'balanced',
        holdings_count: 1, invested_amount: 1000, holdings: [{ code: 'AAPL', amount: 1000 }],
        created_at: 0, updated_at: 0 },
      { id: 'p2', name: 'Income', description: '', cash_amount: 0, risk_profile: 'balanced',
        holdings_count: 1, invested_amount: 2000, holdings: [{ code: 'MSFT', amount: 2000 }],
        created_at: 0, updated_at: 0 },
    ] as never)
    vi.mocked(getQuotes).mockResolvedValue({})
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // Comparing two books without their P&L compares their size, not their result —
  // and the figures arrive in the request the cards already make.
  it('对比表带上已实现与合计盈亏', async () => {
    vi.mocked(listRealizedByPortfolio).mockResolvedValue([
      { portfolio_id: 'p1', realized_pnl: 500, trade_count: 4, unrealized_pnl: 300, total_pnl: 800 },
      // p2 has no ledger at all: an em dash, not a 0.
      { portfolio_id: 'p2', trade_count: 0 },
    ])
    renderPage()
    await waitFor(() => expect(screen.getByText('Growth')).toBeInTheDocument())
    fireEvent.click(screen.getByLabelText('对比 Growth'))
    fireEvent.click(screen.getByLabelText('对比 Income'))

    const table = await screen.findByRole('table')
    expect(within(table).getByText('+500')).toBeInTheDocument()
    expect(within(table).getByText('+800')).toBeInTheDocument()
    // p2's two cells are dashes rather than zeroes.
    expect(within(table).getAllByTitle(/还没有交易流水/).length).toBe(1)
  })
})

describe('PortfoliosPage 归档', () => {
  beforeEach(() => {
    vi.mocked(getQuotes).mockResolvedValue({})
    vi.mocked(listRealizedByPortfolio).mockResolvedValue([])
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: '在用', description: '', cash_amount: 0, risk_profile: 'balanced',
        holdings_count: 1, invested_amount: 100, holdings: [], created_at: 0, updated_at: 0 },
      { id: 'p2', name: '已结束', description: '', cash_amount: 0, risk_profile: 'balanced',
        holdings_count: 0, invested_amount: 0, holdings: [], created_at: 0, updated_at: 0,
        archived_at: '2026-05-01T00:00:00Z' },
    ] as never)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // Hiding them silently would leave someone hunting for a book they know exists.
  it('默认隐藏归档的账，但说清藏了几本', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('在用')).toBeInTheDocument())

    expect(screen.queryByText('已结束')).toBeNull()
    expect(screen.getByRole('button', { name: /已归档 1 本/ })).toBeInTheDocument()
  })

  it('点一下就能把归档的账显示出来', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('在用')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: /已归档 1 本/ }))

    expect(await screen.findByText('已结束')).toBeInTheDocument()
  })

  // An archived card has to look retired, or showing them turns the list back
  // into the thing archiving was meant to fix.
  it('归档的卡片标出归档时间', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('在用')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: /已归档 1 本/ }))

    expect(await screen.findByText(/2026-05-01 归档/)).toBeInTheDocument()
  })

  // No archived books means no control: an empty toggle is one more thing to read
  // on a page whose job is to show books.
  it('没有归档的账时不显示这个开关', async () => {
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: '在用', description: '', cash_amount: 0, risk_profile: 'balanced',
        holdings_count: 1, invested_amount: 100, holdings: [], created_at: 0, updated_at: 0 },
    ] as never)
    renderPage()
    await waitFor(() => expect(screen.getByText('在用')).toBeInTheDocument())

    expect(screen.queryByRole('button', { name: /已归档/ })).toBeNull()
  })

  /**
   * The wait is the shape of the list on a phone.
   *
   * One 128px grey slab that becomes a run of rows moves everything under it the
   * moment the request lands, and here that is the whole screen. A placeholder
   * that lies about the layout promises a position and then takes it back.
   */
  it('在手机上用列表形状的骨架等组合，而不是一块灰板', async () => {
    vi.mocked(listPortfolios).mockImplementation(() => new Promise(() => {}))
    await withMobileViewport(async () => {
      const { container } = renderPage()
      const status = await screen.findByRole('status')
      expect(status).toHaveTextContent('正在加载组合')
      // Four rows, four placeholder fields each — not one box.
      expect(container.querySelectorAll('.animate-pulse').length).toBeGreaterThanOrEqual(16)
    })
  })
})

describe('PortfoliosPage 全部归档后的空态', () => {
  beforeEach(() => {
    vi.mocked(getQuotes).mockResolvedValue({})
    vi.mocked(listRealizedByPortfolio).mockResolvedValue([])
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: '去年那本', description: '', cash_amount: 0, risk_profile: 'balanced',
        holdings_count: 0, invested_amount: 0, holdings: [], created_at: 0, updated_at: 0,
        archived_at: '2026-05-01T00:00:00Z' },
      { id: 'p2', name: '前年那本', description: '', cash_amount: 0, risk_profile: 'balanced',
        holdings_count: 0, invested_amount: 0, holdings: [], created_at: 0, updated_at: 0,
        archived_at: '2026-01-01T00:00:00Z' },
    ] as never)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // The list renders the un-archived books, so an empty case judged by the whole
  // response never fires here: the page went blank with nothing on it but a
  // toggle, and nothing saying why.
  it('说清是因为全部归档，而不是留一片空白', async () => {
    renderPage()

    expect(await screen.findByText('在用的组合都已归档')).toBeInTheDocument()
    expect(screen.getByText(/还留着持仓和流水/)).toBeInTheDocument()
  })

  // The toggle is the only way back to those books, so it has to survive the
  // empty state rather than be replaced by it.
  it('「显示已归档」还在，点开就看得到那些账', async () => {
    renderPage()
    await screen.findByText('在用的组合都已归档')

    const toggle = screen.getByRole('button', { name: /显示已归档 2 本/ })
    fireEvent.click(toggle)

    expect(await screen.findByText('去年那本')).toBeInTheDocument()
    expect(screen.queryByText('在用的组合都已归档')).toBeNull()
  })

  // Same hole on a phone, where the list is rows rather than cards — and where
  // the blank screen is the whole screen.
  it('在手机上也说清原因', async () => {
    await withMobileViewport(async () => {
      renderPage()

      expect(await screen.findByText('在用的组合都已归档')).toBeInTheDocument()
      expect(screen.getByRole('button', { name: /显示已归档 2 本/ })).toBeInTheDocument()
    })
  })

  // Telling someone with two retired books to create their first one hides their
  // history behind a message that is simply wrong — and the reverse is just as
  // wrong for a new account.
  it('一本都没有时还是引导新建，不提归档', async () => {
    vi.mocked(listPortfolios).mockResolvedValue([] as never)
    renderPage()

    expect(await screen.findByText(/还没有组合/)).toBeInTheDocument()
    expect(screen.queryByText('在用的组合都已归档')).toBeNull()
  })
})
