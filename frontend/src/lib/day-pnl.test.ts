import { describe, expect, it } from 'vitest'
import { bookDayPnL, holdingDayPnL } from './day-pnl'
import type { AssetQuote } from '../types'

const quote = (code: string, pct: number): AssetQuote => ({ code, name: code, pct_chg: pct }) as AssetQuote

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
