import { describe, expect, it, afterEach } from 'vitest'
import { render, screen, cleanup, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { HoldingList, type Holding } from './HoldingList'
import type { AssetQuote } from '@/types'

afterEach(cleanup)

function renderList(props: Parameters<typeof HoldingList>[0]) {
  return render(
    <MemoryRouter>
      <HoldingList {...props} />
    </MemoryRouter>,
  )
}

/**
 * A quote whose change really is today's, so `holdingDayPnL` returns a number.
 * An intraday estimate always counts as today — see todayChangePct.
 */
function quote(code: string, changePct: number): AssetQuote {
  return { code, name: code, estimate_growth: String(changePct) }
}

/** The inert 总额 row — the shell div both of its halves sit in. */
function totalsRow(): HTMLElement {
  return screen.getByText('总额').closest('div.flex') as HTMLElement
}

const withCost: Holding[] = [
  { code: '110011', name: '易方达中小盘', amount: 30000, cost_amount: 20000, holding_gain: 10000 },
  { code: '510300', name: '沪深300ETF', amount: 70000, cost_amount: 80000, holding_gain: -10000 },
]

describe('HoldingList', () => {
  it('gives a row the name, the code and its weight, and the amount', () => {
    renderList({ holdings: withCost })
    const row = screen.getByRole('link', { name: /沪深300ETF/ })
    expect(within(row).getByText(/510300/)).toHaveTextContent('510300 · 70.0%')
    expect(within(row).getByText('70,000')).toBeInTheDocument()
  })

  // On a phone the first eight rows are the whole list as far as the eye is
  // concerned, so they have to be the eight biggest — not whoever was typed first.
  it('puts the largest position first whatever order it arrived in', () => {
    renderList({ holdings: withCost })
    const names = screen.getAllByRole('link').map((a) => a.textContent ?? '')
    expect(names[0]).toContain('沪深300ETF')
    expect(names[1]).toContain('易方达中小盘')
  })

  it('sends the row to the code的标的详情页, where the fields it dropped live', () => {
    renderList({ holdings: withCost })
    expect(screen.getByRole('link', { name: /易方达中小盘/ })).toHaveAttribute('href', '/assets/110011')
  })

  // A code with no name still has to be identifiable.
  it('falls back to the code when a holding has no name', () => {
    renderList({ holdings: [{ code: 'AAPL', amount: 500 }] })
    expect(screen.getByRole('link', { name: /AAPL/ })).toBeInTheDocument()
  })

  describe('the one changing column', () => {
    it('offers both figures and starts on 今日 when both exist', () => {
      const quotes = new Map([['110011', quote('110011', 2)], ['510300', quote('510300', -1)]])
      renderList({ holdings: withCost, quoteByCode: quotes })
      expect(screen.getByRole('button', { name: '今日' })).toHaveAttribute('aria-pressed', 'true')
      expect(screen.getByRole('button', { name: '持有收益' })).toHaveAttribute('aria-pressed', 'false')
      // 30000 * 2% = +600 on the fund.
      expect(within(screen.getByRole('link', { name: /易方达/ })).getByText('+600')).toBeInTheDocument()
    })

    it('switches every row to 持有收益 when asked', async () => {
      const user = userEvent.setup()
      const quotes = new Map([['110011', quote('110011', 2)]])
      renderList({ holdings: withCost, quoteByCode: quotes })
      await user.click(screen.getByRole('button', { name: '持有收益' }))
      const row = screen.getByRole('link', { name: /易方达/ })
      expect(within(row).getByText('+10,000')).toBeInTheDocument()
      expect(within(row).getByText('+50.0%')).toBeInTheDocument()
    })

    // Nothing to choose between when only one figure is knowable, and a toggle
    // with one option is a control that does nothing.
    it('hides the toggle when the book has costs but no quotes', () => {
      renderList({ holdings: withCost })
      expect(screen.queryByRole('button', { name: '今日' })).toBeNull()
      expect(screen.queryByRole('button', { name: '持有收益' })).toBeNull()
      expect(within(screen.getByRole('link', { name: /易方达/ })).getByText('+10,000')).toBeInTheDocument()
    })

    // A quote object is not a day move: a fund's published NAV change is
    // yesterday's until the next one lands, and a confident 0 reads as "flat".
    it('shows a dash rather than a zero for a holding with no day move', async () => {
      const user = userEvent.setup()
      const quotes = new Map([['110011', quote('110011', 2)]])
      renderList({ holdings: withCost, quoteByCode: quotes })
      // 510300 has no quote at all, so its 今日 cell is unknowable.
      const row = screen.getByRole('link', { name: /沪深300ETF/ })
      expect(within(row).getByText('—')).toBeInTheDocument()
      await user.click(screen.getByRole('button', { name: '持有收益' }))
      expect(within(screen.getByRole('link', { name: /沪深300ETF/ })).getByText('-10,000')).toBeInTheDocument()
    })
  })

  describe('the总额 row', () => {
    it('adds up the book and blends the return against only the costed part', () => {
      const mixed: Holding[] = [
        ...withCost,
        { code: 'NEW', name: '没记成本的', amount: 10000, holding_gain: 5000 },
      ]
      renderList({ holdings: mixed })
      const totals = totalsRow()
      expect(within(totals).getByText('110,000')).toBeInTheDocument()
      // 5,000 of that gain has no cost behind it, so the blend is 0/100,000 —
      // while the money总额 still counts all three positions.
      expect(within(totals).getByText('+5,000')).toBeInTheDocument()
      expect(within(totals).getByText('0.0%')).toBeInTheDocument()
    })

    it('is not a link — a total is not somewhere to go', () => {
      renderList({ holdings: withCost })
      expect(screen.queryByRole('link', { name: /总额/ })).toBeNull()
    })
  })

  describe('filtering', () => {
    const many: Holding[] = Array.from({ length: 9 }, (_, i) => ({
      code: `00000${i}`,
      name: `基金${i}`,
      amount: 1000 * (i + 1),
    }))

    it('offers a filter once the list is long enough to need one', () => {
      renderList({ holdings: many })
      expect(screen.getByLabelText('筛选持仓')).toBeInTheDocument()
    })

    it('stays out of the way below eight positions', () => {
      renderList({ holdings: withCost })
      expect(screen.queryByLabelText('筛选持仓')).toBeNull()
    })

    // The filter narrows what is listed; it does not redefine the book.
    it('keeps the总额 describing the whole book while the list is narrowed', async () => {
      const user = userEvent.setup()
      renderList({ holdings: many })
      await user.type(screen.getByLabelText('筛选持仓'), '基金8')
      expect(screen.getAllByRole('link')).toHaveLength(1)
      expect(within(totalsRow()).getByText('45,000')).toBeInTheDocument()
    })

    it('says so when nothing matches', async () => {
      const user = userEvent.setup()
      renderList({ holdings: many })
      await user.type(screen.getByLabelText('筛选持仓'), 'zzz')
      expect(screen.getByText('没有匹配的持仓。')).toBeInTheDocument()
    })
  })

  it('carries the cash and the concentration the table footer used to', () => {
    renderList({ holdings: withCost, cash: 25000 })
    expect(screen.getByText(/集中度 最大持仓 510300 70\.0%/)).toBeInTheDocument()
    expect(screen.getByText(/含现金总资产 ¥125,000/)).toBeInTheDocument()
    expect(screen.getByText(/现金占比 20\.0%/)).toBeInTheDocument()
  })

  // One position is trivially 100% of itself.
  it('says nothing about concentration for a single holding', () => {
    renderList({ holdings: [{ code: 'ONLY', name: '独', amount: 1000 }] })
    expect(screen.queryByText(/集中度/)).toBeNull()
  })
})
