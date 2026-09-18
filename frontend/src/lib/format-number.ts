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

/**
 * The reading an alert fired on, and the threshold it crossed.
 *
 * Both are `float64` on the wire and nothing on either side rounds them, so a
 * rule that watches a book's weighted move arrives as -12.345678901234567 and
 * printed all of it — beside the alert's own message, which states the same
 * figure to two places because the backend formats it with `%.2f`.
 *
 * Four decimal places rather than two: six of the seven metrics are
 * percentages, but the seventh is a price, and a fund's NAV is quoted to four
 * (`BacktestCard` prints its own NAVs the same way). Trailing zeros come off
 * because a threshold is typed by hand and is usually round — -10, not
 * -10.0000. No thousands grouping: these sit inline in a sentence, where a
 * comma reads as punctuation.
 */
export function formatMetricValue(value: number): string {
  if (!Number.isFinite(value)) return '—'
  return String(Number(value.toFixed(4)))
}
