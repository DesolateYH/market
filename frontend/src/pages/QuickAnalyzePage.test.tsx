import { describe, expect, it, vi, afterEach } from 'vitest'
import { render, screen, cleanup, waitFor, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Routes, Route } from 'react-router-dom'

const taskCenter = vi.hoisted(() => ({
  enqueueQuickAnalysis: vi.fn(async () => 't1'),
  getTask: vi.fn<(id?: string | null) => Task | undefined>(() => undefined),
}))
vi.mock('@/components/task-center-context', () => ({
  useTaskCenter: () => taskCenter,
}))
vi.mock('@/lib/me-api', () => ({
  getMyAIModel: vi.fn().mockResolvedValue({ provider: 'openai_compatible', model_label: 'm', ready: true }),
}))
// A plain variable rather than vi.fn(): the suites below call vi.clearAllMocks(),
// which would wipe a mocked return value and blow up the useAuth destructuring.
let authRole = 'member'
vi.mock('@/components/auth-context', () => ({
  useAuth: () => ({ user: { id: 'u1', username: 'u', role: authRole }, status: 'authenticated' }),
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
import type { Task } from '@/types'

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

afterEach(() => {
  cleanup()
  authRole = 'member'
})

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

  // "3 个持仓" is not a way back to the run you wanted.
  it('names what each past analysis covered', async () => {
    vi.mocked(listQuickRuns).mockResolvedValue([
      {
        id: 'q1', portfolio_id: '', triggered_by: 'manual', status: 'completed',
        started_at: '2026-07-25T02:00:00Z', holdings_count: 2,
        holding_labels: ['易方达消费', '贵州茅台'], warnings_count: 0, error_message: '',
      },
    ])
    renderAt('/quick-analyze')
    expect(await screen.findByText(/易方达消费、贵州茅台/)).toBeInTheDocument()
    // Everything is named, so there is nothing left to count.
    expect(screen.queryByText(/个持仓/)).toBeNull()
  })

  // The names are capped, so the count has to say that what is visible is not all.
  it('keeps the count when the names are truncated', async () => {
    vi.mocked(listQuickRuns).mockResolvedValue([
      {
        id: 'q1', portfolio_id: '', triggered_by: 'manual', status: 'completed',
        started_at: '2026-07-25T02:00:00Z', holdings_count: 9,
        holding_labels: ['易方达消费', '贵州茅台'], warnings_count: 0, error_message: '',
      },
    ])
    renderAt('/quick-analyze')
    expect(await screen.findByText(/易方达消费、贵州茅台 等 9 个持仓/)).toBeInTheDocument()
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

  it('sends an admin to 账号管理 instead of telling them to contact themselves', async () => {
    authRole = 'admin'
    vi.mocked(getMyAIModel).mockResolvedValue({ provider: 'openai_compatible', model_label: '', ready: false })
    renderAt('/quick-analyze')
    const link = await screen.findByRole('link', { name: '账号管理' })
    expect(link).toHaveAttribute('href', '/accounts')
    expect(screen.queryByText(/请联系管理员/)).not.toBeInTheDocument()
  })

  it('saves the entered holdings as a new portfolio and navigates to it', async () => {
    vi.mocked(getMyAIModel).mockResolvedValue({ provider: 'openai_compatible', model_label: 'm', ready: true })
    vi.mocked(createPortfolio).mockResolvedValue({ id: 'p9' })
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
    fireEvent.change(await screen.findByLabelText('组合名称'), { target: { value: '我的组合' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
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

describe('QuickAnalyzePage failed task', () => {
  const failedTask: Task = {
    id: 't1',
    type: 'quick_analysis',
    label: '快速分析',
    status: 'failed',
    error: 'AI 请求超时',
    created_at: 0,
    can_retry: true,
  }

  afterEach(() => {
    cleanup()
    taskCenter.getTask.mockImplementation(() => undefined)
    taskCenter.enqueueQuickAnalysis.mockClear()
    vi.mocked(listQuickRuns).mockClear()
  })

  async function analyzeThenFail() {
    vi.mocked(getMyAIModel).mockResolvedValue({ provider: 'openai_compatible', model_label: 'm', ready: true })
    vi.mocked(listQuickRuns).mockResolvedValue([])
    renderAt('/quick-analyze?code=600519')
    fireEvent.change(screen.getByPlaceholderText('金额'), { target: { value: '1000' } })
    taskCenter.getTask.mockImplementation((id) => (id ? failedTask : undefined))
    fireEvent.click(screen.getByRole('button', { name: /开始智能分析/ }))
    await waitFor(() => expect(taskCenter.enqueueQuickAnalysis).toHaveBeenCalled())
  }

  it('surfaces the failure reason instead of falling back to the empty state', async () => {
    await analyzeThenFail()
    expect(await screen.findByText('分析失败')).toBeInTheDocument()
    expect(screen.getByText('AI 请求超时')).toBeInTheDocument()
    expect(screen.queryByText(/分析报告会显示在这里/)).not.toBeInTheDocument()
  })

  it('offers a retry that re-runs the analysis', async () => {
    await analyzeThenFail()
    fireEvent.click(await screen.findByRole('button', { name: '重新分析' }))
    await waitFor(() => expect(taskCenter.enqueueQuickAnalysis).toHaveBeenCalledTimes(2))
  })

  it('falls back to a placeholder reason when the task recorded none', async () => {
    vi.mocked(getMyAIModel).mockResolvedValue({ provider: 'openai_compatible', model_label: 'm', ready: true })
    vi.mocked(listQuickRuns).mockResolvedValue([])
    renderAt('/quick-analyze?code=600519')
    fireEvent.change(screen.getByPlaceholderText('金额'), { target: { value: '1000' } })
    taskCenter.getTask.mockImplementation((id) => (id ? { ...failedTask, error: undefined } : undefined))
    fireEvent.click(screen.getByRole('button', { name: /开始智能分析/ }))
    expect(await screen.findByText('分析失败，未记录原因')).toBeInTheDocument()
  })

  // The history list is keyed on the task, not on a successful run id, so a
  // failed run still shows up without a manual refresh.
  it('refreshes the recent-analyses list when the task fails', async () => {
    await analyzeThenFail()
    await waitFor(() => expect(listQuickRuns).toHaveBeenCalledTimes(2))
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
