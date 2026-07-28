import { describe, expect, it } from 'vitest'

import { parseHoldingDrafts } from './holdings'

describe('parseHoldingDrafts', () => {
  it('normalizes codes and parses positive amounts', () => {
    const result = parseHoldingDrafts([
      { code: ' aapl ', amount: '1200.50' },
      { code: '', amount: '' },
    ])

    expect(result.error).toBeUndefined()
    expect(result.holdings).toEqual([{ code: 'AAPL', amount: 1200.5 }])
  })

  it('rejects non-positive amounts', () => {
    const result = parseHoldingDrafts([{ code: '005827', amount: '0' }])

    expect(result.error).toContain('金额')
    expect(result.holdings).toEqual([])
  })

  it('rejects the same code entered twice', () => {
    // The backend rejects duplicates too, but only after the analysis request
    // has been built and sent — and it answers in English.
    const { holdings, error } = parseHoldingDrafts([
      { code: '600519', amount: '1000' },
      { code: 'aapl', amount: '500' },
      { code: '600519', amount: '300' },
    ])
    expect(error).toMatch(/600519/)
    expect(error).toMatch(/重复/)
    expect(holdings).toEqual([])
  })

  it('compares codes case-insensitively, like the rest of the app', () => {
    const { error } = parseHoldingDrafts([
      { code: 'aapl', amount: '1' },
      { code: 'AAPL', amount: '2' },
    ])
    expect(error).toMatch(/重复/)
  })
})
