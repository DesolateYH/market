import { concentration } from './concentration'
import { bookDayPnL } from './day-pnl'
import type { AssetQuote } from '../types'

type ComparableHolding = { code: string; name?: string; amount: number }

export type ComparablePortfolio = {
  id: string
  name: string
  cash_amount: number
  risk_profile: string
  holdings: ComparableHolding[]
}

export type CompareRow = {
  id: string
  name: string
  riskProfile: string
  invested: number
  cash: number
  totalAssets: number
  holdingsCount: number
  /** Cash as a share of total assets; null when there is nothing to divide by. */
  cashPct: number | null
  /** Largest position as a share of the book; null when the book is empty. */
  topWeight: number | null
  topCode: string | null
  /** Estimated day P&L; null when no holding could be priced. */
  dayPnL: number | null
  dayPct: number | null
}

/** One row of the side-by-side comparison, from data the list endpoint returns. */
export function compareRow(p: ComparablePortfolio, quoteByCode: Map<string, AssetQuote>): CompareRow {
  const invested = p.holdings.reduce((sum, h) => sum + h.amount, 0)
  const cash = p.cash_amount ?? 0
  const totalAssets = invested + cash
  const conc = concentration(p.holdings)
  const dayPnL = bookDayPnL(p.holdings, quoteByCode)
  return {
    id: p.id,
    name: p.name,
    riskProfile: p.risk_profile,
    invested,
    cash,
    totalAssets,
    holdingsCount: p.holdings.length,
    cashPct: totalAssets > 0 ? (cash / totalAssets) * 100 : null,
    topWeight: conc ? conc.top.weight : null,
    topCode: conc ? conc.top.code : null,
    dayPnL,
    dayPct: dayPnL != null && invested > 0 ? (dayPnL / invested) * 100 : null,
  }
}

/** Codes held by every portfolio in the selection — the overlap worth noticing. */
export function sharedCodes(portfolios: ComparablePortfolio[]): string[] {
  if (portfolios.length < 2) return []
  const [first, ...rest] = portfolios
  const seen = new Set<string>()
  const shared: string[] = []
  for (const h of first.holdings) {
    if (seen.has(h.code)) continue
    seen.add(h.code)
    if (rest.every((p) => p.holdings.some((o) => o.code === h.code))) shared.push(h.code)
  }
  return shared
}
