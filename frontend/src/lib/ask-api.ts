import { createClient } from './http'

// One model call behind a snapshot the server assembles (quotes, look-through,
// verdicts, news). The assembly alone can take several seconds.
const client = createClient(90_000)

export type AskTurn = {
  question: string
  answer: string
}

export type AskResult = {
  answer: string
  /** What the answer was and was not able to draw on — coverage, missing quotes. */
  context_notes: string[]
}

export async function askPortfolio(
  portfolioId: string,
  question: string,
  history: AskTurn[],
): Promise<AskResult> {
  const { data } = await client.post<AskResult>(
    `/portfolios/${encodeURIComponent(portfolioId)}/ask`,
    { question, history },
  )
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
  disclosure?: {
    fund_code: string
    report_date: string
    holdings: FundDisclosureLine[]
  }
  verdicts: import('./verdict-api').Verdict[]
  news: { id: string; title: string; url: string; source: string; published_at: string }[]
}

export async function fetchAssetDetail(code: string): Promise<AssetDetail> {
  const { data } = await client.get<AssetDetail>(`/assets/${encodeURIComponent(code)}/detail`)
  return data
}
