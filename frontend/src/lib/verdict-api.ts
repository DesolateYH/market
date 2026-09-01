import { createClient } from './http'

// The scorecard settles every judgement in the window against a net value
// series, one upstream read per distinct code. A weekly-analysed portfolio over
// six months is a lot of codes.
const client = createClient(60_000)

export type VerdictAction = 'add' | 'trim' | 'hold' | 'watch' | 'exit'

export const VERDICT_ACTION_LABELS: Record<VerdictAction, string> = {
  add: '加仓',
  trim: '减仓',
  hold: '维持',
  watch: '观察',
  exit: '清仓',
}

/** Directional actions are the only ones the scorecard scores — see the backend口径. */
export const DIRECTIONAL_ACTIONS: VerdictAction[] = ['add', 'trim', 'exit']

export type Verdict = {
  id: string
  run_id: string
  code: string
  name: string
  action: VerdictAction
  confidence: number
  horizon_days: number
  key_assumption: string
  rationale: string
  nav_at_verdict: number
  verdict_date: string
  created_at: string
}

export type VerdictOutcome = {
  verdict_id: string
  run_id: string
  code: string
  name: string
  action: VerdictAction
  confidence: number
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

export type VerdictSkipKind = 'not_directional' | 'not_due' | 'no_entry_nav' | 'nav_unavailable'

export type VerdictSkip = {
  verdict_id: string
  code: string
  name: string
  action: VerdictAction
  kind: VerdictSkipKind
  reason: string
}

export type ConfidenceBucket = {
  label: string
  min: number
  max: number
  scored: number
  correct_count: number
  wrong_count: number
  flat_count: number
  /** null below the sample floor — the count still shows. */
  accuracy_pct: number | null
  avg_return_pct: number | null
}

export type ActionBreakdown = {
  action: VerdictAction
  label: string
  total: number
  scored: number
  decided_count: number
  correct_count: number
  accuracy_pct: number | null
  avg_return_pct: number | null
}

export type VerdictScorecard = {
  verdicts_total: number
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
  by_action: ActionBreakdown[]
  denominator_note: string
  caveats: string[]
}

export type VerdictScorecardResult = {
  window_days: number
  scorecard: VerdictScorecard
  outcomes: VerdictOutcome[]
  skipped: VerdictSkip[]
}

export async function listRunVerdicts(runId: string): Promise<Verdict[]> {
  const { data } = await client.get<{ verdicts: Verdict[] }>(
    `/analysis-runs/${encodeURIComponent(runId)}/verdicts`,
  )
  return data.verdicts ?? []
}

export async function listVerdictsByCode(code: string, limit?: number): Promise<Verdict[]> {
  const params = new URLSearchParams({ code })
  if (limit) params.set('limit', String(limit))
  const { data } = await client.get<{ verdicts: Verdict[] }>(`/verdicts?${params}`)
  return data.verdicts ?? []
}

export async function fetchVerdictScorecard(days?: number): Promise<VerdictScorecardResult> {
  const suffix = days ? `?days=${days}` : ''
  const { data } = await client.get<VerdictScorecardResult>(`/verdict-scorecard${suffix}`)
  return data
}
