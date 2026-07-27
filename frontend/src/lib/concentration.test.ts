import { describe, expect, it } from 'vitest'
import { concentration } from './concentration'

describe('concentration', () => {
  it('reports the largest holding, the top-three weight and the effective count', () => {
    const c = concentration([
      { code: 'A', amount: 5000 },
      { code: 'B', amount: 3000 },
      { code: 'C', amount: 1000 },
      { code: 'D', amount: 1000 },
    ])!
    expect(c.top).toEqual({ code: 'A', weight: 50 })
    expect(c.topThreeWeight).toBeCloseTo(90, 6)
    // HHI = 0.25 + 0.09 + 0.01 + 0.01 = 0.36 → 1/0.36 ≈ 2.78
    expect(c.effectiveCount).toBeCloseTo(2.778, 3)
  })

  it('labels a single dominant holding as high concentration', () => {
    const c = concentration([
      { code: 'A', amount: 6000 },
      { code: 'B', amount: 4000 },
    ])!
    expect(c.level).toBe('high')
  })

  it('labels a moderately tilted book as medium', () => {
    const c = concentration([
      { code: 'A', amount: 3500 },
      { code: 'B', amount: 2500 },
      { code: 'C', amount: 2000 },
      { code: 'D', amount: 2000 },
    ])!
    expect(c.level).toBe('medium')
  })

  it('labels an evenly spread book as low', () => {
    const c = concentration(
      ['A', 'B', 'C', 'D', 'E', 'F'].map((code) => ({ code, amount: 1000 })),
    )!
    expect(c.level).toBe('low')
    expect(c.effectiveCount).toBeCloseTo(6, 6)
  })

  it('ignores non-positive and non-finite amounts', () => {
    const c = concentration([
      { code: 'A', amount: 1000 },
      { code: 'B', amount: 0 },
      { code: 'C', amount: -500 },
      { code: 'D', amount: Number.NaN },
      { code: 'E', amount: 1000 },
    ])!
    expect(c.top).toEqual({ code: 'A', weight: 50 })
    expect(c.topThreeWeight).toBeCloseTo(100, 6)
    expect(c.effectiveCount).toBeCloseTo(2, 6)
  })

  it('returns null when there is nothing to weigh', () => {
    expect(concentration([])).toBeNull()
    expect(concentration([{ code: 'A', amount: 0 }])).toBeNull()
  })
})
