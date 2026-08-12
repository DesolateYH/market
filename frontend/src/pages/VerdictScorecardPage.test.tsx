import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { VerdictScorecardPage } from './VerdictScorecardPage'
import { fetchVerdictScorecard, type VerdictScorecardResult } from '@/lib/verdict-api'

vi.mock('@/lib/verdict-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/verdict-api')>('@/lib/verdict-api')
  return { ...actual, fetchVerdictScorecard: vi.fn() }
})

const result: VerdictScorecardResult = {
  window_days: 180,
  scorecard: {
    verdicts_total: 20,
    scored_count: 9,
    correct_count: 5,
    wrong_count: 3,
    flat_count: 1,
    not_directional_count: 6,
    pending_count: 4,
    excluded_count: 1,
    accuracy_pct: 62.5,
    avg_return_pct: 1.8,
    confidence_buckets: [
      { label: '低（0-59）', min: 0, max: 59, scored: 6, correct_count: 4, wrong_count: 2, flat_count: 0, accuracy_pct: 66.67, avg_return_pct: 2.1 },
      { label: '中（60-79）', min: 60, max: 79, scored: 2, correct_count: 1, wrong_count: 1, flat_count: 0, accuracy_pct: null, avg_return_pct: null },
      { label: '高（80-100）', min: 80, max: 100, scored: 1, correct_count: 0, wrong_count: 0, flat_count: 1, accuracy_pct: null, avg_return_pct: null },
    ],
    by_action: [
      { action: 'add', label: '加仓', total: 8, scored: 6, decided_count: 6, correct_count: 4, accuracy_pct: 66.67, avg_return_pct: 2.1 },
      { action: 'hold', label: '维持', total: 6, scored: 0, decided_count: 0, correct_count: 0, accuracy_pct: null, avg_return_pct: null },
    ],
    denominator_note: '准确率分母为 8 条已分出对错的方向性判断（另有 1 条恰好持平不计对错；共 20 条判断，其中 6 条为维持/观察不计方向，4 条还不到评估时点，1 条无法评估）',
    caveats: ['方向准确率只统计加仓/减仓/清仓', '收益按累计净值计算'],
  },
  outcomes: [
    {
      verdict_id: 'v1', run_id: 'r1', code: '110022', name: '易方达消费', action: 'add',
      confidence: 85, horizon_days: 20, entry_trade_date: '2026-07-01', entry_nav: 2.0,
      eval_trade_date: '2026-07-29', eval_nav: 2.1, return_pct: 5, correct: true,
    },
  ],
  skipped: [
    { verdict_id: 'v2', code: '005827', name: 'B', action: 'hold', kind: 'not_directional', reason: '维持没有方向' },
    { verdict_id: 'v3', code: '000961', name: 'C', action: 'add', kind: 'not_due', reason: '还不到评估时点' },
  ],
}

function renderPage() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter>
        <VerdictScorecardPage />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('VerdictScorecardPage', () => {
  // "62% 准确率" over eight judgements and over eighty are different claims.
  // The denominator has to be readable before the figure it qualifies.
  it('把分母说明放在准确率之前', async () => {
    vi.mocked(fetchVerdictScorecard).mockResolvedValue(result)
    renderPage()

    const note = await screen.findByText(/准确率分母为 8 条已分出对错的方向性判断/)
    const accuracy = screen.getByText('62.5%')
    expect(note.compareDocumentPosition(accuracy) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('样本不足的置信度档只给条数，不给比例', async () => {
    vi.mocked(fetchVerdictScorecard).mockResolvedValue(result)
    renderPage()

    expect(await screen.findByText('高（80-100）')).toBeInTheDocument()
    expect(screen.getAllByText('样本不足').length).toBe(2)
  })

  it('维持类判断显示「不计方向」而不是 0%', async () => {
    vi.mocked(fetchVerdictScorecard).mockResolvedValue(result)
    renderPage()

    expect(await screen.findByText('不计方向')).toBeInTheDocument()
    expect(screen.queryByText('0.0%')).not.toBeInTheDocument()
  })

  // A number that silently excluded a third of its input looks identical to one
  // that did not.
  it('把没进统计的判断按原因分组列出', async () => {
    vi.mocked(fetchVerdictScorecard).mockResolvedValue(result)
    renderPage()

    expect(await screen.findByText('维持/观察，没有方向')).toBeInTheDocument()
    expect(screen.getByText('还不到评估时点')).toBeInTheDocument()
  })

  it('始终带上口径说明', async () => {
    vi.mocked(fetchVerdictScorecard).mockResolvedValue(result)
    renderPage()

    expect(await screen.findByText('方向准确率只统计加仓/减仓/清仓')).toBeInTheDocument()
  })

  // Zero judgements is "not yet", not "0% accurate" — those are different
  // statements and only one of them is true here.
  it('窗口内没有判断时给引导而不是一屏 0', async () => {
    vi.mocked(fetchVerdictScorecard).mockResolvedValue({
      ...result,
      outcomes: [],
      skipped: [],
      scorecard: { ...result.scorecard, verdicts_total: 0, accuracy_pct: null },
    })
    renderPage()

    expect(await screen.findByText('这个窗口里还没有结构化判断')).toBeInTheDocument()
    expect(screen.queryByText('0.0%')).not.toBeInTheDocument()
  })

  it('取数失败时给可重试的错误态', async () => {
    vi.mocked(fetchVerdictScorecard).mockRejectedValue(new Error('boom'))
    renderPage()

    expect(await screen.findByText('未能取到判断记分卡')).toBeInTheDocument()
  })
})
