import { describe, expect, it } from 'vitest'
import { looksLikeAShare, staleChangeNote, todayChangePct, toQuoteDisplay } from './quote-display'
import type { AssetQuote } from '../types'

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

  it('carries the as-of stamp so a stale NAV is not read as live', () => {
    expect(toQuoteDisplay({ code: '110011', name: 'F', net_value: '2.5430', date: '2026-07-27' }).asOf).toBe('2026-07-27')
    expect(toQuoteDisplay({ code: '600519', name: '茅台', close: 1680, trade_date: '20260727' }).asOf).toBe('2026-07-27')
    expect(toQuoteDisplay({ code: 'NVDA', name: 'NVIDIA', price: 120.5 }).asOf).toBeUndefined()
  })

  it('ignores a non-finite pct_chg and a non-finite computed change', () => {
    const badPct = toQuoteDisplay({ code: '600519', name: '茅台', close: 1680, pct_chg: NaN })
    expect(badPct.changePct).toBeNull()
    const badClose = toQuoteDisplay({ code: 'NVDA', name: 'x', price: NaN, close: NaN })
    expect(badClose.changePct).toBeNull()
  })
})

describe('todayChangePct', () => {
  const today = new Date('2026-07-28T12:00:00+08:00')

  it('uses the intraday estimate for a fund, which is by definition today', () => {
    const q = { code: '110011', name: 'F', pct_chg: 0.67, date: '2026-07-27', estimate_growth: '-1.2' } as AssetQuote
    expect(todayChangePct(q, today)).toBeCloseTo(-1.2, 5)
  })

  it('refuses a fund NAV change stamped with an earlier day', () => {
    // 0.67% belongs to 07-27; showing it as "今日" on 07-28 is just wrong.
    const q = { code: '110011', name: 'F', pct_chg: 0.67, date: '2026-07-27' } as AssetQuote
    expect(todayChangePct(q, today)).toBeNull()
  })

  it('accepts a NAV change stamped today', () => {
    const q = { code: '110011', name: 'F', pct_chg: 0.67, date: '2026-07-28' } as AssetQuote
    expect(todayChangePct(q, today)).toBeCloseTo(0.67, 5)
  })

  it('derives it from a live price against the previous close', () => {
    const q = { code: 'AAPL', name: 'A', price: 110, close: 100 } as AssetQuote
    expect(todayChangePct(q, today)).toBeCloseTo(10, 5)
  })

  it('handles the TuShare trade_date format', () => {
    const stale = { code: '600519.SS', name: 'M', pct_chg: 2, trade_date: '20260727' } as AssetQuote
    expect(todayChangePct(stale, today)).toBeNull()
    const fresh = { code: '600519.SS', name: 'M', pct_chg: 2, trade_date: '20260728' } as AssetQuote
    expect(todayChangePct(fresh, today)).toBeCloseTo(2, 5)
  })

  it('is null when there is nothing to go on', () => {
    expect(todayChangePct({ code: 'X', name: 'X' } as AssetQuote, today)).toBeNull()
  })
})

describe('staleChangeNote', () => {
  const today = new Date('2026-07-28T12:00:00+08:00')

  it('describes the NAV change todayChangePct dropped', () => {
    const q = { code: '161725', name: '白酒', pct_chg: 1.82, date: '2026-07-27' } as AssetQuote
    expect(staleChangeNote(q, today)).toBe('最新净值 2026-07-27 +1.82%')
  })

  it('keeps the sign of a fall and normalises TuShare stamps', () => {
    const q = { code: '600519.SS', name: '茅台', pct_chg: -2.5, trade_date: '20260727' } as AssetQuote
    expect(staleChangeNote(q, today)).toBe('最新净值 2026-07-27 -2.50%')
  })

  it('is null when the change really is today, so there is nothing to explain', () => {
    const q = { code: '161725', name: '白酒', pct_chg: 1.82, date: '2026-07-28' } as AssetQuote
    expect(staleChangeNote(q, today)).toBeNull()
  })

  it('is null without a published change or without a stamp', () => {
    expect(staleChangeNote({ code: 'X', name: 'X' } as AssetQuote, today)).toBeNull()
    expect(staleChangeNote({ code: 'X', name: 'X', pct_chg: 1.1 } as AssetQuote, today)).toBeNull()
  })
})
