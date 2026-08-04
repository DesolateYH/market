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

export type LedgerBasis = {
  by_code: CodeBasis[]
  net_invested: number
  realized_pnl: number
  /** Codes left out of realized_pnl, so the total can state its denominator. */
  skipped_codes?: string[]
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

export async function applyCostBasis(portfolioId: string): Promise<CostBasisApplyResult> {
  return (await client.post<CostBasisApplyResult>(`/portfolios/${portfolioId}/trades/apply-cost`)).data
}
