import { createClient } from './http'

const client = createClient(120_000)

export type IndustryRunStatus = 'running' | 'completed' | 'failed'
export type Industry = { key: string; label: string }

export type IndustryFundPick = {
  code: string
  name: string
  /** NAV the pick was recommended at. Null for picks made before it was recorded. */
  entry_nav?: number | null
  entry_nav_date?: string
  fund_type?: string
  return_1m?: number
  return_3m?: number
  return_6m?: number
  return_1y?: number
  manager?: string
  manager_star?: number
  rank_in_category?: number
  category_total?: number
  scale_yi?: number
  drawdown_from_recent_high_pct?: number | null
  score: number
  reason: string
  risk_note: string
  position_note?: string
  position: number
}

export type IndustryFundRun = {
  id: string
  industry_key: string
  industry_label: string
  status: IndustryRunStatus
  picks: IndustryFundPick[]
  report: string
  warnings: string[]
  created_at: string
  completed_at?: string
  error_message?: string
}

export type IndustryRunSummary = {
  id: string
  industry_key: string
  industry_label: string
  status: IndustryRunStatus
  picks_count: number
  warnings_count: number
  created_at: string
  completed_at?: string
  error_message: string
}

export async function listIndustries(): Promise<Industry[]> {
  return (await client.get<{ industries: Industry[] }>('/industries')).data.industries
}

export async function getIndustryRun(id: string): Promise<IndustryFundRun> {
  return (await client.get<IndustryFundRun>(`/industry-recommendation-runs/${id}`)).data
}

export async function listIndustryRuns(limit = 50): Promise<IndustryRunSummary[]> {
  return (await client.get<IndustryRunSummary[]>('/industry-recommendation-runs', { params: { limit } })).data
}

/** Why a pick produced no backtest outcome. */
export type BacktestSkipKind = 'not_due' | 'no_entry_nav' | 'nav_unavailable'

export type BacktestOutcome = {
  code: string
  name: string
  horizon_days: number
  entry_trade_date: string
  entry_nav: number
  eval_trade_date: string
  eval_nav: number
  return_pct: number
  computed_at: string
}

export type BacktestSummary = {
  horizon_days: number
  picks_total: number
  evaluated_count: number
  pending_count: number
  excluded_count: number
  /** Null — never absent — when nothing has aged into the window yet. */
  avg_return_pct: number | null
  median_return_pct: number | null
  rising_count: number
  rising_rate_pct: number | null
  denominator_note: string
  metric_note: string
}

/** One industry's share of the cross-run aggregate. */
export type IndustryBacktestSlice = {
  industry_key: string
  industry_label: string
  run_count: number
  summary: BacktestSummary
}

/**
 * Many runs on one horizon. Not the per-run shape with more rows: the
 * denominator counts recommendations (run × code), so a fund picked three times
 * counts three times. The caveats say so.
 */
export type RecommendationBacktestOverview = {
  horizon_days: number
  runs_read: number
  runs_covered: number
  summary: BacktestSummary
  by_industry: IndustryBacktestSlice[]
  caveats: string[]
}

export type RecommendationBacktest = {
  run_id: string
  industry_key: string
  industry_label: string
  run_created_at: string
  horizon_days: number
  summary: BacktestSummary
  outcomes: BacktestOutcome[]
  skipped: { code: string; name: string; kind: BacktestSkipKind; reason: string }[]
  caveats: string[]
}

/** horizon is a number of trading bars in the NAV series, not calendar days. */
export async function getRunBacktest(runId: string, horizon: number): Promise<RecommendationBacktest> {
  return (
    await client.get<RecommendationBacktest>(`/industry-recommendation-runs/${runId}/backtest`, {
      params: { horizon },
    })
  ).data
}

export async function getBacktestOverview(horizon: number): Promise<RecommendationBacktestOverview> {
  return (
    await client.get<RecommendationBacktestOverview>('/industry-recommendation-runs/backtest', {
      params: { horizon },
    })
  ).data
}
