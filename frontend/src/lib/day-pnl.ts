import type { AssetQuote } from '../types'
import { todayChangePct } from './quote-display'

/**
 * Estimated day P&L of one holding: its invested amount moved by TODAY's
 * change. Null when the code has no quote, or when all the quote carries is a
 * change from an earlier session (see todayChangePct) — a fund's published NAV
 * move is yesterday's until the next one lands.
 */
export function holdingDayPnL(amount: number, quote: AssetQuote | undefined, now?: Date): number | null {
  if (!quote) return null
  const pct = todayChangePct(quote, now)
  return pct == null ? null : (amount * pct) / 100
}

/**
 * Estimated day P&L of a whole book. Unpriced holdings are skipped; null when
 * none of them could be priced (as opposed to a real zero).
 */
export function bookDayPnL(
  holdings: { code: string; amount: number }[],
  quoteByCode: Map<string, AssetQuote>,
  now?: Date,
): number | null {
  let sum = 0
  let priced = false
  for (const h of holdings) {
    const pnl = holdingDayPnL(h.amount, quoteByCode.get(h.code), now)
    if (pnl == null) continue
    sum += pnl
    priced = true
  }
  return priced ? sum : null
}
