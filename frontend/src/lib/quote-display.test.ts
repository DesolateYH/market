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
    expect(d).toEqual({ label: '贵州茅台', value: '¥1,680.00', changePct: 1.23, change: null })
  })
  it('US stock: uses price with $, computes change from price/close', () => {
    const d = toQuoteDisplay({ code: 'NVDA', name: 'NVIDIA', price: 120.5, close: 121, currency: 'USD' })
    expect(d.label).toBe('NVIDIA')
    expect(d.value).toBe('$120.50')
    expect(d.changePct).toBeCloseTo(-0.413, 2)
    expect(d.change).toBeCloseTo(-0.5, 6)
  })
  it('fund: prefers estimate_value + estimate_growth with ¥', () => {
    const d = toQuoteDisplay({ code: '005827', name: '易方达蓝筹', net_value: '2.5430', estimate_value: '2.5600', estimate_growth: '0.67' })
    expect(d).toEqual({ label: '易方达蓝筹', value: '¥2.56', changePct: 0.67, change: null })
  })
  it('falls back to code label and null fields when data is missing', () => {
    const d = toQuoteDisplay({ code: 'XYZ', name: '' })
    expect(d).toEqual({ label: 'XYZ', value: null, changePct: null, change: null })
  })

  it('derives no absolute change when price or close is missing or non-finite', () => {
    expect(toQuoteDisplay({ code: 'NVDA', name: 'x', price: 120.5 }).change).toBeNull()
    expect(toQuoteDisplay({ code: 'NVDA', name: 'x', price: NaN, close: 121 }).change).toBeNull()
  })

  it('treats a non-finite price as missing and falls back', () => {
    const d = toQuoteDisplay({ code: 'NVDA', name: 'NVIDIA', price: NaN, close: 121, currency: 'USD' })
    expect(d.value).toBe('$121.00')
  })

  it('never renders NaN or Infinity as a value', () => {
    const nan = toQuoteDisplay({ code: 'XYZ', name: '', price: NaN })
    expect(nan.value).toBeNull()
    const inf = toQuoteDisplay({ code: 'XYZ', name: '', price: Infinity })
    expect(inf.value).toBeNull()
  })

  it('ignores a non-finite pct_chg and a non-finite computed change', () => {
    const badPct = toQuoteDisplay({ code: '600519', name: '茅台', close: 1680, pct_chg: NaN })
    expect(badPct.changePct).toBeNull()
    const badClose = toQuoteDisplay({ code: 'NVDA', name: 'x', price: NaN, close: NaN })
    expect(badClose.changePct).toBeNull()
  })
})
