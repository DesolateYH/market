import type { AssetQuote } from '../types'
import { holdingDayPnL } from './day-pnl'

type BookHolding = { code: string; name?: string; amount: number }
type Book = { id: string; name: string; holdings: BookHolding[]; archived_at?: string }

/** One code, summed across every live book that holds it. */
export type AccountPosition = {
  code: string
  name: string
  amount: number
  /** Share of the account's total holdings, 0-100. */
  weightPct: number
  /** The books holding it, biggest first — the same ¥10k is one book or four. */
  books: { id: string; name: string; amount: number }[]
  /** Estimated day P&L; null when no usable quote covered it. */
  dayPnL: number | null
}

/**
 * aggregatePositions folds every book's holdings into one list of codes.
 *
 * Someone with five books had no way to answer "how much of X do I hold" — the
 * asset detail page answers it one code at a time, and the portfolio list answers
 * it one book at a time. Nothing put the two together.
 *
 * Archived books are left out: their money is still theirs, but a list titled
 * "what I hold" that silently includes retired books would contradict the same
 * list on the portfolios page.
 */
export function aggregatePositions(books: Book[], quoteByCode: Map<string, AssetQuote>): AccountPosition[] {
  const byCode = new Map<string, AccountPosition>()
  let total = 0

  for (const book of books) {
    if (book.archived_at) continue
    for (const holding of book.holdings) {
      total += holding.amount
      const existing = byCode.get(holding.code)
      const entry = existing ?? {
        code: holding.code,
        name: holding.name?.trim() || '',
        amount: 0,
        weightPct: 0,
        books: [],
        dayPnL: null,
      }
      entry.amount += holding.amount
      // Whichever row carries a name wins; a code straight off a screenshot often
      // has none, and an empty label is worse than a stale one.
      if (!entry.name && holding.name?.trim()) entry.name = holding.name.trim()
      entry.books.push({ id: book.id, name: book.name, amount: holding.amount })
      byCode.set(holding.code, entry)
    }
  }

  const out = [...byCode.values()]
  for (const position of out) {
    position.weightPct = total > 0 ? (position.amount / total) * 100 : 0
    position.books.sort((a, b) => b.amount - a.amount)
    // The day figure is over the aggregate, using the one quote the code has.
    position.dayPnL = holdingDayPnL(position.amount, quoteByCode.get(position.code))
  }
  // Code as the tie-breaker, or two equal positions swap places between renders.
  out.sort((a, b) => (b.amount - a.amount) || a.code.localeCompare(b.code))
  return out
}
