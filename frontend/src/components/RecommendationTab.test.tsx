import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor, fireEvent } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { RecommendationTab } from './RecommendationTab'
import { TaskCenterContext, type TaskCenterValue } from './task-center-context'

vi.mock('@/lib/recommendation-api', () => ({
  listRecommendations: vi.fn().mockResolvedValue([
    { id: 'r1', status: 'completed', actions_count: 2, warnings_count: 0, created_at: '2026-06-12T08:00:00Z', risk_profile: 'balanced', total_asset_amount: 1200 },
  ]),
  getRecommendationRun: vi.fn().mockResolvedValue({
    id: 'r1',
    portfolio_id: 'p1',
    status: 'completed',
    risk_profile: 'balanced',
    cash_amount: 200,
    total_asset_amount: 1200,
    actions: [
      { type: 'buy', code: '510300', name: '沪深300ETF', amount: 150, current_weight: 0, target_weight: 0.25, reason: '宽基', executable: true },
      { type: 'sell', code: '110011', name: 'Fund A', amount: 100, current_weight: 0.8, target_weight: 0.5, reason: '降集中度', executable: true },
    ],
    targets: [],
    report: '报告',
    warnings: [],
    created_at: '2026-06-12T08:00:00Z',
    error_message: '',
  }),
  executeRecommendation: vi.fn().mockResolvedValue(undefined),
}))

function renderTab(value?: Partial<TaskCenterValue>) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const ctx: TaskCenterValue = {
    tasks: [],
    enqueuePortfolioAnalysis: vi.fn(),
    enqueueRecommendation: vi.fn().mockResolvedValue('task-1'),
    enqueueQuickAnalysis: vi.fn(),
    getTask: () => undefined,
    cancel: vi.fn(),
    retry: vi.fn(),
    clear: vi.fn(),
    clearFinished: vi.fn(),
    ...value,
  } as unknown as TaskCenterValue
  return {
    ctx,
    ...render(
      <QueryClientProvider client={qc}>
        <TaskCenterContext.Provider value={ctx}>
          <RecommendationTab portfolioId="p1" />
        </TaskCenterContext.Provider>
      </QueryClientProvider>,
    ),
  }
}

describe('RecommendationTab', () => {
  afterEach(() => cleanup())

  it('renders grouped actions and execute button', async () => {
    renderTab()
    await waitFor(() => expect(screen.getByText('沪深300ETF')).toBeInTheDocument())
    expect(screen.getByText('买入')).toBeInTheDocument()
    expect(screen.getByText('卖出')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '标记已执行' })).toBeInTheDocument()
  })

  it('shows the net cash impact of the plan', async () => {
    renderTab()
    await waitFor(() => expect(screen.getByText('沪深300ETF')).toBeInTheDocument())
    // buy 150, sell 100 -> net cash -50
    expect(screen.getByText(/买入合计 ¥150 · 卖出合计 ¥100 · 净现金变动 ¥-50/)).toBeInTheDocument()
  })

  it('enqueues a recommendation task on generate', async () => {
    const user = userEvent.setup()
    const { ctx } = renderTab()
    await waitFor(() => expect(screen.getByRole('button', { name: '生成今日建议' })).toBeInTheDocument())
    await user.click(screen.getByRole('button', { name: '生成今日建议' }))
    await waitFor(() => expect(ctx.enqueueRecommendation).toHaveBeenCalledWith('p1', '调仓建议'))
  })

  it('copies the plan as a trade list', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
    renderTab()
    await waitFor(() => expect(screen.getByText('沪深300ETF')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '复制交易清单' }))
    await waitFor(() =>
      expect(writeText).toHaveBeenCalledWith('买入 沪深300ETF(510300) ¥150\n卖出 Fund A(110011) ¥100'),
    )
  })

  it('asks for confirmation before applying the plan to the portfolio', async () => {
    const api = await import('@/lib/recommendation-api')
    const confirmSpy = vi.spyOn(window, 'confirm').mockReturnValue(false)
    renderTab()
    await waitFor(() => expect(screen.getByRole('button', { name: '标记已执行' })).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '标记已执行' }))
    await new Promise((resolve) => setTimeout(resolve, 20))
    expect(vi.mocked(api.executeRecommendation)).not.toHaveBeenCalled()

    confirmSpy.mockReturnValue(true)
    fireEvent.click(screen.getByRole('button', { name: '标记已执行' }))
    await waitFor(() => expect(vi.mocked(api.executeRecommendation)).toHaveBeenCalledWith('r1'))
    confirmSpy.mockRestore()
  })

  it('explains a failed run and offers a regenerate', async () => {
    const api = await import('@/lib/recommendation-api')
    vi.mocked(api.listRecommendations).mockResolvedValueOnce([
      { id: 'r9', status: 'failed', actions_count: 0, warnings_count: 0, created_at: '2026-06-14T08:00:00Z', risk_profile: 'balanced', total_asset_amount: 0 },
    ] as never)
    vi.mocked(api.getRecommendationRun).mockResolvedValueOnce({
      id: 'r9', portfolio_id: 'p1', status: 'failed', risk_profile: 'balanced', cash_amount: 0,
      total_asset_amount: 0, actions: [], targets: [], report: '', warnings: [],
      created_at: '2026-06-14T08:00:00Z', error_message: 'AI 返回了无法解析的内容',
    } as never)
    renderTab()
    await waitFor(() => expect(screen.getByText('生成失败')).toBeInTheDocument())
    expect(screen.getByText(/AI 返回了无法解析的内容/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '标记已执行' })).not.toBeInTheDocument()
  })

  it('labels run status in Chinese in the history list', async () => {
    renderTab()
    await waitFor(() => expect(screen.getByText('沪深300ETF')).toBeInTheDocument())
    expect(screen.getByText(/已完成 · 2 个动作/)).toBeInTheDocument()
  })

  it('has no compare control when only one run exists', async () => {
    renderTab()
    await waitFor(() => expect(screen.getByText('沪深300ETF')).toBeInTheDocument())
    expect(screen.queryByRole('button', { name: /对比上一份/ })).not.toBeInTheDocument()
  })

  it('shows the action changes when comparing against the previous run', async () => {
    const api = await import('@/lib/recommendation-api')
    vi.mocked(api.listRecommendations).mockResolvedValue([
      { id: 'r2', status: 'completed', actions_count: 2, warnings_count: 0, created_at: '2026-06-13T08:00:00Z', risk_profile: 'balanced', total_asset_amount: 1200 },
      { id: 'r1', status: 'completed', actions_count: 2, warnings_count: 0, created_at: '2026-06-12T08:00:00Z', risk_profile: 'balanced', total_asset_amount: 1200 },
    ] as never)
    vi.mocked(api.getRecommendationRun).mockImplementation((id: string) =>
      Promise.resolve({
        id, portfolio_id: 'p1', status: 'completed', risk_profile: 'balanced', cash_amount: 200,
        total_asset_amount: 1200, targets: [], report: '', warnings: [], created_at: '', error_message: '',
        actions: id === 'r2'
          ? [{ type: 'sell', code: '110011', name: 'Fund A', amount: 100, current_weight: 0.8, target_weight: 0.5, reason: '', executable: true }]
          : [{ type: 'hold', code: '110011', name: 'Fund A', amount: 100, current_weight: 0.8, target_weight: 0.8, reason: '', executable: true }],
      } as never),
    )
    const user = userEvent.setup()
    renderTab()
    await waitFor(() => expect(screen.getByRole('button', { name: /对比上一份/ })).toBeInTheDocument())
    await user.click(screen.getByRole('button', { name: /对比上一份/ }))
    // Fund A went 持有 → 卖出 between the previous and current run
    await waitFor(() => expect(screen.getByText('变化对比')).toBeInTheDocument())
    expect(screen.getByText(/持有 → 卖出/)).toBeInTheDocument()
  })
})
