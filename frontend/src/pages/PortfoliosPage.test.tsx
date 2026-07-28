import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { PortfoliosPage } from './PortfoliosPage'

vi.mock('@/lib/portfolio-api', () => ({
  listPortfolios: vi.fn(),
  backupUrl: () => '/api/backup?access_token=test',
}))
vi.mock('@/lib/quote-api', () => ({ getQuote: vi.fn(), getQuotes: vi.fn() }))
import { listPortfolios } from '@/lib/portfolio-api'
import { getQuotes } from '@/lib/quote-api'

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
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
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
      AAPL: { code: 'AAPL', name: 'AAPL', pct_chg: 2 },
      '600519': { code: '600519', name: '600519', pct_chg: -1 },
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
})

describe('PortfoliosPage backup', () => {
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([] as never)
    vi.mocked(getQuotes).mockResolvedValue({})
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('offers a whole-account backup download', async () => {
    renderPage()
    const link = await screen.findByRole('link', { name: /导出备份/ })
    expect(link.getAttribute('href')).toMatch(/\/backup/)
    expect(link).toHaveAttribute('download')
  })
})
