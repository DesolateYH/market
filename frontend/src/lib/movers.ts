import type { AssetQuote } from '../types'
import { toQuoteDisplay } from './quote-display'
import { holdingDayPnL } from './day-pnl'

export type Mover = {
  code: string
  /** Combined invested amount across every portfolio holding this code. */
  amount: number
  pct: number
  pnl: number
}

/**
 * The day's biggest winners and losers across a set of holdings. Codes held in
 * several portfolios are combined; unpriced and flat holdings are left out
 * (a 0% move is not a mover, and listing it would push out a real one).
 */
export function dayMovers(
  holdings: { code: string; amount: number }[],
  quoteByCode: Map<string, AssetQuote>,
  limit: number,
): { gainers: Mover[]; losers: Mover[] } {
  const byCode = new Map<string, number>()
  for (const h of holdings) {
    byCode.set(h.code, (byCode.get(h.code) ?? 0) + h.amount)
  }

  const movers: Mover[] = []
  for (const [code, amount] of byCode) {
    const quote = quoteByCode.get(code)
    if (!quote) continue
    const pct = toQuoteDisplay(quote).changePct
    if (pct == null || pct === 0) continue
    movers.push({ code, amount, pct, pnl: holdingDayPnL(amount, quote) ?? 0 })
  }

  const byPctDesc = [...movers].sort((a, b) => b.pct - a.pct)
  return {
    gainers: byPctDesc.filter((m) => m.pct > 0).slice(0, limit),
    losers: byPctDesc.filter((m) => m.pct < 0).reverse().slice(0, limit),
  }
}
