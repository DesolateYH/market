import { describe, expect, it } from 'vitest'
import { dayMovers } from './movers'
import type { AssetQuote } from '../types'

const TODAY = (() => {
  const d = new Date()
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
})()


const quote = (code: string, pct: number): AssetQuote =>
  ({ code, name: code, pct_chg: pct, date: TODAY }) as AssetQuote

const quotes = new Map([
  ['A', quote('A', 3)],
  ['B', quote('B', -2)],
  ['C', quote('C', 1)],
  ['D', quote('D', -5)],
])

describe('dayMovers', () => {
  it('ranks priced holdings by day change, best and worst first', () => {
    const { gainers, losers } = dayMovers(
      [
        { code: 'A', amount: 1000 },
        { code: 'B', amount: 2000 },
        { code: 'C', amount: 500 },
        { code: 'D', amount: 100 },
      ],
      quotes,
      2,
    )
    expect(gainers.map((m) => m.code)).toEqual(['A', 'C'])
    expect(losers.map((m) => m.code)).toEqual(['D', 'B'])
    expect(gainers[0]).toEqual({ code: 'A', amount: 1000, pct: 3, pnl: 30 })
  })

  it('aggregates the same code held in several portfolios', () => {
    const { gainers } = dayMovers([{ code: 'A', amount: 1000 }, { code: 'A', amount: 500 }], quotes, 3)
    expect(gainers).toHaveLength(1)
    expect(gainers[0]).toEqual({ code: 'A', amount: 1500, pct: 3, pnl: 45 })
  })

  it('leaves out unpriced holdings and flat movers', () => {
    const { gainers, losers } = dayMovers(
      [{ code: 'A', amount: 1000 }, { code: 'UNPRICED', amount: 1000 }, { code: 'FLAT', amount: 1000 }],
      new Map([...quotes, ['FLAT', quote('FLAT', 0)]]),
      5,
    )
    expect(gainers.map((m) => m.code)).toEqual(['A'])
    expect(losers).toEqual([])
  })

  it('is empty when nothing could be priced', () => {
    expect(dayMovers([{ code: 'X', amount: 1 }], new Map(), 3)).toEqual({ gainers: [], losers: [] })
  })
})
