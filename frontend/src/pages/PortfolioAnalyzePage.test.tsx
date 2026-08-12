import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { PortfolioAnalyzePage } from './PortfolioAnalyzePage'
import { TaskCenterContext, type TaskCenterValue } from '@/components/task-center-context'

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }))
vi.mock('@/lib/portfolio-api', async (importOriginal) => ({
  ...(await importOriginal() as object),
  getPortfolio: vi.fn(),
  getRun: vi.fn(),
}))
vi.mock('@/lib/me-api', () => ({ getMyAIModel: vi.fn() }))
const mockUseAuth = vi.fn()
vi.mock('@/components/auth-context', () => ({ useAuth: () => mockUseAuth() }))
import { getPortfolio, getRun } from '@/lib/portfolio-api'
import { getMyAIModel } from '@/lib/me-api'

type Task = { status: string; stage?: string; result_run_id?: string }

function renderPage(task?: Task, enqueue = vi.fn().mockResolvedValue('task-1')) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const ctx = {
    tasks: [],
    enqueuePortfolioAnalysis: enqueue,
    enqueueRecommendation: vi.fn(),
    enqueueQuickAnalysis: vi.fn(),
    getTask: () => task,
    cancel: vi.fn(),
    retry: vi.fn(),
    clear: vi.fn(),
    clearFinished: vi.fn(),
  } as unknown as TaskCenterValue
  return {
    enqueue,
    ...render(
      <QueryClientProvider client={qc}>
        <TaskCenterContext.Provider value={ctx}>
          <MemoryRouter initialEntries={['/portfolios/p1/analyze']}>
            <Routes>
              <Route path="/portfolios/:id/analyze" element={<PortfolioAnalyzePage />} />
            </Routes>
          </MemoryRouter>
        </TaskCenterContext.Provider>
      </QueryClientProvider>,
    ),
  }
}

describe('PortfolioAnalyzePage', () => {
  beforeEach(() => {
    vi.mocked(getPortfolio).mockResolvedValue({ id: 'p1', name: '核心组合', holdings: [] } as never)
    vi.mocked(getMyAIModel).mockResolvedValue({ provider: 'openai_compatible', model_label: 'gpt-4o', ready: true })
    mockUseAuth.mockReturnValue({ user: { id: 'u2', username: 'user', role: 'member' }, status: 'authenticated' })
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('enqueues an analysis for the portfolio', async () => {
    const { enqueue } = renderPage()
    // The button is enabled from the first paint now, so wait on the portfolio
    // itself — its name is what goes into the task label.
    await screen.findByRole('heading', { name: '分析 · 核心组合' })
    fireEvent.click(screen.getByRole('button', { name: '开始分析' }))
    await waitFor(() => expect(enqueue).toHaveBeenCalledWith('p1', '组合分析 · 核心组合', 'standard'))
  })

  // Three model calls is a materially different thing to start than one, so the
  // deeper mode has to be chosen deliberately — it can never be what an
  // untouched button does.
  it('只有勾选后才发起深度分析，默认走常规', async () => {
    const { enqueue } = renderPage()
    await screen.findByRole('heading', { name: '分析 · 核心组合' })

    fireEvent.click(screen.getByRole('checkbox', { name: /深度分析/ }))
    fireEvent.click(screen.getByRole('button', { name: '开始深度分析' }))

    await waitFor(() =>
      expect(enqueue).toHaveBeenCalledWith('p1', '组合分析（深度） · 核心组合', 'debate'),
    )
  })

  it('勾选前说清深度分析的代价', async () => {
    renderPage()
    await screen.findByRole('heading', { name: '分析 · 核心组合' })

    expect(screen.getByText(/约需常规分析三倍的时间与 token/)).toBeInTheDocument()
    expect(screen.getByText(/某一轮失败会自动退回常规分析并说明是哪一轮/)).toBeInTheDocument()
  })

  it('blocks the button and warns when no AI is configured', async () => {
    vi.mocked(getMyAIModel).mockResolvedValue({ provider: 'openai_compatible', model_label: '', ready: false })
    renderPage()
    expect(await screen.findByText(/尚未配置 AI/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '开始分析' })).toBeDisabled()
  })

  it('does not flash the not-configured banner while the AI model is loading', () => {
    vi.mocked(getMyAIModel).mockReturnValue(new Promise(() => {}))
    renderPage()
    expect(screen.queryByText(/尚未配置 AI/)).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: '开始分析' })).toBeEnabled()
  })

  it('sends an admin to 账号管理 instead of telling them to contact themselves', async () => {
    mockUseAuth.mockReturnValue({ user: { id: 'u1', username: 'admin', role: 'admin' }, status: 'authenticated' })
    vi.mocked(getMyAIModel).mockResolvedValue({ provider: 'openai_compatible', model_label: '', ready: false })
    renderPage()
    expect(await screen.findByRole('link', { name: '账号管理' })).toHaveAttribute('href', '/accounts')
    expect(screen.queryByText(/请联系管理员/)).not.toBeInTheDocument()
  })

  it('shows the archived report once the task succeeds', async () => {
    vi.mocked(getRun).mockResolvedValue({
      id: 'r1', status: 'completed', report: '# 分析报告正文', warnings: [],
    } as never)
    renderPage({ status: 'succeeded', result_run_id: 'r1' })
    expect(await screen.findByText('分析报告正文')).toBeInTheDocument()
  })

  it('surfaces the failure reason of a failed run', async () => {
    vi.mocked(getRun).mockResolvedValue({
      id: 'r1', status: 'failed', report: '', warnings: [], error_message: 'AI 调用超时',
    } as never)
    renderPage({ status: 'succeeded', result_run_id: 'r1' })
    expect(await screen.findByText(/AI 调用超时/)).toBeInTheDocument()
  })
})
