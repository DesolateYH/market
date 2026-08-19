import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { AccountHoldingsCard } from './AccountHoldingsCard'
import { listPortfolios } from '@/lib/portfolio-api'
import { getQuotes } from '@/lib/quote-api'

vi.mock('@/lib/portfolio-api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/portfolio-api')>()),
  listPortfolios: vi.fn(),
}))
vi.mock('@/lib/quote-api', () => ({ getQuote: vi.fn(), getQuotes: vi.fn() }))

function renderCard(books: unknown[]) {
  vi.mocked(listPortfolios).mockResolvedValue(books as never)
  vi.mocked(getQuotes).mockResolvedValue({} as never)
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter><AccountHoldingsCard /></MemoryRouter>
    </QueryClientProvider>,
  )
}

const twoBooks = [
  { id: 'p1', name: '核心组合', holdings: [{ code: '110022', name: '易方达消费', amount: 6000 }, { code: '005827', amount: 4000 }] },
  { id: 'p2', name: '卫星组合', holdings: [{ code: '110022', amount: 2000 }] },
]

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('AccountHoldingsCard', () => {
  // A position split across books can add up to more than anything visible in any
  // one of them, and nothing in the app put the two together.
  it('把同一个代码在几本账里的仓位合并成一行', async () => {
    renderCard(twoBooks)
    expect(await screen.findByText('易方达消费')).toBeInTheDocument()
    expect(screen.getByText('¥8,000')).toBeInTheDocument()
    // Both books are named on the row, so the same code shows where it is split.
    expect(screen.getAllByText(/核心组合/).length).toBeGreaterThan(0)
    expect(screen.getAllByText(/卫星组合/).length).toBeGreaterThan(0)
  })

  it('说明占比的分母', async () => {
    renderCard(twoBooks)
    expect(await screen.findByText(/分母是全部账的持仓合计/)).toBeInTheDocument()
  })

  // Long lists get folded so the card cannot push the rest of the dashboard away.
  it('超过八行时折叠，并说明省了多少', async () => {
    const many = [{
      id: 'p1', name: '核心组合',
      holdings: Array.from({ length: 12 }, (_, i) => ({ code: `00${i}`, amount: 1000 - i })),
    }]
    renderCard(many)
    const more = await screen.findByRole('button', { name: /展开其余 4 个标的/ })
    expect(screen.queryByText('0011')).toBeNull()
    fireEvent.click(more)
    expect(await screen.findByText('0011')).toBeInTheDocument()
  })

  it('没有持仓时说去哪里录', async () => {
    renderCard([])
    expect(await screen.findByText(/还没有持仓/)).toBeInTheDocument()
  })

  it('取数失败时给可重试的错误态', async () => {
    vi.mocked(listPortfolios).mockRejectedValue(new Error('boom'))
    vi.mocked(getQuotes).mockResolvedValue({} as never)
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter><AccountHoldingsCard /></MemoryRouter>
      </QueryClientProvider>,
    )
    await waitFor(() => expect(screen.getByText('未能取到持仓')).toBeInTheDocument())
  })
})
