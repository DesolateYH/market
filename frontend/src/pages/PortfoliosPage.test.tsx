import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { PortfoliosPage } from './PortfoliosPage'

vi.mock('@/lib/portfolio-api', () => ({
  listPortfolios: vi.fn(),
}))
vi.mock('@/lib/quote-api', () => ({ getQuote: vi.fn() }))
import { listPortfolios } from '@/lib/portfolio-api'
import { getQuote } from '@/lib/quote-api'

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
    vi.mocked(getQuote).mockRejectedValue(new Error('no quote'))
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
    vi.mocked(getQuote).mockImplementation(async (code: string) =>
      ({ code, name: code, pct_chg: code === 'AAPL' ? 2 : -1 }) as never,
    )
    renderPage()
    // 600 × +2% = +12, 400 × -1% = -4 → +8
    expect(await screen.findByText('+8')).toBeInTheDocument()
  })

  it('omits the day P&L when no quote could be fetched', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('Growth')).toBeInTheDocument())
    await waitFor(() => expect(getQuote).toHaveBeenCalled())
    expect(screen.queryByText(/今日/)).not.toBeInTheDocument()
  })

  it('shows new-portfolio link', async () => {
    renderPage()
    await waitFor(() => screen.getByText('新建组合'))
    expect(screen.getByRole('link', { name: /新建组合/ })).toHaveAttribute('href', '/portfolios/new')
  })
})
