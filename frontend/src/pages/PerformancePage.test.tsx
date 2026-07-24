import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Routes, Route } from 'react-router-dom'
import { PerformancePage } from './PerformancePage'

vi.mock('@/lib/performance-api', async (importOriginal) => ({
  ...(await importOriginal() as object),
  getPerformance: vi.fn(),
}))
import { getPerformance } from '@/lib/performance-api'

function renderAt(path: string) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[path]}>
        <Routes><Route path="/portfolios/:id/performance" element={<PerformancePage />} /></Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('PerformancePage', () => {
  beforeEach(() => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: [], cumulative_return_pct: 0, max_drawdown_pct: 0, start_value: 0, end_value: 0, count: 0,
    } as never)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('reads the range from the URL so links and reloads keep it', async () => {
    renderAt('/portfolios/p1/performance?range=30d')
    await waitFor(() => expect(getPerformance).toHaveBeenCalledWith('p1', '30d'))
  })

  it('falls back to all for an unknown range value', async () => {
    renderAt('/portfolios/p1/performance?range=bogus')
    await waitFor(() => expect(getPerformance).toHaveBeenCalledWith('p1', 'all'))
  })

  it('shows the start and end nominal value when there is history', async () => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: [
        { t: '2026-01-01T00:00:00Z', value: 1000, cumulative_return_pct: 0, drawdown_pct: 0 },
        { t: '2026-02-01T00:00:00Z', value: 1100, cumulative_return_pct: 10, drawdown_pct: 0 },
      ],
      cumulative_return_pct: 10, max_drawdown_pct: 0, start_value: 1000, end_value: 1100, count: 2,
    } as never)
    renderAt('/portfolios/p1/performance')
    await waitFor(() => expect(screen.getByText('累计收益')).toBeInTheDocument())
    expect(screen.getByText(/名义价值 ¥1,000 → ¥1,100/)).toBeInTheDocument()
  })

  it('switches range when a range button is clicked', async () => {
    const user = userEvent.setup()
    renderAt('/portfolios/p1/performance')
    await waitFor(() => expect(getPerformance).toHaveBeenCalledWith('p1', 'all'))
    await user.click(screen.getByRole('button', { name: '7天' }))
    await waitFor(() => expect(getPerformance).toHaveBeenCalledWith('p1', '7d'))
  })
})
