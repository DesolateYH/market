import axios from 'axios'
import type { PortfolioAnalysis } from '@/types'

const client = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 120_000,
})

export type RiskProfile = 'conservative' | 'balanced' | 'aggressive'

export type HoldingInput = {
  code: string
  name?: string
  amount: number
  cost_amount?: number
  yesterday_gain?: number
  holding_gain?: number
}

export type PortfolioListItem = {
  id: string
  name: string
  description: string
  cash_amount: number
  risk_profile: RiskProfile
  holdings_count: number
  created_at: number
  updated_at: number
}

export type Portfolio = {
  id: string
  name: string
  description: string
  cash_amount: number
  risk_profile: RiskProfile
  holdings: HoldingInput[]
  created_at: string
  updated_at: string
}

export type PortfolioInput = {
  name: string
  description: string
  cash_amount: number
  risk_profile: RiskProfile
  holdings: HoldingInput[]
}

export type RunSummary = {
  id: string
  portfolio_id: string
  triggered_by: string
  status: 'running' | 'completed' | 'failed'
  started_at: string
  completed_at?: string
  holdings_count: number
  warnings_count: number
  error_message: string
}

export type AnalysisRun = {
  id: string
  portfolio_id: string
  triggered_by: string
  status: 'running' | 'completed' | 'failed'
  started_at: string
  completed_at?: string
  holdings: PortfolioAnalysis['holdings']
  summary: PortfolioAnalysis['summary']
  report: string
  warnings: string[]
  source_results: PortfolioAnalysis['source_results']
  data_sources: string[]
  error_message: string
}

export async function listPortfolios(): Promise<PortfolioListItem[]> {
  return (await client.get<PortfolioListItem[]>('/portfolios')).data
}
export async function getPortfolio(id: string): Promise<Portfolio> {
  return (await client.get<Portfolio>(`/portfolios/${id}`)).data
}
export async function createPortfolio(input: PortfolioInput): Promise<{ id: string }> {
  return (await client.post<{ id: string }>('/portfolios', input)).data
}
export async function updatePortfolio(id: string, input: PortfolioInput): Promise<void> {
  await client.put(`/portfolios/${id}`, input)
}
export async function deletePortfolio(id: string): Promise<void> {
  await client.delete(`/portfolios/${id}`)
}
export async function analyzePortfolioById(id: string): Promise<{ run_id: string }> {
  return (await client.post<{ run_id: string }>(`/portfolios/${id}/analyze`)).data
}
export async function listRuns(id: string, limit = 50): Promise<RunSummary[]> {
  return (await client.get<RunSummary[]>(`/portfolios/${id}/runs`, { params: { limit } })).data
}
export async function getRun(runId: string): Promise<AnalysisRun> {
  return (await client.get<AnalysisRun>(`/analysis-runs/${runId}`)).data
}
export async function deleteRun(runId: string): Promise<void> {
  await client.delete(`/analysis-runs/${runId}`)
}
