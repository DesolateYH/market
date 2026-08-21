import { createClient } from './http'

const client = createClient(30_000)

export type TradeSide = 'buy' | 'sell' | 'dividend'

export const TRADE_SIDE_LABEL: Record<TradeSide, string> = {
  buy: '买入',
  sell: '卖出',
  dividend: '分红',
}

export type Trade = {
  id: string
  portfolio_id: string
  code: string
  name?: string
  side: TradeSide
  trade_date: string
  amount: number
  /** Optional. Absent means "not recorded", which is different from zero. */
  shares?: number
  fee?: number
  note?: string
  created_at: string
}

/**
 * One code's derived position. remaining_cost / realized_pnl are absent — not
 * zero — when they cannot be derived, in which case `unknown` says why. Treating
 * a missing cost as 0 would make every derived return look spectacular.
 */
export type CodeBasis = {
  code: string
  name?: string
  buy_amount: number
  sell_amount: number
  dividend_amount: number
  fee_amount: number
  remaining_cost?: number
  remaining_shares?: number
  realized_pnl?: number
  closed: boolean
  unknown?: string
  trade_count: number
  first_date?: string
  last_date?: string
}

/**
 * One calendar year's share of the banked P&L, newest first.
 *
 * It is a decomposition of realized_pnl, not a second opinion on it: the server
 * attributes each sale during the single amortization walk, because a year
 * amortized on its own has no cost basis carried in from the year before.
 */
export type YearlyRealized = {
  year: string
  realized_pnl: number
  realizing_count: number
  /** Codes that realized something that year but could not be amortized. */
  skipped_codes?: string[]
}

export type LedgerBasis = {
  /**
   * Every fee in the ledger.
   *
   * Already inside realized_pnl — a buy's fee raises the cost, a sale's lowers the
   * proceeds — so it is not a further deduction. It is shown because fees are real
   * money that only ever appeared one row at a time.
   */
  fee_total: number
  by_code: CodeBasis[]
  net_invested: number
  realized_pnl: number
  /** Codes left out of realized_pnl, so the total can state its denominator. */
  skipped_codes?: string[]
  /** Absent when nothing has ever been sold; years with no sale are omitted. */
  by_year?: YearlyRealized[]
}

export type TradeLedger = { trades: Trade[]; basis: LedgerBasis }

export type TradeInput = {
  code: string
  name?: string
  side: TradeSide
  trade_date: string
  amount: number
  /** null clears a share count that was recorded by mistake. */
  shares?: number | null
  fee?: number
  note?: string
  /**
   * Set only after the user has been told the ledger already holds this exact row
   * and said to record it anyway. The server refuses with 409 without it, which is
   * what makes the second identical row a decision instead of an accident.
   */
  allow_duplicate?: boolean
}

export async function listTrades(portfolioId: string): Promise<TradeLedger> {
  return (await client.get<TradeLedger>(`/portfolios/${portfolioId}/trades`)).data
}

export async function createTrade(portfolioId: string, input: TradeInput): Promise<{ id: string }> {
  return (await client.post<{ id: string }>(`/portfolios/${portfolioId}/trades`, input)).data
}

export async function updateTrade(tradeId: string, input: TradeInput): Promise<void> {
  await client.put(`/trades/${tradeId}`, input)
}

export async function deleteTrade(tradeId: string): Promise<void> {
  await client.delete(`/trades/${tradeId}`)
}

export type CostBasisApplyResult = {
  applied: number
  skipped?: { code: string; reason: string }[]
  /** Holdings with no trades recorded; their hand-entered cost is left alone. */
  no_ledger?: string[]
  /** Codes the ledger knows about that the portfolio does not list. */
  not_held?: string[]
}

/** Which of a quote's several numbers a value was computed from, and for which day. */
export type PriceBasis = {
  price: number
  /** 最新价 / 收盘价 / 净值 / 盘中估值. */
  label: string
  date?: string
  /** An intraday estimate the fund company revises after the close. */
  estimated?: boolean
}

export type MarkSuggestion = {
  code: string
  name?: string
  current_amount: number
  /** From the trade ledger, not from dividing the recorded amount by a price. */
  shares: number
  basis: PriceBasis
  amount: number
  delta: number
  /**
   * The share count behind this value may be low: the position has dividends in its
   * ledger, and a reinvested dividend adds no shares in this model.
   */
  dividend_caveat?: boolean
  /** No recorded cost, but the ledger knows one — see 回填到持仓成本 on the trades tab. */
  cost_gap?: boolean
  /**
   * The rewrite is large enough to be worth a second look: a fund split changes the
   * share count without producing a trade, and this cannot tell that from a book
   * nobody has updated in a year.
   */
  large_move?: boolean
}

/** A holding that could not be valued, and why. */
export type MarkSkip = { code: string; name?: string; reason: string }

export type MarkToMarketView = {
  suggestions: MarkSuggestion[]
  /** Every holding appears in exactly one of the two lists. */
  skipped: MarkSkip[]
  /**
   * Positions the ledger holds that the book never listed.
   *
   * Recording a buy does not touch the holdings, so these are real positions
   * invisible to the account total, the industry mix and every alert.
   */
  missing: MarkSuggestion[]
  /** e.g. 按2026-08-19的净值 — what the reader checks before accepting the numbers. */
  as_of_note?: string
  /** Suggestions that would actually move a number. */
  changed: number
  /** Why the result is empty, so "nothing to do" is not confused with "unavailable". */
  note?: string
  /** How many valued positions carry the reinvested-dividend caveat. */
  dividend_caveats: number
  /** How many holdings have no cost recorded while the ledger knows one. */
  cost_gaps: number
  /** How many rewrites are large enough to be worth checking before accepting. */
  large_moves: number
}

export type MarkToMarketResult = {
  applied: number
  changes: MarkSuggestion[]
  /** Positions taken from the ledger that the book was not listing. */
  added: MarkSuggestion[]
  skipped: MarkSkip[]
  as_of_note?: string
}

/** What every holding in the book would be worth at current prices. Writes nothing. */
export async function previewMarkToMarket(portfolioId: string): Promise<MarkToMarketView> {
  return (await client.get<MarkToMarketView>(`/portfolios/${portfolioId}/mark-to-market`)).data
}

/** Writes those values onto the holdings. */
export async function applyMarkToMarket(portfolioId: string): Promise<MarkToMarketResult> {
  return (await client.post<MarkToMarketResult>(`/portfolios/${portfolioId}/mark-to-market`)).data
}

export async function applyCostBasis(portfolioId: string): Promise<CostBasisApplyResult> {
  return (await client.post<CostBasisApplyResult>(`/portfolios/${portfolioId}/trades/apply-cost`)).data
}

/**
 * API path for the ledger as CSV. Pass it to openDownload, which attaches a
 * short-lived ticket — the session token must not travel in a query string, because
 * nginx logs the full request line.
 */
export function tradesExportUrl(portfolioId: string): string {
  const base = import.meta.env.VITE_API_BASE_URL ?? '/api'
  return `${base}/portfolios/${portfolioId}/trades/export`
}

/**
 * Direct download URL for every book's ledger in one CSV.
 *
 * The file carries a 组合 column, and the importer refuses a file naming two
 * books — so splitting it back up cannot silently merge two ledgers into one.
 */
export function allTradesExportUrl(): string {
  const base = import.meta.env.VITE_API_BASE_URL ?? '/api'
  return `${base}/trades/export`
}

export type TradeImportRowError = { line: number; reason: string }

export type TradeImportResult = {
  parsed: number
  imported: number
  dry_run: boolean
  error_count: number
  /** At most the first 20; error_count is the true total. */
  errors?: TradeImportRowError[]
  /** Lines whose trade is already in the ledger — a warning, not a rejection. */
  duplicate_lines?: number[]
}

/**
 * One book's banked P&L. Books with no ledger are absent from the list rather
 * than present with a zero — "已实现 0" on a book nobody recorded a trade for
 * would read as "you broke even".
 */
export type PortfolioRealized = {
  portfolio_id: string
  /** Absent for a book with no trades — "已实现 0" there would claim it broke even. */
  realized_pnl?: number
  trade_count: number
  /** Codes left out of the total because their cost could not be amortized. */
  skipped_codes?: string[]
  /** Paper gain on what the book still holds; absent when it holds positions but none carries a cost. */
  unrealized_pnl?: number
  /** Held positions the paper gain could not cover, and how much money that is. */
  uncosted_codes?: string[]
  uncosted_amount?: number
  /** The two halves added. Absent whenever either is unknown. */
  total_pnl?: number
}

/**
 * Every book's P&L, both halves, in one request. Per portfolio it would be one
 * request per card, which is why the list showed no P&L at all. Every book the
 * account owns is answered for, so callers must key off the individual fields
 * rather than the presence of an entry.
 */
export async function listRealizedByPortfolio(): Promise<PortfolioRealized[]> {
  return (await client.get<PortfolioRealized[]>('/trades/realized')).data
}

/**
 * What one code has done across the whole account.
 *
 * realized_pnl is a plain number: a code with a ledger has at least a 0 to
 * report, and buy_amount beside it is what says whether that 0 means "never
 * sold". unamortized_books is how many books were left out of it.
 */
export type CodeRealized = {
  code: string
  name?: string
  realized_pnl: number
  unamortized_books?: number
  buy_amount: number
  sell_amount: number
  dividend_amount: number
  trade_count: number
  /** How many portfolios traded it — one position vs the same code in three books. */
  book_count: number
  first_date?: string
  last_date?: string
}

/** Every code's banked P&L across the account, biggest first. */
export async function listRealizedByCode(): Promise<CodeRealized[]> {
  return (await client.get<CodeRealized[]>('/trades/by-code')).data
}

/**
 * What the server will accept as a request body — mirrors `requestSizeLimit(2<<20)`
 * on the import route. Past it the body is cut off mid-stream and the answer is a
 * bare 413 with no line numbers and nothing to act on.
 */
export const TRADE_IMPORT_MAX_BYTES = 2 << 20

/**
 * What the import will actually weigh on the wire. JSON escaping only ever grows
 * the CSV — every newline in a ledger costs two bytes once escaped — so a file
 * measured on disk alone can pass a check and still be refused.
 */
export function tradeImportBodyBytes(csv: string): number {
  // dry_run false is the longer of the two spellings; the preview is the smaller request.
  return new TextEncoder().encode(JSON.stringify({ csv, dry_run: false })).length
}

/**
 * Replays a CSV into the ledger. With dryRun the server parses and checks but
 * writes nothing, which is what the preview shows.
 *
 * A file with bad rows answers 400 carrying this same shape, so the caller has to
 * read the error body rather than only its status.
 */
export async function importTrades(portfolioId: string, csv: string, dryRun: boolean): Promise<TradeImportResult> {
  return (
    await client.post<TradeImportResult>(`/portfolios/${portfolioId}/trades/import`, { csv, dry_run: dryRun })
  ).data
}
