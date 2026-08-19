import { describe, expect, it } from 'vitest'
import { aggregatePositions } from './account-holdings'
import type { AssetQuote } from '../types'

const TODAY = (() => {
  const d = new Date()
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
})()

function books() {
  return [
    { id: 'p1', name: '核心组合', holdings: [{ code: '110022', name: '易方达消费', amount: 6000 }, { code: '005827', amount: 4000 }] },
    { id: 'p2', name: '卫星组合', holdings: [{ code: '110022', amount: 2000 }] },
  ]
}

describe('aggregatePositions', () => {
  // Five books meant "how much of X do I hold" had no answer: the asset page
  // answers one code at a time, the portfolio list one book at a time.
  it('sums a code across every book that holds it', () => {
    const got = aggregatePositions(books(), new Map())
    const consumer = got.find((p) => p.code === '110022')!
    expect(consumer.amount).toBe(8000)
    expect(consumer.books.map((b) => b.name)).toEqual(['核心组合', '卫星组合'])
  })

  it('orders by size and states each code\'s share of the account', () => {
    const got = aggregatePositions(books(), new Map())
    expect(got.map((p) => p.code)).toEqual(['110022', '005827'])
    // 8000 of 12000.
    expect(got[0].weightPct).toBeCloseTo(66.67, 1)
  })

  // A code straight off a screenshot often has no name, and an empty label is
  // worse than one taken from the other book.
  it('takes a name from whichever book has one', () => {
    const got = aggregatePositions(books(), new Map())
    expect(got.find((p) => p.code === '110022')!.name).toBe('易方达消费')
  })

  // Their money is still theirs, but a list titled "what I hold" that silently
  // included retired books would contradict the portfolios page.
  it('leaves archived books out', () => {
    const withArchived = [
      ...books(),
      { id: 'p3', name: '已结束', archived_at: '2026-05-01T00:00:00Z', holdings: [{ code: '159915', amount: 9999 }] },
    ]
    const got = aggregatePositions(withArchived, new Map())
    expect(got.find((p) => p.code === '159915')).toBeUndefined()
    // And the archived money is out of the denominator too.
    expect(got[0].weightPct).toBeCloseTo(66.67, 1)
  })

  it('computes the day move over the aggregate position', () => {
    const quotes = new Map<string, AssetQuote>([
      ['110022', { code: '110022', name: '易方达消费', pct_chg: 2, date: TODAY } as AssetQuote],
    ])
    const got = aggregatePositions(books(), quotes)
    // 8000 × 2%.
    expect(got.find((p) => p.code === '110022')!.dayPnL).toBeCloseTo(160, 5)
  })

  // A dash means "no usable quote", which is different from a flat day.
  it('leaves the day move null when nothing could be priced', () => {
    const got = aggregatePositions(books(), new Map())
    expect(got[0].dayPnL).toBeNull()
  })

  it('answers empty for an account with no books', () => {
    expect(aggregatePositions([], new Map())).toEqual([])
  })
})
