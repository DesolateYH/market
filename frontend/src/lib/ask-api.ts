import { createClient } from './http'
import { streamPostJSON } from './stream-post'

// One model call behind a snapshot the server assembles (quotes, look-through,
// verdicts, news). The assembly alone can take several seconds.
// 300s, matching nginx's proxy_read_timeout — see the note on the same constant
// in assistant-api. 90 was shorter than one ACP answer often takes, which made a
// slow answer and a hang indistinguishable.
const client = createClient(300_000)

export type AskTurn = {
  question: string
  answer: string
}

export type AskResult = {
  answer: string
  /** What the answer was and was not able to draw on — coverage, missing quotes. */
  context_notes: string[]
}

/**
 * Asks one question about a portfolio.
 *
 * With `onDelta` the answer streams back over `fetch` and the caller sees it
 * being written; without it the request stays on axios, which keeps every
 * existing caller and its test untouched. Either way the resolved value is the
 * same object, because the stream's final line carries exactly it.
 */
export async function askPortfolio(
  portfolioId: string,
  question: string,
  history: AskTurn[],
  signal?: AbortSignal,
  onDelta?: (text: string) => void,
  onThought?: (text: string) => void,
): Promise<AskResult> {
  const path = `/portfolios/${encodeURIComponent(portfolioId)}/ask`
  if (onDelta) {
    return streamPostJSON<AskResult>(path, { question, history }, { signal, onDelta, onThought })
  }
  const { data } = await client.post<AskResult>(path, { question, history }, { signal })
  return data
}

export type AssetHolding = {
  portfolio_id: string
  portfolio_name: string
  amount: number
  /** Share of that portfolio, 0-100. */
  weight_pct: number
}

export type FundDisclosureLine = {
  stock_code: string
  stock_name: string
  weight_pct: number
}

export type AssetDetail = {
  code: string
  name: string
  /** The board a listed share trades under. Absent for funds, ETFs and offshore names. */
  industry?: string
  quote?: {
    code: string
    name: string
    net_value?: string
    accumulated_net_value?: string
    date?: string
    today_change_pct?: number
    net_value_trend?: { date: string; net_value: number }[]
  }
  quote_error?: string
  held_in: AssetHolding[]
  total_amount: number
  /**
   * How much of this code sits in archived books, which are left out of held_in
   * and total_amount. Absent when there is none.
   */
  archived_amount?: number
  archived_books?: number
  disclosure?: {
    fund_code: string
    report_date: string
    holdings: FundDisclosureLine[]
  }
  /** Absent for a code never traded, and for a ledger read that failed. Zeroes would claim nothing was banked. */
  ledger?: AssetLedger
  verdicts: import('./verdict-api').Verdict[]
  /**
   * How this analysis has done on this code specifically.
   *
   * Counts rather than a percentage on purpose: one code is judged a handful of
   * times, and "40% 准确率" over five calls reads as a measurement when it is an
   * anecdote. Absent when nothing has been judged, or when the settlement could not
   * be run — never a zeroed object, which would read as "judged and never right".
   */
  verdict_score?: {
    total: number
    scored: number
    correct_count: number
    wrong_count: number
    flat_count: number
    not_directional: number
    pending_count: number
    unscorable_count: number
    avg_return_pct?: number
    /**
     * The same average with the broad index's own move over those windows taken
     * out, and its own denominator — the comparison needs an index bar at both
     * ends. Absent below the same sample floor, and absent entirely when the
     * index could not be read: a 0 would claim these calls matched the market.
     */
    avg_excess_return_pct?: number
    excess_compared_count: number
    /** The read is capped; past it `total` is the rows read, not the history. */
    scan_truncated: boolean
    scan_limit?: number
    outcomes: { verdict_id: string; return_pct: number; correct: boolean | null; eval_trade_date: string }[]
  }
  news: { id: string; title: string; url: string; source: string; published_at: string }[]
}

/** AssetLedgerBook is one portfolio's ledger for this code. */
export type AssetLedgerBook = {
  portfolio_id: string
  portfolio_name: string
  trade_count: number
  /** Absent when this book's cost could not be amortized; `unknown` says why. Never 0 in that case. */
  realized_pnl?: number
  unknown?: string
  buy_amount: number
  sell_amount: number
  dividend_amount: number
  remaining_cost?: number
  first_date?: string
  last_date?: string
}

/** One ledger row for the code, labelled with the book it was in. */
export type AssetLedgerTrade = {
  portfolio_id: string
  portfolio_name: string
  side: 'buy' | 'sell' | 'dividend'
  trade_date: string
  amount: number
  /** Absent when it was not recorded — different from 0, which would drive an amortization. */
  shares?: number
  fee?: number
  note?: string
}

/** AssetLedger is what the account did with one code, across every book. */
export type AssetLedger = {
  trade_count: number
  buy_amount: number
  sell_amount: number
  dividend_amount: number
  fee_amount: number
  realized_pnl: number
  /** Books whose share of the P&L is unknown. The total leaves them out, so it has to name them. */
  unamortized_books?: string[]
  books: AssetLedgerBook[]
  /** The most recent rows, newest first and capped, so trade_count can exceed this length. */
  trades: AssetLedgerTrade[]
  first_date?: string
  last_date?: string
}

export async function fetchAssetDetail(code: string): Promise<AssetDetail> {
  const { data } = await client.get<AssetDetail>(`/assets/${encodeURIComponent(code)}/detail`)
  return data
}
