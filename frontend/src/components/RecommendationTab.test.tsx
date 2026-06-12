import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { RecommendationTab } from './RecommendationTab'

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
  generateRecommendation: vi.fn().mockResolvedValue({ id: 'r2' }),
  executeRecommendation: vi.fn().mockResolvedValue(undefined),
}))

function renderTab() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <RecommendationTab portfolioId="p1" />
    </QueryClientProvider>,
  )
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

  it('generates a new recommendation', async () => {
    const user = userEvent.setup()
    renderTab()
    await waitFor(() => expect(screen.getByRole('button', { name: '生成今日建议' })).toBeInTheDocument())
    await user.click(screen.getByRole('button', { name: '生成今日建议' }))
    await waitFor(() => expect(screen.getByText('沪深300ETF')).toBeInTheDocument())
  })
})
