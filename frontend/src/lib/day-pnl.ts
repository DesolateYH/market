import type { AssetQuote } from '../types'
import { toQuoteDisplay } from './quote-display'

/**
 * Estimated day P&L of one holding: its invested amount moved by the quote's
 * day change. Null when the code has no quote or the quote carries no change.
 */
export function holdingDayPnL(amount: number, quote: AssetQuote | undefined): number | null {
  if (!quote) return null
  const pct = toQuoteDisplay(quote).changePct
  return pct == null ? null : (amount * pct) / 100
}

/**
 * Estimated day P&L of a whole book. Unpriced holdings are skipped; null when
 * none of them could be priced (as opposed to a real zero).
 */
export function bookDayPnL(
  holdings: { code: string; amount: number }[],
  quoteByCode: Map<string, AssetQuote>,
): number | null {
  let sum = 0
  let priced = false
  for (const h of holdings) {
    const pnl = holdingDayPnL(h.amount, quoteByCode.get(h.code))
    if (pnl == null) continue
    sum += pnl
    priced = true
  }
  return priced ? sum : null
}
