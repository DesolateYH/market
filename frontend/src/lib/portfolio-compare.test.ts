import { describe, expect, it } from 'vitest'
import { compareRow, sharedCodes } from './portfolio-compare'
import type { AssetQuote } from '../types'

const quote = (code: string, price: number, close: number): AssetQuote =>
  ({ code, price, close }) as AssetQuote

const p = (over: Partial<Parameters<typeof compareRow>[0]> = {}) => ({
  id: 'p1',
  name: '核心',
  cash_amount: 0,
  risk_profile: 'balanced' as const,
  holdings: [{ code: 'A', amount: 6000 }, { code: 'B', amount: 4000 }],
  ...over,
})

describe('compareRow', () => {
  it('summarises what the list already knows: size, cash, concentration', () => {
    const row = compareRow(p({ cash_amount: 1000 }), new Map())
    expect(row.invested).toBe(10000)
    expect(row.totalAssets).toBe(11000)
    expect(row.holdingsCount).toBe(2)
    expect(row.cashPct).toBeCloseTo(9.09, 1)
    expect(row.topWeight).toBeCloseTo(60, 5)
    expect(row.dayPnL).toBeNull() // no quotes -> unknown, not zero
  })

  it('adds the day move once quotes are in', () => {
    const quotes = new Map([['A', quote('A', 110, 100)]]) // +10%
    const row = compareRow(p(), quotes)
    expect(row.dayPnL).toBeCloseTo(600, 5) // only A is priced
    expect(row.dayPct).toBeCloseTo(6, 5) // against the 10000 book
  })

  it('handles an empty portfolio without dividing by zero', () => {
    const row = compareRow(p({ holdings: [], cash_amount: 0 }), new Map())
    expect(row.invested).toBe(0)
    expect(row.cashPct).toBeNull()
    expect(row.topWeight).toBeNull()
    expect(row.dayPct).toBeNull()
  })
})

describe('sharedCodes', () => {
  it('finds the positions two portfolios have in common', () => {
    const a = p({ id: 'a', holdings: [{ code: 'A', amount: 1 }, { code: 'B', amount: 1 }] })
    const b = p({ id: 'b', holdings: [{ code: 'B', amount: 1 }, { code: 'C', amount: 1 }] })
    expect(sharedCodes([a, b])).toEqual(['B'])
  })

  it('is empty for a single portfolio or fully disjoint ones', () => {
    expect(sharedCodes([p()])).toEqual([])
    const a = p({ id: 'a', holdings: [{ code: 'A', amount: 1 }] })
    const b = p({ id: 'b', holdings: [{ code: 'Z', amount: 1 }] })
    expect(sharedCodes([a, b])).toEqual([])
  })
})
