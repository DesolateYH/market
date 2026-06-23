import type { AssetQuote } from '@/types'

export type QuoteDisplay = {
  label: string
  value: string | null
  changePct: number | null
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

function currencySymbol(quote: AssetQuote): string {
  if (looksLikeAShare(quote.code)) return '¥'
  if (quote.currency === 'USD') return '$'
  if (quote.currency === 'HKD') return 'HK$'
  return ''
}

function deriveValue(quote: AssetQuote): string | null {
  const num =
    quote.price ??
    quote.close ??
    parseNum(quote.estimate_value) ??
    parseNum(quote.net_value)
  if (num == null) return null
  const formatted = num.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
  return `${currencySymbol(quote)}${formatted}`
}

function deriveChangePct(quote: AssetQuote): number | null {
  if (typeof quote.pct_chg === 'number') return quote.pct_chg
  const growth = parseNum(quote.estimate_growth)
  if (growth != null) return growth
  if (typeof quote.price === 'number' && typeof quote.close === 'number' && quote.close !== 0) {
    return ((quote.price - quote.close) / quote.close) * 100
  }
  return null
}

export function toQuoteDisplay(quote: AssetQuote): QuoteDisplay {
  const label = quote.name && quote.name.trim() ? quote.name : quote.code
  return { label, value: deriveValue(quote), changePct: deriveChangePct(quote) }
}
