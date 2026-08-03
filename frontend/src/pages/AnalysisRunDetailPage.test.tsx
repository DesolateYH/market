import { describe, expect, it, vi, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { AnalysisRunDetailPage } from './AnalysisRunDetailPage'

vi.mock('@/lib/portfolio-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/portfolio-api')>('@/lib/portfolio-api')
  return { ...actual, getRun: vi.fn(), listRuns: vi.fn().mockResolvedValue([]) }
})
import { getRun, listRuns } from '@/lib/portfolio-api'

const run = (id: string, startedAt: string, holdings: { code: string; amount: number; name?: string }[]) =>
  ({
    id,
    portfolio_id: 'p1',
    triggered_by: 'manual',
    status: 'completed',
    started_at: startedAt,
    holdings: holdings.map((h) => ({
      code: h.code,
      amount: h.amount,
      allocation: 0,
      quote: { code: h.code, name: h.name ?? h.code },
    })),
    summary: { total_amount: 0, holdings_count: holdings.length },
    report: '',
    warnings: [],
    source_results: [],
    data_sources: [],
    error_message: '',
  }) as unknown as Awaited<ReturnType<typeof getRun>>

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
  afterEach(() => {
    cleanup()
    vi.useRealTimers()
  })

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

  it('compares the holdings against the previous run of the same portfolio', async () => {
    vi.mocked(listRuns).mockResolvedValue([
      { id: 'r1', portfolio_id: 'p1', triggered_by: 'manual', status: 'completed', started_at: '2026-02-02T00:00:00Z', holdings_count: 2, warnings_count: 0, error_message: '' },
      { id: 'r0', portfolio_id: 'p1', triggered_by: 'manual', status: 'completed', started_at: '2026-02-01T00:00:00Z', holdings_count: 2, warnings_count: 0, error_message: '' },
    ])
    vi.mocked(getRun).mockImplementation(async (id: string) =>
      id === 'r1'
        ? run('r1', '2026-02-02T00:00:00Z', [{ code: 'AAPL', name: '苹果', amount: 3000 }, { code: 'NEW', name: '新标的', amount: 500 }])
        : run('r0', '2026-02-01T00:00:00Z', [{ code: 'AAPL', name: '苹果', amount: 1000 }]),
    )

    renderPage()

    expect(await screen.findByText('与上次分析对比')).toBeInTheDocument()
    // 苹果 also appears in the holdings panel; the signed deltas are unique to
    // the comparison card.
    expect(await screen.findByText('+2,000')).toBeInTheDocument()
    expect(screen.getByText('+500')).toBeInTheDocument()
    expect(screen.getByText(/1,000 → 3,000/)).toBeInTheDocument()
  })

  it('omits the comparison when this is the first run', async () => {
    vi.mocked(listRuns).mockResolvedValue([
      { id: 'r1', portfolio_id: 'p1', triggered_by: 'manual', status: 'completed', started_at: '2026-02-02T00:00:00Z', holdings_count: 1, warnings_count: 0, error_message: '' },
    ])
    vi.mocked(getRun).mockResolvedValue(run('r1', '2026-02-02T00:00:00Z', [{ code: 'AAPL', amount: 1000 }]))

    renderPage()

    await waitFor(() => expect(screen.getByText('概要')).toBeInTheDocument())
    expect(screen.queryByText('与上次分析对比')).not.toBeInTheDocument()
  })

  it('explains a failed run instead of showing the "not configured yet" placeholder', async () => {
    vi.mocked(listRuns).mockResolvedValue([])
    vi.mocked(getRun).mockResolvedValue({
      ...run('r1', '2026-02-02T00:00:00Z', []),
      status: 'failed',
      report: '',
      error_message: '模型调用超时',
    })

    renderPage()

    expect(await screen.findByText('未生成报告')).toBeInTheDocument()
    expect(screen.queryByText(/配置模型并输入持仓后/)).not.toBeInTheDocument()
    expect(screen.getByText('这次运行失败，未生成报告。原因：模型调用超时')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '重新分析' })).toHaveAttribute('href', '/portfolios/p1/analyze')
  })

  it('shows the analyzing spinner while the run is still going', async () => {
    vi.mocked(listRuns).mockResolvedValue([])
    vi.mocked(getRun).mockResolvedValue({
      ...run('r1', '2026-02-02T00:00:00Z', []),
      status: 'running',
      report: '',
    })

    renderPage()

    expect(await screen.findByText(/正在准备分析/)).toBeInTheDocument()
    expect(screen.queryByText(/配置模型并输入持仓后/)).not.toBeInTheDocument()
  })

  it('polls a running run so it updates without a browser refresh', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    vi.mocked(listRuns).mockResolvedValue([])
    vi.mocked(getRun).mockResolvedValue({
      ...run('r1', '2026-02-02T00:00:00Z', []),
      status: 'running',
      report: '',
    })

    renderPage()

    await screen.findByText('概要')
    const before = vi.mocked(getRun).mock.calls.length
    await vi.advanceTimersByTimeAsync(3100)
    expect(vi.mocked(getRun).mock.calls.length).toBeGreaterThan(before)
  })
})
