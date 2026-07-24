import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { PortfoliosPage } from './PortfoliosPage'

vi.mock('@/lib/portfolio-api', () => ({
  listPortfolios: vi.fn(),
}))
import { listPortfolios } from '@/lib/portfolio-api'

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
        created_at: 0,
        updated_at: 0,
      },
    ] as never)
  })
  afterEach(() => cleanup())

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

  it('shows new-portfolio link', async () => {
    renderPage()
    await waitFor(() => screen.getByText('新建组合'))
    expect(screen.getByRole('link', { name: /新建组合/ })).toHaveAttribute('href', '/portfolios/new')
  })
})
