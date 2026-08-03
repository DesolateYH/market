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

export type BookDayPnL = {
  /** Sum over the priced holdings; null when none of them could be priced. */
  pnl: number | null
  /** Invested amount behind that sum. */
  pricedAmount: number
  /** How many holdings contributed. */
  pricedCount: number
}

/**
 * Estimated day P&L of a whole book, with the slice of the book it was measured
 * over. A caller turning the sum into a percentage has to divide by that slice:
 * "has a quote object" is not the same test as "contributed" — a fund whose NAV
 * is still yesterday's has one and contributes nothing — and dividing by the
 * whole book halves the reported move for a half-stale one.
 */
export function bookDayPnLBreakdown(
  holdings: { code: string; amount: number }[],
  quoteByCode: Map<string, AssetQuote>,
  now?: Date,
): BookDayPnL {
  let sum = 0
  let pricedAmount = 0
  let pricedCount = 0
  for (const h of holdings) {
    const pnl = holdingDayPnL(h.amount, quoteByCode.get(h.code), now)
    if (pnl == null) continue
    sum += pnl
    pricedAmount += h.amount
    pricedCount += 1
  }
  return { pnl: pricedCount > 0 ? sum : null, pricedAmount, pricedCount }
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
  return bookDayPnLBreakdown(holdings, quoteByCode, now).pnl
}
