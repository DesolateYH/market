import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { BacktestCard } from './BacktestCard'
import { withMobileViewport } from '@/test/viewport'
import { getRunBacktest, type RecommendationBacktest } from '@/lib/industry-api'

vi.mock('@/lib/industry-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/industry-api')>('@/lib/industry-api')
  return { ...actual, getRunBacktest: vi.fn() }
})

const result: RecommendationBacktest = {
  run_id: 'ir1',
  industry_key: 'baijiu',
  industry_label: '食品饮料/白酒',
  run_created_at: '2026-06-01T00:00:00Z',
  horizon_days: 30,
  summary: {
    horizon_days: 30,
    picks_total: 4,
    evaluated_count: 2,
    pending_count: 1,
    excluded_count: 1,
    avg_return_pct: 4.2,
    median_return_pct: 3.1,
    rising_count: 1,
    rising_rate_pct: 50,
    denominator_note: '2 只已到评估时点（共 4 只推荐；1 只还不到评估时点，1 只无法评估）',
    metric_note: '只报上涨比例，不称胜率：没有可比的行业基准。',
  },
  outcomes: [
    {
      code: '161725', name: '白酒A', horizon_days: 30,
      entry_trade_date: '2026-06-01', entry_nav: 2.0,
      eval_trade_date: '2026-07-14', eval_nav: 2.1,
      return_pct: 5, computed_at: '2026-08-04T00:00:00Z',
    },
    {
      code: '110011', name: '白酒B', horizon_days: 30,
      entry_trade_date: '2026-06-01', entry_nav: 1.5,
      eval_trade_date: '2026-07-14', eval_nav: 1.44,
      return_pct: -4, computed_at: '2026-08-04T00:00:00Z',
    },
  ],
  skipped: [
    { code: '005827', name: '新基C', kind: 'not_due', reason: '还不到评估时点（推荐至今 12 个交易日，需要 30 个）' },
    { code: '519674', name: '老基D', kind: 'no_entry_nav', reason: '这一轮推荐没有记录生成时间，无法定位入场 bar' },
  ],
  caveats: ['净值按累计净值口径，已含分红。'],
}

function renderCard() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      {/* The phone rows link each pick to its asset page. */}
      <MemoryRouter><BacktestCard runId="ir1" /></MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('BacktestCard', () => {
  afterEach(() => {
    cleanup()
    vi.mocked(getRunBacktest).mockReset()
  })

  // Fetching a NAV history per pick on every page view would make the numbers feel
  // like page furniture. Nothing is requested until a horizon is chosen.
  it('requests nothing until a horizon is picked', () => {
    renderCard()
    expect(getRunBacktest).not.toHaveBeenCalled()
    expect(screen.getByText(/不是自然日/)).toBeTruthy()
  })

  it('fetches the chosen horizon and marks it pressed', async () => {
    vi.mocked(getRunBacktest).mockResolvedValue(result)
    renderCard()
    const button = screen.getByRole('button', { name: '30 个交易日' })
    expect(button.getAttribute('aria-pressed')).toBe('false')
    fireEvent.click(button)
    expect(getRunBacktest).toHaveBeenCalledWith('ir1', 30)
    expect(await screen.findByText(result.summary.denominator_note)).toBeTruthy()
    expect(screen.getByRole('button', { name: '30 个交易日' }).getAttribute('aria-pressed')).toBe('true')
  })

  it('shows every evaluated pick with both ends of the window', async () => {
    vi.mocked(getRunBacktest).mockResolvedValue(result)
    renderCard()
    fireEvent.click(screen.getByRole('button', { name: '30 个交易日' }))
    await screen.findByText(result.summary.denominator_note)
    expect(screen.getByText('+5.00%')).toBeTruthy()
    expect(screen.getByText('-4.00%')).toBeTruthy()
    expect(screen.getByText('2.0000')).toBeTruthy()
    expect(screen.getByText('50%（1/2）')).toBeTruthy()
  })

  // Naming them matters: "2 只未纳入" with no names invites the reader to assume
  // they were the losers.
  it('names the picks it left out, with the reason', async () => {
    vi.mocked(getRunBacktest).mockResolvedValue(result)
    renderCard()
    fireEvent.click(screen.getByRole('button', { name: '30 个交易日' }))
    expect(await screen.findByText(/新基C（005827）· 还不到评估时点/)).toBeTruthy()
    expect(screen.getByText(/老基D（519674）· 没有记录生成时间/)).toBeTruthy()
  })

  // The metric is 上涨比例, not 胜率, because there is no baseline to beat. The
  // wording is part of the feature, so it is asserted.
  it('carries the metric caveat through instead of calling it a win rate', async () => {
    vi.mocked(getRunBacktest).mockResolvedValue(result)
    renderCard()
    fireEvent.click(screen.getByRole('button', { name: '30 个交易日' }))
    expect(await screen.findByText(result.summary.metric_note)).toBeTruthy()
    expect(screen.queryByText(/胜率(?!)/)).toBeNull()
    expect(screen.getByText('上涨比例')).toBeTruthy()
  })

  it('says so plainly when nothing has aged into the window yet', async () => {
    vi.mocked(getRunBacktest).mockResolvedValue({
      ...result,
      summary: {
        ...result.summary,
        evaluated_count: 0,
        avg_return_pct: null,
        median_return_pct: null,
        rising_count: 0,
        rising_rate_pct: null,
        denominator_note: '0 只已到评估时点（共 4 只推荐；4 只还不到评估时点）',
      },
      outcomes: [],
    })
    renderCard()
    fireEvent.click(screen.getByRole('button', { name: '30 个交易日' }))
    expect(await screen.findByText('这批推荐还没有一只到评估时点，所以没有可报的数字。')).toBeTruthy()
    // And no fabricated 0% average in place of the missing figure.
    expect(screen.queryByText('平均收益')).toBeNull()
  })

  describe('在手机上', () => {
    // 收益 — the whole answer — was the sixth column of six at minWidth={640}.
    it('换成列表行，收益在右边，两端净值和日期在名字下面', async () => {
      vi.mocked(getRunBacktest).mockResolvedValue(result)
      await withMobileViewport(async () => {
        renderCard()
        fireEvent.click(screen.getByRole('button', { name: '30 个交易日' }))
        const row = await screen.findByRole('link', { name: /白酒A/ })
        expect(screen.queryByRole('table')).toBeNull()
        expect(row).toHaveAttribute('href', '/assets/161725')
        expect(row).toHaveTextContent('+5.00%')
        // The working stays: a return without the window it was measured over is
        // a claim, not a measurement.
        expect(row).toHaveTextContent('161725 · 2026-06-01 2.0000 → 2026-07-14 2.1000')
      })
    })
  })
})
