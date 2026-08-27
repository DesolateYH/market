import { afterEach, describe, expect, it } from 'vitest'
import { cleanup, render, screen, within } from '@testing-library/react'
import { HoldingsAnalysisPanel } from './HoldingsAnalysisPanel'
import type { AnalyzedHolding } from '@/types'

const fund = (over: Partial<AnalyzedHolding> = {}): AnalyzedHolding =>
  ({
    code: '110011',
    amount: 3000,
    allocation: 0.6,
    quote: { code: '110011', name: '易方达优质精选', net_value: '4.0735', pct_chg: 1.25 },
    ...over,
  }) as AnalyzedHolding

describe('HoldingsAnalysisPanel', () => {
  afterEach(cleanup)

  it('renders nothing at all for an empty analysis', () => {
    const { container } = render(<HoldingsAnalysisPanel holdings={[]} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('leads with the name, code, weight and amount', () => {
    render(<HoldingsAnalysisPanel holdings={[fund()]} />)
    expect(screen.getByText('持仓详情 (1)')).toBeInTheDocument()
    expect(screen.getByText('易方达优质精选')).toBeInTheDocument()
    expect(screen.getByText('110011')).toBeInTheDocument()
    expect(screen.getByText(/占比 60.0% · 金额 3,000/)).toBeInTheDocument()
    expect(screen.getByText(/\+1\.25%/)).toBeInTheDocument()
  })

  it('falls back to the code when the quote carries no name', () => {
    render(<HoldingsAnalysisPanel holdings={[fund({ quote: { code: 'AAPL', name: '' } as never })]} />)
    expect(screen.getAllByText('AAPL').length).toBeGreaterThan(0)
  })

  it('surfaces a quote error instead of rendering a blank row', () => {
    render(
      <HoldingsAnalysisPanel
        holdings={[fund({ quote: { code: 'BOGUS', name: '', error: '未找到标的' } as never })]}
      />,
    )
    expect(screen.getByText(/行情获取失败：未找到标的/)).toBeInTheDocument()
  })

  it('shows the four trailing-return periods', () => {
    render(
      <HoldingsAnalysisPanel
        holdings={[
          fund({
            quote: {
              code: '110011',
              name: 'F',
              performance: { return_1m: 4.11, return_3m: -16.17, return_6m: -23.12, return_1y: -21.68 },
            } as never,
          }),
        ]}
      />,
    )
    for (const label of ['近1月', '近3月', '近6月', '近1年']) {
      expect(screen.getByText(label)).toBeInTheDocument()
    }
    expect(screen.getByText('+4.11%')).toBeInTheDocument()
    expect(screen.getByText('-16.17%')).toBeInTheDocument()
  })

  // Four across on a 390px screen is ~70px a tile, and a tile holds 「近1月」
  // above something like -12.34% — the figure wrapped onto the label. Class
  // strings rather than geometry: jsdom applies no stylesheet.
  it('折成两列再展开成四列，而不是把数字挤到标签上', () => {
    render(
      <HoldingsAnalysisPanel
        holdings={[
          fund({
            quote: {
              code: '110011', name: 'F',
              performance: { return_1m: 4.11, return_3m: -16.17, return_6m: -23.12, return_1y: -21.68 },
            } as never,
          }),
        ]}
      />,
    )
    const grid = screen.getByText('近1月').closest('.grid')!
    expect(grid.className).toContain('grid-cols-2')
    expect(grid.className).toContain('sm:grid-cols-4')
  })

  it('renders the fund profile facts that are present, and skips the rest', () => {
    render(
      <HoldingsAnalysisPanel
        holdings={[
          fund({
            quote: {
              code: '110011',
              name: 'F',
              profile: {
                manager: '张坤',
                manager_star: 4,
                manager_tenure: '13年又306天',
                rank_in_category: 7,
                category_total: 7,
              },
            } as never,
          }),
        ]}
      />,
    )
    expect(screen.getByText(/张坤 ★★★★ · 13年又306天/)).toBeInTheDocument()
    expect(screen.getByText('7 / 7')).toBeInTheDocument()
    // Nothing was said about scale or allocation, so those rows stay out.
    expect(screen.queryByText('最新规模')).toBeNull()
    expect(screen.queryByText('资产配置')).toBeNull()
  })

  it('draws the net-value sparkline and its period change', () => {
    render(
      <HoldingsAnalysisPanel
        holdings={[
          fund({
            quote: {
              code: '110011',
              name: 'F',
              profile: {
                net_value_trend: [
                  { date: '2026-07-01', net_value: 4 },
                  { date: '2026-07-15', net_value: 4.2 },
                  { date: '2026-07-28', net_value: 5 },
                ],
              },
            } as never,
          }),
        ]}
      />,
    )
    expect(screen.getByText(/净值走势（2026-07-01 → 2026-07-28）/)).toBeInTheDocument()
    expect(screen.getByText('+25.00%')).toBeInTheDocument() // 4 → 5
    const chart = screen.getByRole('img', { name: '净值走势图' })
    // 红涨绿跌: a rising curve uses the up token.
    expect(chart.querySelector('polyline')?.getAttribute('stroke')).toBe('hsl(var(--up))')
  })

  it('does not draw a sparkline from a single point', () => {
    render(
      <HoldingsAnalysisPanel
        holdings={[
          fund({
            quote: {
              code: '110011',
              name: 'F',
              profile: { net_value_trend: [{ date: '2026-07-28', net_value: 4 }] },
            } as never,
          }),
        ]}
      />,
    )
    expect(screen.queryByRole('img', { name: '净值走势图' })).toBeNull()
  })

  it('keeps each holding in its own block', () => {
    render(
      <HoldingsAnalysisPanel
        holdings={[fund(), fund({ code: 'AAPL', amount: 2000, allocation: 0.4, quote: { code: 'AAPL', name: 'Apple' } as never })]}
      />,
    )
    expect(screen.getByText('持仓详情 (2)')).toBeInTheDocument()
    const apple = screen.getByText('Apple').closest<HTMLElement>('div.rounded-lg')!
    expect(within(apple).getByText(/占比 40.0% · 金额 2,000/)).toBeInTheDocument()
    expect(within(apple).queryByText('易方达优质精选')).toBeNull()
  })
})
