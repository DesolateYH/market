import { describe, expect, it } from 'vitest'
import { bookDayPnL, bookDayPnLBreakdown, holdingDayPnL } from './day-pnl'
import type { AssetQuote } from '../types'

// Real upstreams always stamp the change with a date (EastMoney PDATE,
// TuShare trade_date); a change with no stamp can't be claimed as today's.
const localToday = () => {
  const d = new Date()
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}
const quote = (code: string, pct: number): AssetQuote =>
  ({ code, name: code, pct_chg: pct, date: localToday() }) as AssetQuote

describe('holdingDayPnL', () => {
  it('moves the invested amount by the quote day change', () => {
    expect(holdingDayPnL(1000, quote('A', 2))).toBe(20)
    expect(holdingDayPnL(3000, quote('A', -1))).toBe(-30)
  })

  it('is null without a quote or without a day change', () => {
    expect(holdingDayPnL(1000, undefined)).toBeNull()
    expect(holdingDayPnL(1000, { code: 'A', name: 'A' } as AssetQuote)).toBeNull()
  })
})

describe('bookDayPnL', () => {
  it('sums the priced holdings and ignores the unpriced ones', () => {
    const quotes = new Map([
      ['A', quote('A', 2)],
      ['B', quote('B', -1)],
    ])
    expect(bookDayPnL([{ code: 'A', amount: 1000 }, { code: 'B', amount: 3000 }, { code: 'C', amount: 500 }], quotes)).toBe(-10)
  })

  it('is null when nothing in the book could be priced', () => {
    expect(bookDayPnL([{ code: 'A', amount: 1000 }], new Map())).toBeNull()
    expect(bookDayPnL([], new Map([['A', quote('A', 2)]]))).toBeNull()
  })
})

describe('bookDayPnLBreakdown', () => {
  it('reports the amount behind the sum, so a percentage divides by the same book', () => {
    const now = new Date('2026-07-28T09:30:00+08:00')
    const quotes = new Map<string, AssetQuote>([
      // A fund whose published NAV is still yesterday's: contributes nothing.
      ['110011', { code: '110011', name: 'F', pct_chg: 5, date: '2026-07-27' } as AssetQuote],
      ['AAPL', { code: 'AAPL', name: 'A', price: 110, close: 100 } as AssetQuote],
    ])
    const holdings = [
      { code: '110011', amount: 10000 },
      { code: 'AAPL', amount: 10000 },
      { code: 'NOQUOTE', amount: 5000 },
    ]
    const { pnl, pricedAmount, pricedCount } = bookDayPnLBreakdown(holdings, quotes, now)
    expect(pnl).toBeCloseTo(1000, 5)
    expect(pricedAmount).toBe(10000)
    expect(pricedCount).toBe(1)
  })

  it('is a null sum over an empty priced book', () => {
    const { pnl, pricedAmount, pricedCount } = bookDayPnLBreakdown([{ code: 'A', amount: 1000 }], new Map())
    expect(pnl).toBeNull()
    expect(pricedAmount).toBe(0)
    expect(pricedCount).toBe(0)
  })
})

describe('holdingDayPnL staleness', () => {
  it('does not report a fund NAV change from a previous session as today', () => {
    const stale = { code: '110011', name: 'F', pct_chg: 0.67, date: '2026-07-27' } as AssetQuote
    expect(holdingDayPnL(10000, stale, new Date('2026-07-28T09:30:00+08:00'))).toBeNull()
  })

  it('uses the intraday estimate when the fund publishes one', () => {
    const live = { code: '110011', name: 'F', pct_chg: 0.67, date: '2026-07-27', estimate_growth: '2' } as AssetQuote
    expect(holdingDayPnL(10000, live, new Date('2026-07-28T09:30:00+08:00'))).toBeCloseTo(200, 5)
  })

  it('skips the stale holdings when totalling a book', () => {
    const now = new Date('2026-07-28T09:30:00+08:00')
    const quotes = new Map<string, AssetQuote>([
      ['110011', { code: '110011', name: 'F', pct_chg: 5, date: '2026-07-27' } as AssetQuote],
      ['AAPL', { code: 'AAPL', name: 'A', price: 110, close: 100 } as AssetQuote],
    ])
    expect(bookDayPnL([{ code: '110011', amount: 10000 }, { code: 'AAPL', amount: 1000 }], quotes, now)).toBeCloseTo(100, 5)
  })
})
