import { describe, expect, it } from 'vitest'
import { formatAmount, formatMetricValue, formatMoney } from './format-number'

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

describe('formatMetricValue', () => {
  // The value an alert fired on is a float64 that nothing rounds: a weighted
  // average of a book's holdings arrives with every digit a double can carry.
  it('bounds the width of a division that did not come out even', () => {
    expect(formatMetricValue(-12.345678901234567)).toBe('-12.3457')
    expect(formatMetricValue(1 / 3)).toBe('0.3333')
  })

  // Four, not two: the seventh metric is a price, and a fund's NAV is quoted to
  // four places — the same precision BacktestCard prints its own NAVs at.
  it('keeps a NAV whole', () => {
    expect(formatMetricValue(1.2345)).toBe('1.2345')
  })

  // A threshold is typed by hand and is usually round. -10.0000 is noise.
  it('does not pad a round number with zeros', () => {
    expect(formatMetricValue(-10)).toBe('-10')
    expect(formatMetricValue(0)).toBe('0')
    expect(formatMetricValue(25.5)).toBe('25.5')
  })

  it('renders a dash for a number that is not one', () => {
    expect(formatMetricValue(NaN)).toBe('—')
    expect(formatMetricValue(Infinity)).toBe('—')
    expect(formatMetricValue(-Infinity)).toBe('—')
  })
})
