import { describe, expect, it } from 'vitest'
import { looksLikeAShare, toQuoteDisplay } from './quote-display'

describe('looksLikeAShare', () => {
  it('matches 6-digit numeric codes', () => {
    expect(looksLikeAShare('600519')).toBe(true)
    expect(looksLikeAShare('000001')).toBe(true)
  })
  it('rejects tickers and non-6-digit strings', () => {
    expect(looksLikeAShare('NVDA')).toBe(false)
    expect(looksLikeAShare('00700')).toBe(false)
  })
})

describe('toQuoteDisplay', () => {
  it('A-share: uses close + pct_chg with ¥', () => {
    const d = toQuoteDisplay({ code: '600519', name: '贵州茅台', close: 1680, pct_chg: 1.23 })
    expect(d).toEqual({ label: '贵州茅台', value: '¥1,680.00', changePct: 1.23 })
  })
  it('US stock: uses price with $, computes change from price/close', () => {
    const d = toQuoteDisplay({ code: 'NVDA', name: 'NVIDIA', price: 120.5, close: 121, currency: 'USD' })
    expect(d.label).toBe('NVIDIA')
    expect(d.value).toBe('$120.50')
    expect(d.changePct).toBeCloseTo(-0.413, 2)
  })
  it('fund: prefers estimate_value + estimate_growth with ¥', () => {
    const d = toQuoteDisplay({ code: '005827', name: '易方达蓝筹', net_value: '2.5430', estimate_value: '2.5600', estimate_growth: '0.67' })
    expect(d).toEqual({ label: '易方达蓝筹', value: '¥2.56', changePct: 0.67 })
  })
  it('falls back to code label and null fields when data is missing', () => {
    const d = toQuoteDisplay({ code: 'XYZ', name: '' })
    expect(d).toEqual({ label: 'XYZ', value: null, changePct: null })
  })
})
