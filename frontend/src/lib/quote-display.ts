import type { AssetQuote } from '@/types'

export type QuoteDisplay = {
  label: string
  value: string | null
  changePct: number | null
  /** Absolute day change (price - close); null when either side is missing. */
  change: number | null
}

/** A-share codes are 6-digit numeric (e.g. 600519, 000001). */
export function looksLikeAShare(code: string): boolean {
  return /^\d{6}$/.test(code)
}

function parseNum(value?: string): number | null {
  if (value == null || value === '') return null
  const n = Number(value)
  return Number.isFinite(n) ? n : null
}

/** Keep a numeric field only when it is finite; NaN/Infinity become null so the
 * `??` fallback chain skips them (?? only catches null/undefined, not NaN). */
function finiteOrNull(value?: number): number | null {
  return typeof value === 'number' && Number.isFinite(value) ? value : null
}

function currencySymbol(quote: AssetQuote): string {
  if (looksLikeAShare(quote.code)) return '¥'
  if (quote.currency === 'USD') return '$'
  if (quote.currency === 'HKD') return 'HK$'
  return ''
}

function deriveValue(quote: AssetQuote): string | null {
  const num =
    finiteOrNull(quote.price) ??
    finiteOrNull(quote.close) ??
    parseNum(quote.estimate_value) ??
    parseNum(quote.net_value)
  if (num == null) return null
  const formatted = num.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
  return `${currencySymbol(quote)}${formatted}`
}

function deriveChangePct(quote: AssetQuote): number | null {
  const pct = finiteOrNull(quote.pct_chg)
  if (pct != null) return pct
  const growth = parseNum(quote.estimate_growth)
  if (growth != null) return growth
  const price = finiteOrNull(quote.price)
  const close = finiteOrNull(quote.close)
  if (price != null && close != null && close !== 0) {
    return ((price - close) / close) * 100
  }
  return null
}

function deriveChange(quote: AssetQuote): number | null {
  const price = finiteOrNull(quote.price)
  const close = finiteOrNull(quote.close)
  if (price == null || close == null) return null
  return price - close
}

export function toQuoteDisplay(quote: AssetQuote): QuoteDisplay {
  const label = quote.name && quote.name.trim() ? quote.name : quote.code
  return { label, value: deriveValue(quote), changePct: deriveChangePct(quote), change: deriveChange(quote) }
}
