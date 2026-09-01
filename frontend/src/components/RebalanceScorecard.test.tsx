import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { RebalanceScorecard } from './RebalanceScorecard'
import { fetchRebalanceScorecard, type RebalanceScorecardResult } from '@/lib/rebalance-score-api'

vi.mock('@/lib/rebalance-score-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/rebalance-score-api')>('@/lib/rebalance-score-api')
  return { ...actual, fetchRebalanceScorecard: vi.fn() }
})

const result: RebalanceScorecardResult = {
  window_days: 180,
  horizon_days: 20,
  scorecard: {
    targets_total: 14,
    scored_count: 7,
    correct_count: 4,
    wrong_count: 2,
    flat_count: 1,
    not_directional_count: 3,
    pending_count: 3,
    excluded_count: 1,
    accuracy_pct: 66.67,
    avg_return_pct: 1.4,
    avg_excess_return_pct: -1.2,
    excess_compared_count: 3,
    confidence_buckets: [
      { label: '低（0-59）', min: 0, max: 59, scored: 5, correct_count: 4, wrong_count: 1, flat_count: 0, accuracy_pct: 80, avg_return_pct: 2.2 },
      { label: '中（60-79）', min: 60, max: 79, scored: 0, correct_count: 0, wrong_count: 0, flat_count: 0, accuracy_pct: null, avg_return_pct: null },
      { label: '高（80-100）', min: 80, max: 100, scored: 1, correct_count: 0, wrong_count: 1, flat_count: 0, accuracy_pct: null, avg_return_pct: null },
    ],
    no_confidence_count: 1,
    by_direction: [
      { direction: 'increase', label: '加仓', total: 8, scored: 5, decided_count: 5, correct_count: 4, accuracy_pct: 80, avg_return_pct: 2.2 },
      { direction: 'decrease', label: '减仓', total: 3, scored: 2, decided_count: 1, correct_count: 0, accuracy_pct: 0, avg_return_pct: -0.5 },
      { direction: 'flat', label: '维持', total: 3, scored: 0, decided_count: 0, correct_count: 0, accuracy_pct: null, avg_return_pct: null },
    ],
    denominator_note: '准确率分母为 6 个已分出对错的方向性目标（另有 1 个恰好持平不计对错；共 14 个目标，其中 3 个维持原仓位不计方向，3 个还不到评估时点，1 个无法评估）',
    caveats: ['方向取自目标仓位与当时持仓的差', '区间收益按累计净值计算'],
  },
  outcomes: [
    {
      run_id: 'r1', portfolio_id: 'p1', code: '110022', name: '易方达消费',
      direction: 'increase', current_weight: 0.05, target_weight: 0.2, confidence: 85,
      horizon_days: 20, entry_trade_date: '2026-07-02', entry_nav: 2, eval_trade_date: '2026-07-30',
      eval_nav: 2.1, return_pct: 5, correct: true,
    },
    {
      run_id: 'r1', portfolio_id: 'p1', code: '005827', name: '易方达蓝筹',
      direction: 'decrease', current_weight: 0.3, target_weight: 0.1, confidence: null,
      horizon_days: 20, entry_trade_date: '2026-07-02', entry_nav: 3, eval_trade_date: '2026-07-30',
      eval_nav: 3.09, return_pct: 3, correct: false,
    },
  ],
  skipped: [
    { run_id: 'r1', code: '000961', name: 'C', direction: 'flat', kind: 'not_directional', reason: '目标仓位与当时持仓一致' },
    { run_id: 'r2', code: '161725', name: 'D', direction: 'increase', kind: 'not_due', reason: '还不到评估时点' },
    { run_id: 'r2', code: '999999', name: 'E', direction: 'increase', kind: 'not_validated', reason: '未通过校验' },
  ],
}

function renderCard() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter>
        <RebalanceScorecard windowDays={180} />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('RebalanceScorecard', () => {
  it('leads with the denominator, then the accuracy it qualifies', async () => {
    vi.mocked(fetchRebalanceScorecard).mockResolvedValue(result)
    renderCard()
    expect(await screen.findByText(/准确率分母为 6 个已分出对错的方向性目标/)).toBeTruthy()
    expect(screen.getAllByText('66.7%').length).toBeGreaterThan(0)
  })

  // The bucket split is the reason a confidence is recorded at all: a high band
  // that is less accurate than a low one is the finding, and one blended number
  // averages exactly that away.
  it('splits accuracy by confidence and says how many targets were never rated', async () => {
    vi.mocked(fetchRebalanceScorecard).mockResolvedValue(result)
    renderCard()
    expect(await screen.findByText('低（0-59）')).toBeTruthy()
    expect(screen.getByText(/1 个目标没有置信度/)).toBeTruthy()
    // Below the sample floor the count stays and the ratio goes.
    expect(screen.getAllByText('样本不足').length).toBeGreaterThan(0)
  })

  it('breaks the result down by advised direction', async () => {
    vi.mocked(fetchRebalanceScorecard).mockResolvedValue(result)
    renderCard()
    expect(await screen.findByText('按调仓方向拆分')).toBeTruthy()
    expect(screen.getAllByText('加仓').length).toBeGreaterThan(0)
    expect(screen.getAllByText('减仓').length).toBeGreaterThan(0)
  })

  // A number that silently excluded a third of its input looks identical to one
  // that did not.
  it('groups and counts everything that stayed out of the statistic', async () => {
    vi.mocked(fetchRebalanceScorecard).mockResolvedValue(result)
    renderCard()
    expect(await screen.findByText('没有进入统计的目标')).toBeTruthy()
    expect(screen.getByText('未通过校验，没有发生调仓')).toBeTruthy()
    expect(screen.getByText('还不到评估时点')).toBeTruthy()
  })

  it('shows the caveats the backend shipped rather than a local copy', async () => {
    vi.mocked(fetchRebalanceScorecard).mockResolvedValue(result)
    renderCard()
    expect(await screen.findByText('方向取自目标仓位与当时持仓的差')).toBeTruthy()
  })

  it('says nothing has settled yet rather than reporting a zero', async () => {
    vi.mocked(fetchRebalanceScorecard).mockResolvedValue({
      ...result,
      scorecard: { ...result.scorecard, targets_total: 0 },
      outcomes: [],
      skipped: [],
    })
    renderCard()
    expect(await screen.findByText(/这个窗口里还没有调仓建议/)).toBeTruthy()
    expect(screen.queryByText('66.7%')).toBeNull()
  })

  it('surfaces a failed load instead of an empty card', async () => {
    vi.mocked(fetchRebalanceScorecard).mockRejectedValue(new Error('boom'))
    renderCard()
    expect(await screen.findByText(/未能取到调仓建议记分卡/)).toBeTruthy()
  })
})
