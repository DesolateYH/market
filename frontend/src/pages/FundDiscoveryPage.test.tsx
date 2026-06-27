import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { FundDiscoveryPage } from './FundDiscoveryPage'
import { TaskCenterContext, type TaskCenterValue } from '@/components/task-center-context'

vi.mock('@/lib/industry-api', () => ({
  listIndustries: vi.fn().mockResolvedValue([{ key: 'baijiu', label: '食品饮料/白酒' }]),
  listIndustryRuns: vi.fn().mockResolvedValue([
    { id: 'ir1', industry_key: 'baijiu', industry_label: '食品饮料/白酒', status: 'completed', picks_count: 1, warnings_count: 0, created_at: '2026-06-27T00:00:00Z' },
  ]),
  getIndustryRun: vi.fn().mockResolvedValue({
    id: 'ir1', industry_key: 'baijiu', industry_label: '食品饮料/白酒', status: 'completed',
    report: '# 报告', warnings: [], created_at: '2026-06-27T00:00:00Z',
    picks: [{ code: '161725', name: '招商中证白酒指数C', score: 0.9, reason: '龙头集中度高', risk_note: '单一行业波动', position: 0, return_1y: 12.3 }],
  }),
}))

vi.mock('@/lib/watchlist-api', () => ({
  listWatchlists: vi.fn().mockResolvedValue([]),
  updateWatchlist: vi.fn().mockResolvedValue(undefined),
}))

function renderPage(value?: Partial<TaskCenterValue>) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const ctx = {
    tasks: [],
    enqueuePortfolioAnalysis: vi.fn(),
    enqueueRecommendation: vi.fn(),
    enqueueIndustryRecommendation: vi.fn().mockResolvedValue('task-x'),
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
          <FundDiscoveryPage />
        </TaskCenterContext.Provider>
      </QueryClientProvider>,
    ),
  }
}

describe('FundDiscoveryPage', () => {
  afterEach(() => cleanup())

  it('renders the latest run picks', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('招商中证白酒指数C')).toBeInTheDocument())
    expect(screen.getByText('龙头集中度高')).toBeInTheDocument()
  })

  it('enqueues an industry recommendation when an industry is chosen', async () => {
    const user = userEvent.setup()
    const { ctx } = renderPage()
    await waitFor(() => expect(screen.getByRole('button', { name: '食品饮料/白酒' })).toBeInTheDocument())
    await user.click(screen.getByRole('button', { name: '食品饮料/白酒' }))
    await user.click(screen.getByRole('button', { name: '推荐优秀基金' }))
    await waitFor(() => expect(ctx.enqueueIndustryRecommendation).toHaveBeenCalledWith('baijiu'))
  })
})
