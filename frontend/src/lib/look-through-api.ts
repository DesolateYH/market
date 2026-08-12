import { createClient } from './http'

// A ten-fund portfolio resolves ten upstream disclosures at four concurrent,
// with a 30s server-side budget. The client waits a little past that so a
// server that answered slowly still gets to say which funds it could not see.
const client = createClient(45_000)

export type LookThroughStock = {
  stock_code: string
  stock_name: string
  amount: number
  /** Share of the whole portfolio, 0-100. */
  weight_pct: number
  via_funds: string[]
}

export type FundOverlap = {
  fund_a: string
  fund_b: string
  shared_stocks: string[]
  /** Σ min(weight in A, weight in B): how much of each fund is the same position. */
  overlap_pct: number
}

export type UncoveredFund = {
  code: string
  name?: string
  amount: number
  reason: string
}

export type XRaySeverity = 'info' | 'warning'

export type XRayFinding = {
  rule: string
  severity: XRaySeverity
  title: string
  detail: string
  codes?: string[]
}

export type LookThroughResult = {
  total_amount: number
  covered_amount: number
  /** How much of the money that could be seen into is actually disclosed, 0-100. */
  weighted_coverage_pct: number
  oldest_report_date?: string
  stocks: LookThroughStock[]
  overlaps: FundOverlap[]
  uncovered_funds: UncoveredFund[]
  findings: XRayFinding[]
}

export async function fetchLookThrough(portfolioId: string): Promise<LookThroughResult> {
  const { data } = await client.get<LookThroughResult>(
    `/portfolios/${encodeURIComponent(portfolioId)}/look-through`,
  )
  return data
}
