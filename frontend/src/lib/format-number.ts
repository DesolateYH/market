/**
 * Money and quantity formatting, pinned to one locale.
 *
 * Bare `n.toLocaleString()` follows the browser, so a German or French user
 * would see 1.000 / 1 000 next to a 1,000 produced by the calls that do pass
 * 'en-US' — and the app mixed both, sometimes on the same screen. Comma
 * grouping also matches how CN brokerage apps print amounts.
 */
const LOCALE = 'en-US'

export function formatAmount(value: number, digits = 0): string {
  if (!Number.isFinite(value)) return '—'
  return value.toLocaleString(LOCALE, { minimumFractionDigits: digits, maximumFractionDigits: digits })
}

/** formatAmount with the yuan sign; a non-number stays a bare dash. */
export function formatMoney(value: number, digits = 0): string {
  if (!Number.isFinite(value)) return '—'
  return `¥${formatAmount(value, digits)}`
}
