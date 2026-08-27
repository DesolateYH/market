import type { RiskProfile } from './portfolio-api'
import { createClient } from './http'

const client = createClient(120_000)

export type RecommendationRunStatus = 'running' | 'completed' | 'failed' | 'executed'
export type RecommendationActionType = 'buy' | 'sell' | 'hold' | 'watch'

export type RecommendationTarget = {
  code: string
  name: string
  target_weight: number
  reason: string
  risk_note: string
  is_new: boolean
  is_new_sector: boolean
  validated: boolean
  warning?: string
  /** How sure the model was, 0-100. Absent for every run generated before the
   *  field existed — and absent is not zero, so callers test `!= null`. */
  confidence?: number
  /** The cumulative net value when the target was set, and the trading day it
   *  belongs to. Recorded so the targets can be settled later; nothing renders
   *  them yet. */
  entry_nav?: number
  entry_nav_date?: string
}

export type RecommendationAction = {
  type: RecommendationActionType
  code: string
  name: string
  amount: number
  current_weight: number
  target_weight: number
  reason: string
  executable: boolean
  warning?: string
}

export type RecommendationRun = {
  id: string
  portfolio_id: string
  triggered_by: string
  status: RecommendationRunStatus
  risk_profile: RiskProfile
  cash_amount: number
  total_asset_amount: number
  targets: RecommendationTarget[]
  actions: RecommendationAction[]
  report: string
  warnings: string[]
  created_at: string
  completed_at?: string
  executed_at?: string
  error_message: string
}

export type RecommendationRunSummary = {
  id: string
  portfolio_id: string
  triggered_by: string
  status: RecommendationRunStatus
  risk_profile: RiskProfile
  total_asset_amount: number
  actions_count: number
  warnings_count: number
  created_at: string
  completed_at?: string
  executed_at?: string
  error_message: string
}

export async function generateRecommendation(portfolioId: string): Promise<{ id: string }> {
  return (await client.post<{ id: string }>(`/portfolios/${portfolioId}/recommendations`)).data
}

export async function listRecommendations(portfolioId: string, limit = 50): Promise<RecommendationRunSummary[]> {
  return (await client.get<RecommendationRunSummary[]>(`/portfolios/${portfolioId}/recommendations`, { params: { limit } })).data
}

export async function getRecommendationRun(id: string): Promise<RecommendationRun> {
  return (await client.get<RecommendationRun>(`/recommendation-runs/${id}`)).data
}

export async function executeRecommendation(id: string): Promise<void> {
  await client.post(`/recommendation-runs/${id}/execute`)
}
