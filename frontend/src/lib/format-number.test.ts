import { describe, expect, it } from 'vitest'
import { formatAmount, formatMoney } from './format-number'

describe('formatAmount', () => {
  it('groups thousands the same way regardless of the browser locale', () => {
    // Bare toLocaleString() follows the browser: a German user would see
    // 1.000 next to an en-US 1,000 formatted three lines away.
    expect(formatAmount(1000)).toBe('1,000')
    expect(formatAmount(1234567.89)).toBe('1,234,568')
  })

  it('keeps the requested precision', () => {
    expect(formatAmount(1234.5, 2)).toBe('1,234.50')
    expect(formatAmount(0.5, 1)).toBe('0.5')
  })

  it('renders a dash for a number that is not one', () => {
    expect(formatAmount(NaN)).toBe('—')
    expect(formatAmount(Infinity)).toBe('—')
  })

  it('keeps zero and negatives readable', () => {
    expect(formatAmount(0)).toBe('0')
    expect(formatAmount(-2500)).toBe('-2,500')
  })
})

describe('formatMoney', () => {
  it('prefixes the yuan sign', () => {
    expect(formatMoney(1000)).toBe('¥1,000')
  })

  it('does not prefix a dash', () => {
    expect(formatMoney(NaN)).toBe('—')
  })
})
