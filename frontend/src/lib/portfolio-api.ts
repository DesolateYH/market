import type { PortfolioAnalysis } from '@/types'
import { withAccessToken } from './auth-token'
import { createClient } from './http'

const client = createClient(120_000)

export type RiskProfile = 'conservative' | 'balanced' | 'aggressive'

export const RISK_LABELS: Record<RiskProfile, string> = {
  conservative: '保守',
  balanced: '平衡',
  aggressive: '进取',
}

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
  invested_amount: number
  holdings: { code: string; name?: string; amount: number }[]
  /** When the book was retired. Absent means live — see setPortfolioArchived. */
  archived_at?: string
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
  /** When the book was retired. Absent means live. */
  archived_at?: string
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
  /**
   * The first few positions the run covered, named as a person would recognise
   * them. Absent for a run with no holdings recorded.
   */
  holding_labels?: string[]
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
  /** How the report was produced; absent on runs made before debate mode existed. */
  mode?: 'standard' | 'debate'
  /** Present when a debate ran, including one that fell back partway. */
  debate?: { bull: string; bear: string }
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
/**
 * Appends one position. Prefer this over reading the portfolio and PUTting the
 * whole book back: that loses anything else that changed in between, and its
 * duplicate check races the server. Answers 409 if the code is already held.
 */
export async function addHolding(portfolioId: string, holding: HoldingInput): Promise<void> {
  await client.post(`/portfolios/${portfolioId}/holdings`, holding)
}
// Direct browser download URL (served as a file attachment by the backend).
export function portfolioExportUrl(id: string, format: 'json' | 'csv' = 'json'): string {
  // <a> 直链下载无法设请求头，token 走 access_token 查询参数。
  const base = import.meta.env.VITE_API_BASE_URL ?? '/api'
  const suffix = format === 'csv' ? '?format=csv' : ''
  return withAccessToken(`${base}/portfolios/${id}/export${suffix}`)
}
export type RestoreSummary = {
  portfolios: number
  watchlists: number
  alerts: number
  trades: number
  report_templates: number
  schedules: number
  /**
   * Entries the restore could not carry over, and partial carry-overs it wants to
   * own up to — a template restored without one of the books it names is listed
   * here even though it counted as restored.
   */
  skipped: string[]
}

/** Re-creates the contents of a backup file. Adds only — never overwrites. */
export async function restoreBackup(backup: unknown): Promise<RestoreSummary> {
  return (await client.post<RestoreSummary>('/backup/restore', backup)).data
}

/** Everything the account owns (portfolios + watchlists + alert rules), one file. */
export function backupUrl(): string {
  const base = import.meta.env.VITE_API_BASE_URL ?? '/api'
  return withAccessToken(`${base}/backup`)
}
export async function deletePortfolio(id: string): Promise<void> {
  await client.delete(`/portfolios/${id}`)
}

/** What happened to one code between two observations. */
export type PositionChange = {
  code: string
  name?: string
  kind: 'added' | 'removed' | 'increased' | 'reduced'
  before_amount: number
  after_amount: number
  /** Shares bought or sold. Absent when either end had no usable price. */
  shares_delta?: number
  /**
   * Whether the move was established from the share count rather than inferred
   * from the amount. False means the row must not be described as a trade: an
   * amount-based holding's value moves with the market every day.
   */
  attributed: boolean
}

export type PositionChanges = {
  /** The observations actually compared, which may be narrower than the window asked for. */
  from_date: string
  to_date: string
  changes: PositionChange[]
  /** Codes held at both ends that did not move — the denominator for "3 处变动". */
  unchanged: number
  /** How many changes could not be attributed to a trade. */
  unattributed: number
  /** Set when there was nothing to compare, which is not the same as nothing moving. */
  note?: string
  snapshot_count: number
}

export async function getPositionChanges(id: string, range: string): Promise<PositionChanges> {
  return (await client.get<PositionChanges>(`/portfolios/${id}/changes`, { params: { range } })).data
}

/**
 * Retires a book, or brings it back.
 *
 * The alternative for a finished book is deletePortfolio, which also destroys the
 * ledger, the snapshots and the analysis history. An archived book keeps all of
 * it and drops out of the hourly background sweeps.
 *
 * One call with the state as an argument rather than archive()/unarchive(): they
 * are one column write on the server.
 */
export async function setPortfolioArchived(id: string, archived: boolean): Promise<void> {
  await client.post(`/portfolios/${id}/archive`, { archived })
}
export async function analyzePortfolioById(id: string): Promise<{ run_id: string }> {
  return (await client.post<{ run_id: string }>(`/portfolios/${id}/analyze`)).data
}
/** Portfolio-less (quick) analyses for the signed-in user, newest first. */
export async function listQuickRuns(limit = 20): Promise<RunSummary[]> {
  return (await client.get<RunSummary[]>('/analysis-runs', { params: { limit } })).data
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
