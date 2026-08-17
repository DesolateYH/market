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

export type IndustrySlice = {
  industry: string
  amount: number
  /** Share of the whole holdings total, cash excluded, 0-100. */
  weight_pct: number
  /** The biggest contributors, so the figure can be checked against the book. */
  via_codes: string[]
}

export type UncategorizedAmount = {
  code?: string
  name?: string
  amount: number
  reason: string
}

/**
 * Where the money sits by industry, seen through the funds.
 *
 * The slices and the uncategorised lines share one denominator and add to the
 * holdings total. Rendering the slices alone would present a book that is mostly
 * undisclosed fund positions as if its visible tenth were the whole of it.
 */
export type IndustryMix = {
  total_amount: number
  classified_amount: number
  slices: IndustrySlice[]
  uncategorized: UncategorizedAmount[]
  /** Concentration rules, same shape as the look-through's X-ray findings. */
  findings: XRayFinding[]
  caveats: string[]
}

export async function fetchIndustryMix(portfolioId: string): Promise<IndustryMix> {
  const { data } = await client.get<IndustryMix>(
    `/portfolios/${encodeURIComponent(portfolioId)}/industry-mix`,
  )
  return data
}

/**
 * The same breakdown across every book the account owns.
 *
 * A separate call rather than a sum of the per-portfolio ones: the server merges
 * the books before resolving them, so a fund held in two portfolios is one
 * exposure and its disclosure is fetched once.
 */
export async function fetchAccountIndustryMix(): Promise<IndustryMix> {
  const { data } = await client.get<IndustryMix>('/industry-mix')
  return data
}

export async function fetchLookThrough(portfolioId: string): Promise<LookThroughResult> {
  const { data } = await client.get<LookThroughResult>(
    `/portfolios/${encodeURIComponent(portfolioId)}/look-through`,
  )
  return data
}
