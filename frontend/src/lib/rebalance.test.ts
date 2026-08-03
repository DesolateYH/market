import { describe, expect, it } from 'vitest'
import { alignTargets, equalWeights, rebalance } from './rebalance'

const holdings = [
  { code: 'A', amount: 6000 },
  { code: 'B', amount: 4000 },
]

describe('rebalance', () => {
  it('turns target weights into target amounts and per-holding deltas', () => {
    const { rows, totalTargetWeight } = rebalance(holdings, { A: 50, B: 50 })
    expect(totalTargetWeight).toBeCloseTo(100, 6)
    expect(rows).toEqual([
      { code: 'A', current: 6000, currentWeight: 60, targetWeight: 50, targetAmount: 5000, delta: -1000 },
      { code: 'B', current: 4000, currentWeight: 40, targetWeight: 50, targetAmount: 5000, delta: 1000 },
    ])
  })

  it('treats a missing or invalid target weight as zero', () => {
    const { rows, totalTargetWeight } = rebalance(holdings, { A: 100, B: Number.NaN })
    expect(totalTargetWeight).toBeCloseTo(100, 6)
    expect(rows[1].targetWeight).toBe(0)
    expect(rows[1].delta).toBe(-4000)
  })

  it('scales to the investable total when one is given', () => {
    // 10,000 invested + 2,000 cash deployed → each 50% leg becomes 6,000
    const { rows } = rebalance(holdings, { A: 50, B: 50 }, 12000)
    expect(rows[0].targetAmount).toBe(6000)
    expect(rows[0].delta).toBe(0)
    expect(rows[1].delta).toBe(2000)
  })

  it('reports zero weights instead of NaN when the book is empty of value', () => {
    const { rows } = rebalance([{ code: 'A', amount: 0 }], { A: 100 })
    expect(rows[0].currentWeight).toBe(0)
    expect(rows[0].targetAmount).toBe(0)
    expect(rows[0].delta).toBe(0)
  })

  it('returns no rows for an empty book', () => {
    expect(rebalance([], {}).rows).toEqual([])
  })
})

describe('alignTargets', () => {
  const book = [
    { code: 'A', amount: 2500 },
    { code: 'B', amount: 2500 },
    { code: 'C', amount: 2500 },
    { code: 'D', amount: 2500 },
  ]

  it('seeds a newly bought holding with its current weight instead of zero', () => {
    const saved = { A: '33.33', B: '33.33', C: '33.34' }
    const { targets, unset } = alignTargets(book, saved)
    expect(targets).toEqual({ A: '33.33', B: '33.33', C: '33.34', D: '25' })
    expect(unset).toEqual(['D'])
  })

  it('drops codes that are no longer held', () => {
    const saved = { A: '50', B: '30', Z: '20' }
    const { targets } = alignTargets([{ code: 'A', amount: 1 }, { code: 'B', amount: 1 }], saved)
    expect(targets).toEqual({ A: '50', B: '30' })
  })

  it('treats an empty plan as nothing planned yet, not as four new holdings', () => {
    const { targets, unset } = alignTargets(book, {})
    expect(targets).toEqual({ A: '25', B: '25', C: '25', D: '25' })
    expect(unset).toEqual([])
  })

  it('reports zero weights for a book with no value', () => {
    expect(alignTargets([{ code: 'A', amount: 0 }], {}).targets).toEqual({ A: '0' })
  })
})

describe('equalWeights', () => {
  it('splits 100% across the codes, absorbing rounding in the last leg', () => {
    const w = equalWeights(['A', 'B', 'C'])
    expect(w).toEqual({ A: 33.33, B: 33.33, C: 33.34 })
    expect(Object.values(w).reduce((s, v) => s + v, 0)).toBeCloseTo(100, 6)
  })

  it('handles a single code and an empty list', () => {
    expect(equalWeights(['A'])).toEqual({ A: 100 })
    expect(equalWeights([])).toEqual({})
  })
})
