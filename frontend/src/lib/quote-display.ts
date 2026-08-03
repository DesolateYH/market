import type { AssetQuote } from '@/types'

export type QuoteDisplay = {
  label: string
  value: string | null
  changePct: number | null
  /** Absolute day change (price - close); null when either side is missing. */
  change: number | null
  /** The day this quote belongs to (YYYY-MM-DD), so a fund's NAV published
   * yesterday is not read as a live price. Absent when the feed sent no stamp. */
  asOf?: string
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
  const asOf = normalizeStamp(quote.date) ?? normalizeStamp(quote.trade_date)
  return {
    label,
    value: deriveValue(quote),
    changePct: deriveChangePct(quote),
    change: deriveChange(quote),
    asOf: asOf ?? undefined,
  }
}

/** Local YYYY-MM-DD, to compare against a quote's own date stamp. */
function localDay(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

/** Normalises "2026-07-27" and TuShare's "20260727" to the former. */
function normalizeStamp(stamp?: string): string | null {
  const s = (stamp ?? '').trim()
  if (/^\d{4}-\d{2}-\d{2}$/.test(s)) return s
  if (/^\d{8}$/.test(s)) return `${s.slice(0, 4)}-${s.slice(4, 6)}-${s.slice(6, 8)}`
  return null
}

/**
 * Day change to use for "今日盈亏" — as opposed to deriveChangePct, which is
 * "the latest published change" whenever it happened.
 *
 * A fund's pct_chg is the change of the NAV published for `date`, which on any
 * morning (or weekend, or holiday) is the PREVIOUS session. Reporting it as
 * today's P&L shows the user yesterday's move as if it were happening now, so
 * it only counts when the stamp really is today. An intraday estimate
 * (estimate_growth) and a live price against the previous close always are.
 */
export function todayChangePct(quote: AssetQuote, now: Date = new Date()): number | null {
  const growth = parseNum(quote.estimate_growth)
  if (growth != null) return growth

  const price = finiteOrNull(quote.price)
  const close = finiteOrNull(quote.close)
  if (price != null && close != null && close !== 0) {
    return ((price - close) / close) * 100
  }

  const pct = finiteOrNull(quote.pct_chg)
  if (pct == null) return null
  const stamp = normalizeStamp(quote.date) ?? normalizeStamp(quote.trade_date)
  return stamp != null && stamp === localDay(now) ? pct : null
}

/**
 * The published change todayChangePct refuses, spelled out with its own date —
 * so a UI that stops showing a stale NAV move as "today" can still offer it as
 * a tooltip instead of dropping the information entirely.
 */
export function staleChangeNote(quote: AssetQuote, now: Date = new Date()): string | null {
  if (todayChangePct(quote, now) != null) return null
  const pct = finiteOrNull(quote.pct_chg)
  if (pct == null) return null
  const stamp = normalizeStamp(quote.date) ?? normalizeStamp(quote.trade_date)
  if (stamp == null) return null
  return `最新净值 ${stamp} ${pct > 0 ? '+' : ''}${pct.toFixed(2)}%`
}
