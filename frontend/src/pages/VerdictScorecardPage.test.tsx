import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { VerdictScorecardPage } from './VerdictScorecardPage'
import { withMobileViewport } from '@/test/viewport'
import { fetchVerdictScorecard, type VerdictScorecardResult } from '@/lib/verdict-api'
import { fetchRebalanceScorecard } from '@/lib/rebalance-score-api'

vi.mock('@/lib/verdict-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/verdict-api')>('@/lib/verdict-api')
  return { ...actual, fetchVerdictScorecard: vi.fn() }
})

vi.mock('@/lib/rebalance-score-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/rebalance-score-api')>('@/lib/rebalance-score-api')
  return { ...actual, fetchRebalanceScorecard: vi.fn() }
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
    avg_excess_return_pct: -1.2,
    excess_compared_count: 3,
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
      market_return_pct: 8, excess_return_pct: -3,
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

  describe('在手机上', () => {
    // Three tables at 460/420/620 on a 390px screen. In each of them the column
    // the table exists for — 准确率, 平均收益, 结果 — was the one off the edge.
    it('三张表都换成列表行', async () => {
      vi.mocked(fetchVerdictScorecard).mockResolvedValue(result)
      await withMobileViewport(async () => {
        renderPage()
        await screen.findByText('按置信度拆分')
        expect(screen.queryByRole('table')).toBeNull()
        expect(screen.getByText('按判断类型拆分')).toBeInTheDocument()
        expect(screen.getByText('已结算的判断')).toBeInTheDocument()
      })
    })

    // The bucket split is the reason confidence is recorded at all, so its two
    // qualifying counts have to survive next to the accuracy they qualify.
    it('置信度行里保留准确率、样本数和对错数', async () => {
      vi.mocked(fetchVerdictScorecard).mockResolvedValue(result)
      await withMobileViewport(async () => {
        renderPage()
        const row = (await screen.findByText('低（0-59）')).closest('div.flex')!
        expect(row).toHaveTextContent('66.7%')
        expect(row).toHaveTextContent('已结算 6 · 对 4 / 错 2')
        expect(row).toHaveTextContent('+2.10%')
      })
    })

    // Below the sample floor the server withholds the ratio and keeps the count.
    it('样本不足的档位说「样本不足」而不是一个比例', async () => {
      vi.mocked(fetchVerdictScorecard).mockResolvedValue(result)
      await withMobileViewport(async () => {
        renderPage()
        const row = (await screen.findByText('中（60-79）')).closest('div.flex')!
        expect(row).toHaveTextContent('样本不足')
        expect(row).toHaveTextContent('已结算 2')
      })
    })

    // The window is the provenance of a verdict, and shortening it to MM-DD to
    // fit beside the code makes a 365-day window ambiguous across a year end.
    it('已结算的判断把评估区间单独放一行，日期不缩写', async () => {
      vi.mocked(fetchVerdictScorecard).mockResolvedValue(result)
      await withMobileViewport(async () => {
        renderPage()
        const row = await screen.findByRole('link', { name: /易方达消费/ })
        expect(row).toHaveAttribute('href', '/assets/110022')
        expect(row).toHaveTextContent('2026-07-01 → 2026-07-29')
        expect(row).toHaveTextContent('110022 · 加仓 · 置信 85')
        expect(row).toHaveTextContent('判对')
        expect(row).toHaveTextContent('+5.00%')
      })
    })

    // Six 3xl figures in stacked cards is the whole screen before the reader
    // reaches the split that the page is actually for.
    it('把开头三个数字收成行，分母说明仍在它们之前', async () => {
      vi.mocked(fetchVerdictScorecard).mockResolvedValue(result)
      await withMobileViewport(async () => {
        renderPage()
        const note = await screen.findByText(/准确率分母为 8 条/)
        const headline = screen.getByTestId('stat-方向判对的比例')
        expect(headline).toHaveTextContent('62.5%')
        expect(headline).toHaveTextContent('对 5 / 错 3 / 持平 1')
        // The note has to come first in the document, not just be present.
        expect(note.compareDocumentPosition(headline) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      })
    })
  })

  // Two scorecards answering two questions: "was the report's read on this
  // holding right" and "was the weight it told me to move to right". Blending
  // them into one accuracy would let a good half carry a bad one.
  /**
   * The hit rate cannot tell a good call from a good quarter: in a rising market
   * every 加仓 settles correct. The excess is the correction, and it belongs on
   * the headline beside the accuracy rather than buried in the caveats.
   */
  it('把同期大盘之外的部分放在准确率旁边', async () => {
    vi.mocked(fetchVerdictScorecard).mockResolvedValue(result)
    renderPage()
    expect(await screen.findByText('同期大盘之上')).toBeInTheDocument()
    expect(screen.getByText(/3 笔可比/)).toBeInTheDocument()
  })

  it('手机上也在，同一个位置', async () => {
    vi.mocked(fetchVerdictScorecard).mockResolvedValue(result)
    await withMobileViewport(async () => {
      renderPage()
      expect(await screen.findByText('同期大盘之上')).toBeInTheDocument()
    })
  })

  /**
   * A settled row that says +5% without saying the index did +8% is the
   * headline's problem one level down: the reader cannot tell a good call from a
   * good month on the row where they are actually looking.
   */
  it('每条结算行都带上同期大盘与超额', async () => {
    vi.mocked(fetchVerdictScorecard).mockResolvedValue(result)
    renderPage()
    const row = (await screen.findByText('易方达消费')).closest('tr')!
    expect(row).toHaveTextContent('大盘 8.00%')
    expect(row).toHaveTextContent('-3.00%')
  })

  it('手机上同一条信息挂在区间那一行', async () => {
    vi.mocked(fetchVerdictScorecard).mockResolvedValue(result)
    await withMobileViewport(async () => {
      renderPage()
      expect(await screen.findByText(/2026-07-01 → 2026-07-29 · 大盘 8.00% · 超额 -3.00%/)).toBeInTheDocument()
    })
  })

  describe('两张记分卡', () => {
    it('默认只加载分析判断那张，不去打调仓建议的接口', async () => {
      vi.mocked(fetchVerdictScorecard).mockResolvedValue(result)
      renderPage()

      await screen.findByText('方向准确率')
      expect(fetchRebalanceScorecard).not.toHaveBeenCalled()
    })

    it('切到调仓建议后按同一个窗口取数', async () => {
      vi.mocked(fetchVerdictScorecard).mockResolvedValue(result)
      vi.mocked(fetchRebalanceScorecard).mockResolvedValue({
        window_days: 180,
        horizon_days: 20,
        scorecard: {
          targets_total: 0, scored_count: 0, correct_count: 0, wrong_count: 0, flat_count: 0,
          not_directional_count: 0, pending_count: 0, excluded_count: 0,
          accuracy_pct: null, avg_return_pct: null, avg_excess_return_pct: null, excess_compared_count: 0,
          confidence_buckets: [],
          no_confidence_count: 0, by_direction: [], denominator_note: '', caveats: [],
        },
        outcomes: [],
        skipped: [],
      })
      renderPage()
      await screen.findByText('方向准确率')

      fireEvent.click(screen.getByRole('button', { name: '调仓建议' }))

      expect(await screen.findByText('这个窗口里还没有调仓建议')).toBeInTheDocument()
      expect(fetchRebalanceScorecard).toHaveBeenCalledWith(180)
    })
  })
})
