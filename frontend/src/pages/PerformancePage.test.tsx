import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Routes, Route } from 'react-router-dom'
import { PerformancePage } from './PerformancePage'
import { withMobileViewport } from '@/test/viewport'

vi.mock('@/lib/performance-api', async (importOriginal) => ({
  ...(await importOriginal() as object),
  getPerformance: vi.fn(),
  listBenchmarks: vi.fn(),
  recordSnapshot: vi.fn(),
}))
import { getPerformance, listBenchmarks, recordSnapshot } from '@/lib/performance-api'

function renderAt(path: string) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[path]}>
        <Routes><Route path="/portfolios/:id/performance" element={<PerformancePage />} /></Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

const twoPoints = [
  { t: '2026-01-01T00:00:00Z', value: 1000, cumulative_return_pct: 0, drawdown_pct: 0 },
  { t: '2026-02-01T00:00:00Z', value: 1100, cumulative_return_pct: 10, drawdown_pct: 0 },
]

describe('PerformancePage', () => {
  beforeEach(() => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: [], cumulative_return_pct: 0, max_drawdown_pct: 0, start_value: 0, end_value: 0, count: 0,
    } as never)
    vi.mocked(listBenchmarks).mockResolvedValue([
      { code: 'sh000300', name: '沪深300' },
      { code: 'sh000001', name: '上证指数' },
    ])
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('reads the range from the URL so links and reloads keep it', async () => {
    renderAt('/portfolios/p1/performance?range=30d')
    await waitFor(() => expect(getPerformance).toHaveBeenCalledWith('p1', '30d', ''))
  })

  it('falls back to all for an unknown range value', async () => {
    renderAt('/portfolios/p1/performance?range=bogus')
    await waitFor(() => expect(getPerformance).toHaveBeenCalledWith('p1', 'all', ''))
  })

  it('shows the start and end nominal value when there is history', async () => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: twoPoints,
      cumulative_return_pct: 10, max_drawdown_pct: 0, start_value: 1000, end_value: 1100, count: 2,
    } as never)
    renderAt('/portfolios/p1/performance')
    await waitFor(() => expect(screen.getByText('累计收益')).toBeInTheDocument())
    expect(screen.getByText(/持仓市值 ¥1,000 → ¥1,100/)).toBeInTheDocument()
  })

  it('switches range when a range button is clicked', async () => {
    const user = userEvent.setup()
    renderAt('/portfolios/p1/performance')
    await waitFor(() => expect(getPerformance).toHaveBeenCalledWith('p1', 'all', ''))
    await user.click(screen.getByRole('button', { name: '7天' }))
    await waitFor(() => expect(getPerformance).toHaveBeenCalledWith('p1', '7d', ''))
  })

  // The segmented control used to signal the active range with a colour alone,
  // so it read as four ordinary buttons.
  it('announces which range is selected', async () => {
    renderAt('/portfolios/p1/performance?range=30d')
    await waitFor(() => expect(getPerformance).toHaveBeenCalled())
    expect(screen.getByRole('button', { name: '30天' })).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByRole('button', { name: '7天' })).toHaveAttribute('aria-pressed', 'false')
  })

  it('reads the benchmark from the URL and keeps it when the range changes', async () => {
    const user = userEvent.setup()
    renderAt('/portfolios/p1/performance?benchmark=sh000300')
    await waitFor(() => expect(getPerformance).toHaveBeenCalledWith('p1', 'all', 'sh000300'))
    await user.click(screen.getByRole('button', { name: '7天' }))
    await waitFor(() => expect(getPerformance).toHaveBeenCalledWith('p1', '7d', 'sh000300'))
  })

  it('requests the benchmark the user picks', async () => {
    const user = userEvent.setup()
    renderAt('/portfolios/p1/performance')
    await waitFor(() => expect(listBenchmarks).toHaveBeenCalled())
    await user.selectOptions(await screen.findByLabelText('对比基准'), 'sh000001')
    await waitFor(() => expect(getPerformance).toHaveBeenCalledWith('p1', 'all', 'sh000001'))
  })

  it('shows the excess return against the benchmark', async () => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: twoPoints,
      cumulative_return_pct: 10, max_drawdown_pct: 0, start_value: 1000, end_value: 1100, count: 2,
      benchmark: {
        code: 'sh000300', name: '沪深300', cumulative_return_pct: 4, excess_return_pct: 6,
        points: [{ t: '2026-01-01T00:00:00Z', return_pct: 0 }, { t: '2026-02-01T00:00:00Z', return_pct: 4 }],
      },
    } as never)
    renderAt('/portfolios/p1/performance?benchmark=sh000300')
    expect(await screen.findByText('超额收益 (对比沪深300)')).toBeInTheDocument()
    expect(screen.getByText('+6.00%')).toBeInTheDocument()
    expect(screen.getByText(/沪深300 同期 \+4\.00%/)).toBeInTheDocument()
  })

  it('explains a daily curve', async () => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: twoPoints,
      cumulative_return_pct: 10, max_drawdown_pct: 0, start_value: 1000, end_value: 1100, count: 2,
      source: 'daily',
    } as never)
    renderAt('/portfolios/p1/performance')
    expect(await screen.findByText(/每个交易日记录一次/)).toBeInTheDocument()
  })

  it('explains an analysis-driven curve so an empty chart makes sense', async () => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: twoPoints,
      cumulative_return_pct: 10, max_drawdown_pct: 0, start_value: 1000, end_value: 1100, count: 2,
      source: 'analysis',
    } as never)
    renderAt('/portfolios/p1/performance')
    expect(await screen.findByText(/每次已完成的分析/)).toBeInTheDocument()
  })

  it('lists each month newest first so the recent months are on top', async () => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: twoPoints,
      cumulative_return_pct: 10, max_drawdown_pct: 0, start_value: 1000, end_value: 1100, count: 2,
      monthly_returns: [
        { month: '2026-01', return_pct: 0 },
        { month: '2026-02', return_pct: -3.5 },
        { month: '2026-03', return_pct: 13.9 },
      ],
    } as never)
    renderAt('/portfolios/p1/performance')
    expect(await screen.findByText('月度收益率')).toBeInTheDocument()
    const months = screen.getAllByRole('cell').filter((c) => /^2026年\d+月$/.test(c.textContent ?? ''))
    expect(months.map((c) => c.textContent)).toEqual(['2026年3月', '2026年2月', '2026年1月'])
    expect(screen.getByText('-3.50%')).toBeInTheDocument()
    expect(screen.getByText('+13.90%')).toBeInTheDocument()
  })

  it('hides the monthly table when there is only one month', async () => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: twoPoints,
      cumulative_return_pct: 10, max_drawdown_pct: 0, start_value: 1000, end_value: 1100, count: 2,
      monthly_returns: [{ month: '2026-03', return_pct: 10 }],
    } as never)
    renderAt('/portfolios/p1/performance')
    await waitFor(() => expect(screen.getByText('累计收益')).toBeInTheDocument())
    expect(screen.queryByText('月度收益率')).not.toBeInTheDocument()
  })

  it('says why the comparison is missing instead of drawing a flat line', async () => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: twoPoints,
      cumulative_return_pct: 10, max_drawdown_pct: 0, start_value: 1000, end_value: 1100, count: 2,
      benchmark_error: '指数行情获取失败，暂时无法对比',
    } as never)
    renderAt('/portfolios/p1/performance?benchmark=sh000300')
    expect(await screen.findByText('指数行情获取失败，暂时无法对比')).toBeInTheDocument()
    expect(screen.queryByText(/超额收益/)).not.toBeInTheDocument()
  })

  it('records today\'s value on demand and refreshes the curve', async () => {
    const user = userEvent.setup()
    vi.mocked(recordSnapshot).mockResolvedValue({ trade_date: '2026-03-04', total_value: 12345 })
    renderAt('/portfolios/p1/performance')
    await waitFor(() => expect(getPerformance).toHaveBeenCalled())
    await user.click(screen.getByRole('button', { name: '记录今日市值' }))
    await waitFor(() => expect(recordSnapshot).toHaveBeenCalledWith('p1'))
  })

  it('tells an empty curve to wait for the daily point, not to run more analyses', async () => {
    renderAt('/portfolios/p1/performance')
    expect(await screen.findByText(/每个交易日会自动记录一次/)).toBeInTheDocument()
  })

  it('spells out what the drawdown and the observation count mean', async () => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: twoPoints,
      cumulative_return_pct: 10, max_drawdown_pct: 18.42, start_value: 1000, end_value: 1100, count: 2,
    } as never)
    renderAt('/portfolios/p1/performance')
    expect(await screen.findByText(/从区间内最高点回落的最大幅度/)).toBeInTheDocument()
    expect(screen.getByText(/用于画曲线的市值记录天数/)).toBeInTheDocument()
  })

  it('spells out how the excess return is computed', async () => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: twoPoints,
      cumulative_return_pct: 10, max_drawdown_pct: 0, start_value: 1000, end_value: 1100, count: 2,
      benchmark: {
        code: 'sh000300', name: '沪深300', cumulative_return_pct: 4, excess_return_pct: 6,
        points: [{ t: '2026-01-01T00:00:00Z', return_pct: 0 }, { t: '2026-02-01T00:00:00Z', return_pct: 4 }],
      },
    } as never)
    renderAt('/portfolios/p1/performance?benchmark=sh000300')
    expect(await screen.findByText(/本组合收益率减去基准同期收益率/)).toBeInTheDocument()
  })

  it('warns up front that a split is read as a price drop', async () => {
    renderAt('/portfolios/p1/performance')
    expect(await screen.findByText(/份额拆分\/除权会被记为价格下跌/)).toBeInTheDocument()
  })

  it('flags a one-day cliff as a possible share split', async () => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: [
        { t: '2026-01-01T00:00:00Z', value: 1000, cumulative_return_pct: 0, drawdown_pct: 0 },
        { t: '2026-01-02T00:00:00Z', value: 1010, cumulative_return_pct: 1, drawdown_pct: 0 },
        { t: '2026-01-03T00:00:00Z', value: 505, cumulative_return_pct: -49.5, drawdown_pct: -50 },
      ],
      cumulative_return_pct: -49.5, max_drawdown_pct: 50, start_value: 1000, end_value: 505, count: 3,
    } as never)
    renderAt('/portfolios/p1/performance')
    expect(await screen.findByText(/单日下跌 50\.50%/)).toBeInTheDocument()
  })

  it('stays quiet on ordinary volatility', async () => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: [
        { t: '2026-01-01T00:00:00Z', value: 1000, cumulative_return_pct: 0, drawdown_pct: 0 },
        { t: '2026-01-02T00:00:00Z', value: 920, cumulative_return_pct: -8, drawdown_pct: -8 },
      ],
      cumulative_return_pct: -8, max_drawdown_pct: 8, start_value: 1000, end_value: 920, count: 2,
    } as never)
    renderAt('/portfolios/p1/performance')
    await waitFor(() => expect(screen.getByText('累计收益')).toBeInTheDocument())
    expect(screen.queryByText(/单日下跌/)).not.toBeInTheDocument()
  })
})

describe('PerformancePage 年化', () => {
  beforeEach(() => {
    vi.mocked(listBenchmarks).mockResolvedValue([])
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // "+8% 累计" says nothing until the reader knows over how long, and the yearly
  // rate is what makes it comparable to anything else they hold.
  it('给出年化收益与年化波动', async () => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: twoPoints, cumulative_return_pct: 10, max_drawdown_pct: 4,
      start_value: 1000, end_value: 1100, count: 2, source: 'daily',
      annualized_return_pct: 12.5, annualized_volatility_pct: 16.2,
    } as never)
    renderAt('/portfolios/p1/performance')

    expect(await screen.findByText('年化收益')).toBeInTheDocument()
    expect(screen.getByText('+12.50%')).toBeInTheDocument()
    expect(screen.getByText('年化波动')).toBeInTheDocument()
    expect(screen.getByText(/16.20%/)).toBeInTheDocument()
  })

  // 常挂在页面上的那句「拆分会被记为下跌」谁都学会跳过。这条是带日期、带标的的，
  // 而且就贴在它所削弱的那个数旁边。
  it('把疑似份额折算的那一天点出来', async () => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: twoPoints, cumulative_return_pct: -50, max_drawdown_pct: 50,
      start_value: 10000, end_value: 10000, count: 2, source: 'daily',
      suspect_splits: [{
        date: '2026-03-03', code: '110022', name: '易方达消费', ratio: 2,
        note: '2026-03-03 这天 易方达消费（110022）的份额变成了原来的 2 倍，而金额几乎没动——这是份额拆分的样子。',
      }],
    } as never)
    renderAt('/portfolios/p1/performance')

    expect(await screen.findByText('下面的收益率可能不准')).toBeInTheDocument()
    expect(screen.getByText(/2026-03-03 这天 易方达消费/)).toBeInTheDocument()
  })

  // 没有可疑区间时不要挂一个空横幅——一个永远在的警告等于没有警告。
  it('没有可疑区间就不出这条横幅', async () => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: twoPoints, cumulative_return_pct: 2, max_drawdown_pct: 0,
      start_value: 1000, end_value: 1020, count: 2, source: 'daily',
    } as never)
    renderAt('/portfolios/p1/performance')

    expect(await screen.findByText('累计收益')).toBeInTheDocument()
    expect(screen.queryByText('下面的收益率可能不准')).toBeNull()
  })

  // A withheld figure explains itself. A blank card would read as an outage, and
  // a 0 would read as a portfolio that never moves.
  it('算不出来时给出服务端的原因，而不是 0', async () => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: twoPoints, cumulative_return_pct: 2, max_drawdown_pct: 0,
      start_value: 1000, end_value: 1020, count: 2, source: 'daily',
      annualized_return_note: '区间只有 3 天，年化会把几天的波动放大成一整年的收益，暂不给出',
      volatility_note: '只有 2 个观测区间，标准差描述的是样本而不是这个组合，暂不给出',
    } as never)
    renderAt('/portfolios/p1/performance')

    expect(await screen.findByText(/区间只有 3 天/)).toBeInTheDocument()
    expect(screen.getByText(/只有 2 个观测区间/)).toBeInTheDocument()
    expect(screen.queryByText('+0.00%')).toBeNull()
  })
})

describe('PerformancePage 观测点不足', () => {
  beforeEach(() => {
    vi.mocked(listBenchmarks).mockResolvedValue([])
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // One observation is a starting point, not a return. Printing +0.00% and a 0%
  // drawdown claims a flat book that never drew down, off a single data point.
  it('只有一个观测点时不显示 0% 收益', async () => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: [{ t: '2026-01-01T00:00:00Z', value: 1000, cumulative_return_pct: 0, drawdown_pct: 0 }],
      cumulative_return_pct: 0, max_drawdown_pct: 0, start_value: 1000, end_value: 1000,
      count: 1, source: 'daily',
    } as never)
    renderAt('/portfolios/p1/performance')

    expect(await screen.findByText(/只有 1 个观测点/)).toBeInTheDocument()
    expect(screen.queryByTestId('stat-累计收益')).toBeNull()
    expect(screen.queryByText('+0.00%')).toBeNull()
  })

  // Two is enough for the curve to have moved, and everything renders as before.
  it('两个观测点起照常显示', async () => {
    vi.mocked(getPerformance).mockResolvedValue({
      points: twoPoints, cumulative_return_pct: 10, max_drawdown_pct: 4,
      start_value: 1000, end_value: 1100, count: 2, source: 'daily',
    } as never)
    renderAt('/portfolios/p1/performance')

    expect(await screen.findByText('+10.00%')).toBeInTheDocument()
  })

  describe('在手机上', () => {
    const sixFigures = {
      points: twoPoints, cumulative_return_pct: 10, max_drawdown_pct: 4,
      start_value: 1000, end_value: 1100, count: 2, source: 'daily',
      annualized_return_pct: 12.5, annualized_volatility_pct: 8.25,
    }

    // Six Cards is 660px of box for six numbers — the whole screen, twice,
    // before the reader reaches the curve they came for.
    it('把六张统计卡收成行，数字和说明都不丢', async () => {
      vi.mocked(getPerformance).mockResolvedValue(sixFigures as never)
      await withMobileViewport(async () => {
        renderAt('/portfolios/p1/performance')
        const cumulative = await screen.findByTestId('stat-累计收益')
        expect(cumulative.className).toContain('border-t')
        expect(cumulative).toHaveTextContent('+10.00%')
        // The caveats are why the bare number misleads, so they survive the shrink.
        expect(screen.getByTestId('stat-最大回撤')).toHaveTextContent('最难受的时候亏了多少')
        expect(screen.getByTestId('stat-年化波动')).toHaveTextContent('8.25%')
      })
    })

    // A withheld figure has a sentence-long reason and the value slot is one
    // right-aligned line, so the dash goes in the slot and the reason directly
    // under it — where it is still the first thing read after the dash.
    it('服务端不给年化时，行里是破折号，理由在下一行', async () => {
      vi.mocked(getPerformance).mockResolvedValue({
        ...sixFigures,
        annualized_return_pct: null,
        annualized_return_note: '观测窗口不足 30 天，年化会把一周的波动放大成一整年',
      } as never)
      await withMobileViewport(async () => {
        renderAt('/portfolios/p1/performance')
        const row = await screen.findByTestId('stat-年化收益')
        expect(row).toHaveTextContent('—')
        expect(row).toHaveTextContent('观测窗口不足 30 天')
      })
    })

    // recharts' Legend is a centred row under the plot costing ~24px of the
    // little height a phone chart has; the same key fits beside the title.
    it('用标题旁的一行图例换掉 recharts 的图例', async () => {
      vi.mocked(getPerformance).mockResolvedValue({
        ...sixFigures,
        benchmark: { code: 'sh000300', name: '沪深300', cumulative_return_pct: 5, excess_return_pct: 5, points: [] },
      } as never)
      await withMobileViewport(async () => {
        const { container } = renderAt('/portfolios/p1/performance')
        await screen.findByText('累计收益率 (%)')
        expect(container.querySelector('.recharts-legend-wrapper')).toBeNull()
        // 沪深300 appears in the 超额收益 label and in the key; the key is the
        // one sitting next to the chart's title.
        const key = screen.getByText('累计收益率 (%)').parentElement!
        expect(key).toHaveTextContent('本组合')
        expect(key).toHaveTextContent('沪深300')
      })
    })

    // Two columns fit a phone, but 320px of table inside ~310px of card content
    // is a sideways swipe for nothing.
    it('月度收益率也换成列表行', async () => {
      vi.mocked(getPerformance).mockResolvedValue({
        ...sixFigures,
        monthly_returns: [
          { month: '2026-01', return_pct: 3.2 },
          { month: '2026-02', return_pct: -1.1 },
        ],
      } as never)
      await withMobileViewport(async () => {
        renderAt('/portfolios/p1/performance')
        await screen.findByText('月度收益率')
        expect(screen.queryByRole('table')).toBeNull()
        expect(screen.getByText('2026年2月')).toBeInTheDocument()
        expect(screen.getByText('-1.10%')).toBeInTheDocument()
      })
    })

    // A Card's 24px each side plus the shell's 16px leaves a 390px screen ~300px
    // of plot; full-bleed gives back a fortnight of resolution on a 90-day series.
    it('让图表通栏，不再塞在卡片的内边距里', async () => {
      vi.mocked(getPerformance).mockResolvedValue(sixFigures as never)
      await withMobileViewport(async () => {
        renderAt('/portfolios/p1/performance')
        const title = await screen.findByText('持仓市值曲线')
        expect(title.closest('section')?.className).toContain('-mx-4')
      })
    })
  })
})
