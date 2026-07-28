import { describe, expect, it, vi, afterEach } from 'vitest'
import { render, screen, cleanup, waitFor, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Routes, Route } from 'react-router-dom'

vi.mock('@/components/task-center-context', () => ({
  useTaskCenter: () => ({ enqueueQuickAnalysis: vi.fn(), getTask: () => undefined }),
}))
vi.mock('@/lib/me-api', () => ({
  getMyAIModel: vi.fn().mockResolvedValue({ provider: 'openai_compatible', model_label: 'm', ready: true }),
}))
vi.mock('@/lib/portfolio-api', async (importOriginal) => ({
  ...(await importOriginal() as object),
  getRun: vi.fn(),
  createPortfolio: vi.fn(),
  listQuickRuns: vi.fn().mockResolvedValue([]),
  listPortfolios: vi.fn().mockResolvedValue([
    { id: 'p1', name: '核心组合', holdings: [{ code: '110011', amount: 3000 }, { code: 'AAPL', amount: 2000 }] },
  ]),
}))

import { QuickAnalyzePage } from './QuickAnalyzePage'
import { getMyAIModel } from '@/lib/me-api'
import { createPortfolio, listQuickRuns } from '@/lib/portfolio-api'

function renderAt(path: string) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[path]}>
        <QuickAnalyzePage />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

afterEach(() => cleanup())

describe('QuickAnalyzePage', () => {
  it('prefills the code input from ?code=', () => {
    renderAt('/quick-analyze?code=600519')
    expect(screen.getByDisplayValue('600519')).toBeInTheDocument()
  })
  it('leaves the code input empty without a query param', () => {
    renderAt('/quick-analyze')
    expect(screen.getByPlaceholderText(/代码/)).toHaveValue('')
  })

  it('lists recent quick analyses with a link back into each run', async () => {
    vi.mocked(listQuickRuns).mockResolvedValue([
      {
        id: 'q1', portfolio_id: '', triggered_by: 'manual', status: 'completed',
        started_at: '2026-07-25T02:00:00Z', holdings_count: 3, warnings_count: 0, error_message: '',
      },
    ])
    renderAt('/quick-analyze')
    expect(await screen.findByText('最近的快速分析')).toBeInTheDocument()
    expect(screen.getByText(/3 个持仓/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /查看/ })).toHaveAttribute('href', '/runs/q1')
  })

  it('hides the history card when there are no quick analyses yet', async () => {
    vi.mocked(listQuickRuns).mockResolvedValue([])
    renderAt('/quick-analyze')
    await waitFor(() => expect(listQuickRuns).toHaveBeenCalled())
    expect(screen.queryByText('最近的快速分析')).not.toBeInTheDocument()
  })

  it('does not flash the not-configured banner while the AI model is loading', () => {
    vi.mocked(getMyAIModel).mockReturnValue(new Promise(() => {}))
    renderAt('/quick-analyze')
    expect(screen.queryByText(/尚未配置 AI/)).not.toBeInTheDocument()
  })

  it('shows the not-configured banner once loading settles and AI is not ready', async () => {
    vi.mocked(getMyAIModel).mockResolvedValue({ provider: 'openai_compatible', model_label: '', ready: false })
    renderAt('/quick-analyze')
    await waitFor(() => expect(screen.getByText(/尚未配置 AI/)).toBeInTheDocument())
  })

  it('saves the entered holdings as a new portfolio and navigates to it', async () => {
    vi.mocked(getMyAIModel).mockResolvedValue({ provider: 'openai_compatible', model_label: 'm', ready: true })
    vi.mocked(createPortfolio).mockResolvedValue({ id: 'p9' })
    vi.spyOn(window, 'prompt').mockReturnValue('我的组合')
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={['/quick-analyze?code=600519']}>
          <Routes>
            <Route path="/quick-analyze" element={<QuickAnalyzePage />} />
            <Route path="/portfolios/:id" element={<div>PORTFOLIO_DETAIL</div>} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    )
    fireEvent.change(screen.getByPlaceholderText('金额'), { target: { value: '1000' } })
    fireEvent.click(screen.getByRole('button', { name: /保存为组合/ }))
    await waitFor(() =>
      expect(createPortfolio).toHaveBeenCalledWith({
        name: '我的组合',
        description: '',
        cash_amount: 0,
        risk_profile: 'balanced',
        holdings: [{ code: '600519', amount: 1000 }],
      }),
    )
    await waitFor(() => expect(screen.getByText('PORTFOLIO_DETAIL')).toBeInTheDocument())
  })

  it('does not prompt or save when holdings are invalid', async () => {
    vi.mocked(getMyAIModel).mockResolvedValue({ provider: 'openai_compatible', model_label: 'm', ready: true })
    const promptSpy = vi.spyOn(window, 'prompt')
    promptSpy.mockClear()
    vi.mocked(createPortfolio).mockClear()
    renderAt('/quick-analyze')
    fireEvent.click(screen.getByRole('button', { name: /保存为组合/ }))
    await waitFor(() => expect(screen.getByText(/请输入至少一个有效的持仓/)).toBeInTheDocument())
    expect(promptSpy).not.toHaveBeenCalled()
    expect(createPortfolio).not.toHaveBeenCalled()
  })
})

describe('QuickAnalyzePage load from portfolio', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('fills the editor from an existing portfolio', async () => {
    renderAt('/quick-analyze')
    const picker = await screen.findByLabelText('从组合载入')
    fireEvent.change(picker, { target: { value: 'p1' } })

    await waitFor(() => expect(screen.getAllByPlaceholderText(/代码/)).toHaveLength(2))
    const codes = screen.getAllByPlaceholderText(/代码/).map((el) => (el as HTMLInputElement).value)
    expect(codes).toEqual(['110011', 'AAPL'])
    const amounts = screen.getAllByPlaceholderText(/金额/).map((el) => (el as HTMLInputElement).value)
    expect(amounts).toEqual(['3000', '2000'])
  })

  it('resets the picker so the same portfolio can be loaded again', async () => {
    renderAt('/quick-analyze')
    const picker = (await screen.findByLabelText('从组合载入')) as HTMLSelectElement
    fireEvent.change(picker, { target: { value: 'p1' } })
    await waitFor(() => expect(screen.getAllByPlaceholderText(/代码/)).toHaveLength(2))
    expect(picker.value).toBe('')
  })
})
