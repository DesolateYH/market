import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'

vi.mock('@/lib/industry-api', () => ({ getBacktestOverview: vi.fn() }))

import { BacktestOverviewCard } from './BacktestOverviewCard'
import { withMobileViewport } from '@/test/viewport'
import { getBacktestOverview } from '@/lib/industry-api'

const mocked = vi.mocked(getBacktestOverview)

function overview(partial: Record<string, unknown> = {}) {
  return {
    horizon_days: 30,
    runs_read: 8,
    runs_covered: 5,
    summary: {
      horizon_days: 30, picks_total: 20, evaluated_count: 12, pending_count: 5, excluded_count: 3,
      avg_return_pct: 2.4, median_return_pct: 1.8, rising_count: 8, rising_rate_pct: 66.67,
      denominator_note: '12 只已到评估时点 / 共 20 次推荐',
      metric_note: '上涨比例不是胜率',
    },
    by_industry: [
      {
        industry_key: 'semi', industry_label: '半导体', run_count: 3,
        summary: {
          horizon_days: 30, picks_total: 12, evaluated_count: 9, pending_count: 3, excluded_count: 0,
          avg_return_pct: 5.1, median_return_pct: 4.0, rising_count: 7, rising_rate_pct: 77.78,
          denominator_note: '', metric_note: '',
        },
      },
      {
        industry_key: 'medical', industry_label: '医药', run_count: 2,
        summary: {
          horizon_days: 30, picks_total: 8, evaluated_count: 3, pending_count: 2, excluded_count: 3,
          avg_return_pct: -1.2, median_return_pct: -1.0, rising_count: 1, rising_rate_pct: 33.33,
          denominator_note: '', metric_note: '',
        },
      },
    ],
    caveats: ['收益按累计净值计算', '汇总口径是「每次推荐算一次」'],
    ...partial,
  }
}

function renderCard() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <BacktestOverviewCard />
    </QueryClientProvider>,
  )
}

describe('BacktestOverviewCard', () => {
  beforeEach(() => mocked.mockReset())
  afterEach(() => cleanup())

  // Answering means a net value history per pick across every run read, so the
  // card must not do that on page load.
  it('fetches nothing until a horizon is chosen', async () => {
    renderCard()
    await waitFor(() => expect(screen.getByText(/选一个区间/)).toBeInTheDocument())
    expect(mocked).not.toHaveBeenCalled()

    mocked.mockResolvedValue(overview() as never)
    await userEvent.click(screen.getByRole('button', { name: '30 个交易日' }))
    await waitFor(() => expect(mocked).toHaveBeenCalledWith(30))
  })

  // The unit here is a recommendation, not a fund; both the coverage and the
  // denominator have to be on screen before any percentage.
  it('states its coverage and denominator alongside the numbers', async () => {
    mocked.mockResolvedValue(overview() as never)
    renderCard()
    await userEvent.click(screen.getByRole('button', { name: '30 个交易日' }))

    expect(await screen.findByText(/覆盖最近 5 轮推荐（读取 8 轮/)).toBeInTheDocument()
    expect(screen.getByText(/12 只已到评估时点 \/ 共 20 次推荐/)).toBeInTheDocument()
    expect(screen.getByText(/每次推荐算一次/)).toBeInTheDocument()
  })

  // Per-industry is the actionable part, and each row needs its own base: three
  // measured picks and nine look identical without one.
  it('shows each industry with its own evaluated count', async () => {
    mocked.mockResolvedValue(overview() as never)
    renderCard()
    await userEvent.click(screen.getByRole('button', { name: '30 个交易日' }))

    const semi = (await screen.findByRole('cell', { name: '半导体' })).closest('tr')!
    expect(semi.textContent).toContain('9/12')
    expect(semi.textContent).toContain('+5.10%')

    const medical = screen.getByRole('cell', { name: '医药' }).closest('tr')!
    expect(medical.textContent).toContain('3/8')
    expect(medical.textContent).toContain('-1.20%')
  })

  // An account with no completed runs must not be shown a 0% average.
  it('says there is nothing to aggregate rather than reporting zeros', async () => {
    mocked.mockResolvedValue(overview({ runs_covered: 0, by_industry: [] }) as never)
    renderCard()
    await userEvent.click(screen.getByRole('button', { name: '30 个交易日' }))
    expect(await screen.findByText(/没有可汇总的内容/)).toBeInTheDocument()
    expect(screen.queryByText(/上涨比例/)).toBeNull()
  })

  describe('在手机上', () => {
    // 平均收益 and 上涨比例 were the last two of five at minWidth={560}, and they
    // are the two the rollup exists to give.
    it('换成列表行，且每一行仍带着自己的分母', async () => {
      mocked.mockResolvedValue(overview() as never)
      await withMobileViewport(async () => {
        renderCard()
        await userEvent.click(screen.getByRole('button', { name: '30 个交易日' }))
        const row = (await screen.findByText('半导体')).closest('div.flex')!
        expect(screen.queryByRole('table')).toBeNull()
        expect(row).toHaveTextContent('+5.10%')
        expect(row).toHaveTextContent('上涨 77.78%')
        // An industry with three measured picks and one with nine look identical
        // without this.
        expect(row).toHaveTextContent('已评估 9/12 · 3 轮推荐')
      })
    })
  })
})
