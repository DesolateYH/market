import { describe, expect, it, vi, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { PortfolioHistoryPage } from './PortfolioHistoryPage'

vi.mock('sonner', () => ({ toast: Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() }) }))
vi.mock('@/lib/portfolio-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/portfolio-api')>('@/lib/portfolio-api')
  return { ...actual, listRuns: vi.fn(), deleteRun: vi.fn() }
})
import { listRuns, deleteRun } from '@/lib/portfolio-api'

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={['/portfolios/p1/history']}>
        <Routes>
          <Route path="/portfolios/:id/history" element={<PortfolioHistoryPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('PortfolioHistoryPage', () => {
  afterEach(() => cleanup())

  it('shows an error state when the run history fails to load', async () => {
    vi.mocked(listRuns).mockRejectedValue(new Error('boom'))
    renderPage()
    await waitFor(() => expect(screen.getByText('加载失败')).toBeInTheDocument())
    // The table should not be rendered alongside the error.
    expect(screen.queryByText('运行记录')).not.toBeInTheDocument()
  })

  it('renders run rows on success', async () => {
    vi.mocked(listRuns).mockResolvedValue([
      {
        id: 'r1',
        started_at: '2026-01-01T00:00:00Z',
        status: 'completed',
        triggered_by: 'manual',
        holdings_count: 3,
        warnings_count: 0,
      },
    ] as Awaited<ReturnType<typeof listRuns>>)
    renderPage()
    await waitFor(() => expect(screen.getByText('完成')).toBeInTheDocument())
    expect(screen.getByText('运行记录')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '查看' })).toBeInTheDocument()
  })

  it('deletes a run after confirmation', async () => {
    vi.mocked(listRuns).mockResolvedValue([
      { id: 'r1', started_at: '2026-01-01T00:00:00Z', status: 'completed', triggered_by: 'manual', holdings_count: 3, warnings_count: 0 },
    ] as Awaited<ReturnType<typeof listRuns>>)
    vi.mocked(deleteRun).mockResolvedValue()
    const confirmSpy = vi.spyOn(window, 'confirm').mockReturnValue(false)
    renderPage()
    await waitFor(() => expect(screen.getByText('完成')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '删除' }))
    expect(vi.mocked(deleteRun)).not.toHaveBeenCalled()

    confirmSpy.mockReturnValue(true)
    fireEvent.click(screen.getByRole('button', { name: '删除' }))
    await waitFor(() => expect(vi.mocked(deleteRun)).toHaveBeenCalledWith('r1'))
    confirmSpy.mockRestore()
  })
})
