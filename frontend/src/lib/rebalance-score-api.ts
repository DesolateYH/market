import { createClient } from './http'

import type { ConfidenceBucket } from './verdict-api'

// Same shape of work as the verdict scorecard: every distinct code in the window
// costs one net value read upstream.
const client = createClient(60_000)

export type RebalanceDirection = 'increase' | 'decrease' | 'flat'

export const REBALANCE_DIRECTION_LABELS: Record<RebalanceDirection, string> = {
  increase: '加仓',
  decrease: '减仓',
  flat: '维持',
}

export type RebalanceSkipKind =
  | 'not_directional'
  | 'not_due'
  | 'not_validated'
  | 'no_current_weight'
  | 'no_entry_date'
  | 'nav_unavailable'

export type RebalanceTargetOutcome = {
  run_id: string
  portfolio_id: string
  code: string
  name: string
  direction: RebalanceDirection
  current_weight: number
  target_weight: number
  /** null for targets written before the model was asked to rate them. */
  confidence: number | null
  horizon_days: number
  entry_trade_date: string
  entry_nav: number
  eval_trade_date: string
  eval_nav: number
  return_pct: number
  /** null when the move was exactly flat: neither right nor wrong. */
  correct: boolean | null
  /**
   * What the broad index did over the same two trading days, and this row minus
   * it. Both absent together when the index series does not reach the window —
   * a missing comparison, not a market that did nothing.
   */
  market_return_pct?: number | null
  excess_return_pct?: number | null
}

export type RebalanceTargetSkip = {
  run_id: string
  code: string
  name: string
  direction: RebalanceDirection
  kind: RebalanceSkipKind
  reason: string
}

export type RebalanceDirectionBreakdown = {
  direction: RebalanceDirection
  label: string
  total: number
  scored: number
  decided_count: number
  correct_count: number
  accuracy_pct: number | null
  avg_return_pct: number | null
}

export type RebalanceScorecard = {
  targets_total: number
  scored_count: number
  correct_count: number
  wrong_count: number
  flat_count: number
  not_directional_count: number
  pending_count: number
  excluded_count: number
  accuracy_pct: number | null
  avg_return_pct: number | null
  /**
   * Average return above the broad index over the same windows, across the rows
   * where the comparison could be made. null when none could — never 0, which
   * would read as "exactly matched the market".
   */
  avg_excess_return_pct: number | null
  /** Its denominator: the comparison needs an index bar at both ends. */
  excess_compared_count: number
  confidence_buckets: ConfidenceBucket[]
  /** Settled targets the model never rated. They belong to no bucket. */
  no_confidence_count: number
  by_direction: RebalanceDirectionBreakdown[]
  denominator_note: string
  caveats: string[]
}

export type RebalanceScorecardResult = {
  window_days: number
  horizon_days: number
  scorecard: RebalanceScorecard
  outcomes: RebalanceTargetOutcome[]
  skipped: RebalanceTargetSkip[]
}

export async function fetchRebalanceScorecard(
  days?: number,
  horizon?: number,
): Promise<RebalanceScorecardResult> {
  const params = new URLSearchParams()
  if (days) params.set('days', String(days))
  if (horizon) params.set('horizon', String(horizon))
  const suffix = params.size > 0 ? `?${params}` : ''
  const { data } = await client.get<RebalanceScorecardResult>(`/rebalance-scorecard${suffix}`)
  return data
}
