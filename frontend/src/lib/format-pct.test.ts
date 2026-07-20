import { describe, expect, it } from 'vitest'
import { fmtPct } from './format-pct'

describe('fmtPct', () => {
  it('formats a finite number to 2 decimals with %', () => {
    expect(fmtPct(12.3)).toBe('12.30%')
    expect(fmtPct(-4)).toBe('-4.00%')
    expect(fmtPct(0)).toBe('0.00%')
  })
  it('returns an em dash for undefined', () => {
    expect(fmtPct(undefined)).toBe('—')
  })
  it('returns an em dash for null (backend may send null)', () => {
    expect(fmtPct(null)).toBe('—')
  })
  it('returns an em dash for NaN and Infinity', () => {
    expect(fmtPct(NaN)).toBe('—')
    expect(fmtPct(Infinity)).toBe('—')
  })
})
