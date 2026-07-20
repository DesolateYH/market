import { describe, expect, it, vi, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { AnalysisRunDetailPage } from './AnalysisRunDetailPage'

vi.mock('@/lib/portfolio-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/portfolio-api')>('@/lib/portfolio-api')
  return { ...actual, getRun: vi.fn() }
})
import { getRun } from '@/lib/portfolio-api'

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={['/portfolios/p1/runs/r1']}>
        <Routes>
          <Route path="/portfolios/:id/runs/:runId" element={<AnalysisRunDetailPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('AnalysisRunDetailPage', () => {
  afterEach(() => cleanup())

  it('shows the source-results panel for an archived run', async () => {
    vi.mocked(getRun).mockResolvedValue({
      id: 'r1',
      portfolio_id: 'p1',
      triggered_by: 'manual',
      status: 'completed',
      started_at: '2026-01-01T00:00:00Z',
      holdings: [],
      summary: { total_amount: 0, holdings_count: 0 },
      report: '# 报告',
      warnings: [],
      source_results: [
        {
          id: 's1',
          name: 'EastMoney 行情',
          type: 'market_quote',
          status: 'success',
          summary: '行情摘要',
          fetched_at: '2026-01-01T00:00:00Z',
        },
      ],
      data_sources: ['EastMoney'],
      error_message: '',
    } as Awaited<ReturnType<typeof getRun>>)

    renderPage()

    await waitFor(() => expect(screen.getByText('本次信息源')).toBeInTheDocument())
    expect(screen.getByText('EastMoney 行情')).toBeInTheDocument()
  })
})
