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
})
