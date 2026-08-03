import { createClient } from './http'

const client = createClient(120_000)

export type IndustryRunStatus = 'running' | 'completed' | 'failed'
export type Industry = { key: string; label: string }

export type IndustryFundPick = {
  code: string
  name: string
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
