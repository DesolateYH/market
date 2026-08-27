import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor, fireEvent } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { toast } from 'sonner'
import { RecommendationTab } from './RecommendationTab'
import { TaskCenterContext, type TaskCenterValue } from './task-center-context'
import { acceptConfirm, confirmText, rejectConfirm } from '@/test/confirm'

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }))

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
    report: '## 调仓逻辑\n\n今日降低消费仓位。',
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
    expect(screen.getByRole('button', { name: '按建议更新持仓' })).toBeInTheDocument()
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

  it('spells out the destructive outcome before applying the plan to the portfolio', async () => {
    const api = await import('@/lib/recommendation-api')
    renderTab()
    await waitFor(() => expect(screen.getByRole('button', { name: '按建议更新持仓' })).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '按建议更新持仓' }))
    await screen.findByRole('dialog')
    const message = confirmText()
    expect(message).toContain('1 笔买入')
    expect(message).toContain('1 笔卖出')
    expect(message).toContain('成本基准')
    expect(message).toContain('无法撤销')

    rejectConfirm()
    await new Promise((resolve) => setTimeout(resolve, 20))
    expect(vi.mocked(api.executeRecommendation)).not.toHaveBeenCalled()

    fireEvent.click(screen.getByRole('button', { name: '按建议更新持仓' }))
    await screen.findByRole('dialog')
    acceptConfirm()
    await waitFor(() => expect(vi.mocked(api.executeRecommendation)).toHaveBeenCalledWith('r1'))
  })

  it('says what the successful execution changed', async () => {
    vi.mocked(toast.success).mockClear()
    renderTab()
    await waitFor(() => expect(screen.getByRole('button', { name: '按建议更新持仓' })).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '按建议更新持仓' }))
    await screen.findByRole('dialog')
    acceptConfirm()
    await waitFor(() => expect(vi.mocked(toast.success)).toHaveBeenCalled())
    expect(vi.mocked(toast.success).mock.calls[0][0]).toMatch(/持仓和现金已被覆盖/)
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
    expect(screen.queryByRole('button', { name: '按建议更新持仓' })).not.toBeInTheDocument()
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

  it('renders the AI report ahead of the numeric trade summary', async () => {
    renderTab()
    const heading = await screen.findByRole('heading', { name: '调仓逻辑' })
    expect(screen.getByText('今日降低消费仓位。')).toBeInTheDocument()
    // 结论先行: the narrative has to come before 买入合计…
    const summary = screen.getByText(/买入合计/)
    expect(heading.compareDocumentPosition(summary) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('omits the report card when the run carries no report', async () => {
    const api = await import('@/lib/recommendation-api')
    vi.mocked(api.getRecommendationRun).mockResolvedValueOnce({
      id: 'r1', portfolio_id: 'p1', status: 'completed', risk_profile: 'balanced', cash_amount: 200,
      total_asset_amount: 1200, targets: [], report: '', warnings: [], created_at: '2026-06-12T08:00:00Z',
      error_message: '',
      actions: [{ type: 'buy', code: '510300', name: '沪深300ETF', amount: 150, current_weight: 0, target_weight: 0.25, reason: '宽基', executable: true }],
    } as never)
    renderTab()
    await waitFor(() => expect(screen.getByText('沪深300ETF')).toBeInTheDocument())
    expect(screen.queryByText('AI 调仓说明')).not.toBeInTheDocument()
  })

  /**
   * A target resting on three corroborating kinds of evidence and one resting on a
   * single signal must not read as equally certain. The number is the model's own,
   * and until the scorecard exists it is unchecked — but hiding it makes every
   * target look equally sure, which is the stronger misstatement.
   */
  it('shows how sure the model was about each target', async () => {
    const api = await import('@/lib/recommendation-api')
    vi.mocked(api.getRecommendationRun).mockResolvedValueOnce({
      id: 'r1', portfolio_id: 'p1', status: 'completed', risk_profile: 'balanced', cash_amount: 200,
      total_asset_amount: 1200, report: '', warnings: [], created_at: '2026-08-27T08:00:00Z', error_message: '',
      targets: [{ code: '510300', name: '沪深300ETF', target_weight: 0.25, reason: '宽基', risk_note: '', is_new: true, is_new_sector: false, validated: true, confidence: 85 }],
      actions: [{ type: 'buy', code: '510300', name: '沪深300ETF', amount: 150, current_weight: 0, target_weight: 0.25, reason: '宽基', executable: true }],
    } as never)
    renderTab()
    expect(await screen.findByText('置信度 85')).toBeInTheDocument()
  })

  // Every run generated before the field existed has no confidence. Rendering 0
  // there would put a sentence in the model's mouth — "no conviction whatsoever" —
  // that it never said.
  it('says nothing when the model gave no confidence', async () => {
    const api = await import('@/lib/recommendation-api')
    vi.mocked(api.getRecommendationRun).mockResolvedValueOnce({
      id: 'r1', portfolio_id: 'p1', status: 'completed', risk_profile: 'balanced', cash_amount: 200,
      total_asset_amount: 1200, report: '', warnings: [], created_at: '2026-08-27T08:00:00Z', error_message: '',
      targets: [{ code: '510300', name: '沪深300ETF', target_weight: 0.25, reason: '宽基', risk_note: '', is_new: true, is_new_sector: false, validated: true }],
      actions: [{ type: 'buy', code: '510300', name: '沪深300ETF', amount: 150, current_weight: 0, target_weight: 0.25, reason: '宽基', executable: true }],
    } as never)
    renderTab()
    await waitFor(() => expect(screen.getByText('沪深300ETF')).toBeInTheDocument())
    expect(screen.queryByText(/置信度/)).not.toBeInTheDocument()
  })

  // Zero is a statement the model did make, and it is the one most worth seeing.
  it('shows a confidence of zero rather than treating it as absent', async () => {
    const api = await import('@/lib/recommendation-api')
    vi.mocked(api.getRecommendationRun).mockResolvedValueOnce({
      id: 'r1', portfolio_id: 'p1', status: 'completed', risk_profile: 'balanced', cash_amount: 200,
      total_asset_amount: 1200, report: '', warnings: [], created_at: '2026-08-27T08:00:00Z', error_message: '',
      targets: [{ code: '510300', name: '沪深300ETF', target_weight: 0.25, reason: '宽基', risk_note: '', is_new: true, is_new_sector: false, validated: true, confidence: 0 }],
      actions: [{ type: 'buy', code: '510300', name: '沪深300ETF', amount: 150, current_weight: 0, target_weight: 0.25, reason: '宽基', executable: true }],
    } as never)
    renderTab()
    expect(await screen.findByText('置信度 0')).toBeInTheDocument()
  })

  it('shows the target risk note under the action reason', async () => {
    const api = await import('@/lib/recommendation-api')
    vi.mocked(api.getRecommendationRun).mockResolvedValueOnce({
      id: 'r1', portfolio_id: 'p1', status: 'completed', risk_profile: 'balanced', cash_amount: 200,
      total_asset_amount: 1200, report: '', warnings: [], created_at: '2026-06-12T08:00:00Z', error_message: '',
      targets: [{ code: '510300', name: '沪深300ETF', target_weight: 0.25, reason: '宽基', risk_note: '跟踪误差偏大', is_new: true, validated: true }],
      actions: [{ type: 'buy', code: '510300', name: '沪深300ETF', amount: 150, current_weight: 0, target_weight: 0.25, reason: '宽基', executable: true }],
    } as never)
    renderTab()
    await waitFor(() => expect(screen.getByText('沪深300ETF')).toBeInTheDocument())
    expect(screen.getByText('风险提示：跟踪误差偏大')).toBeInTheDocument()
  })

  it('spells out that hold and watch rows need no money', async () => {
    const api = await import('@/lib/recommendation-api')
    vi.mocked(api.getRecommendationRun).mockResolvedValueOnce({
      id: 'r1', portfolio_id: 'p1', status: 'completed', risk_profile: 'balanced', cash_amount: 200,
      total_asset_amount: 1200, targets: [], report: '', warnings: [], created_at: '2026-06-12T08:00:00Z',
      error_message: '',
      actions: [
        { type: 'hold', code: '005827', name: '华夏中证500', amount: 0, current_weight: 0.12, target_weight: 0.12, reason: '维持', executable: false },
        { type: 'watch', code: '512880', name: '证券ETF', amount: 0, current_weight: 0, target_weight: 0.05, reason: '待观察', executable: false },
      ],
    } as never)
    renderTab()
    await waitFor(() => expect(screen.getByText('华夏中证500')).toBeInTheDocument())
    expect(screen.getByText('无需调整')).toBeInTheDocument()
    expect(screen.getByText('暂不建仓')).toBeInTheDocument()
    expect(screen.queryByText('¥0')).not.toBeInTheDocument()
  })

  it('labels the risk profile and the warnings card in Chinese', async () => {
    const api = await import('@/lib/recommendation-api')
    vi.mocked(api.getRecommendationRun).mockResolvedValueOnce({
      id: 'r1', portfolio_id: 'p1', status: 'completed', risk_profile: 'balanced', cash_amount: 200,
      total_asset_amount: 1200, targets: [], report: '', warnings: ['行业集中度偏高'],
      created_at: '2026-06-12T08:00:00Z', error_message: '',
      actions: [{ type: 'buy', code: '510300', name: '沪深300ETF', amount: 150, current_weight: 0, target_weight: 0.25, reason: '宽基', executable: true }],
    } as never)
    renderTab()
    await waitFor(() => expect(screen.getByText('沪深300ETF')).toBeInTheDocument())
    expect(screen.getByText(/风险档位 平衡/)).toBeInTheDocument()
    expect(screen.getByText('警告 (1)')).toBeInTheDocument()
    expect(screen.queryByText('Warnings')).not.toBeInTheDocument()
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

  it('tags a holding that opens a sector the portfolio never had', async () => {
    const api = await import('@/lib/recommendation-api')
    vi.mocked(api.getRecommendationRun).mockResolvedValue({
      id: 'r1', portfolio_id: 'p1', status: 'completed', risk_profile: 'balanced', cash_amount: 200,
      total_asset_amount: 1200, report: '', warnings: [], created_at: '2026-08-05T08:00:00Z', error_message: '',
      actions: [
        { type: 'buy', code: '000001', name: '工银前沿医疗股票A', amount: 100, current_weight: 0, target_weight: 0.08, reason: '新增医药暴露', executable: true },
        { type: 'sell', code: '110011', name: 'Fund A', amount: 100, current_weight: 0.8, target_weight: 0.5, reason: '降集中度', executable: true },
      ],
      targets: [
        { code: '000001', name: '工银前沿医疗股票A', target_weight: 0.08, reason: '新增医药暴露', risk_note: '', is_new: true, is_new_sector: true, validated: true },
        { code: '110011', name: 'Fund A', target_weight: 0.5, reason: '降集中度', risk_note: '', is_new: false, is_new_sector: false, validated: true },
      ],
    } as never)
    renderTab()
    // Only the fund that opens a new sector is tagged.
    expect(await screen.findByText('新领域')).toBeInTheDocument()
    expect(screen.getAllByText('新领域')).toHaveLength(1)
  })
})
