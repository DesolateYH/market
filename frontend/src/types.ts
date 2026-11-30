export type AIConfig = {
  provider?: 'openai_compatible' | 'acp'
  base_url: string
  api_key: string
  model_name: string
  tushare_token: string
  acp_config?: {
    agent: 'codex_cli' | 'claude_code_cli' | 'opencode_cli' | 'custom' | ''
    command: string
    args: string[]
    cwd: string
    timeout_seconds: number
    auto_approve: boolean
  }
}

export type InformationSourceType = 'market_quote' | 'web_url' | 'rss_feed' | 'openai_web_search' | 'market_news'

export type SourceResultStatus = 'success' | 'skipped' | 'failed'

export type InformationSource = {
  id: string
  name: string
  type: InformationSourceType
  enabled: boolean
  url?: string
  query?: string
  priority?: number
  max_items?: number
  timeout_seconds?: number
}

export type SourceConfig = {
  market_quotes_enabled: boolean
  information_sources: InformationSource[]
}

export type HoldingDraft = {
  code: string
  amount: string
}

export type HoldingInput = {
  code: string
  amount: number
}

export type AssetQuote = {
  source?: string
  code: string
  name: string
  net_value?: string
  estimate_value?: string
  estimate_growth?: string
  date?: string
  price?: number
  currency?: string
  type?: string
  close?: number
  trade_date?: string
  pct_chg?: number
  performance?: FundPerformance
  profile?: FundProfile
  error?: string
}

export type FundPerformance = {
  return_1m: number
  return_3m: number
  return_6m: number
  return_1y: number
}

export type FundAssetAllocation = {
  date: string
  stock_pct: number
  bond_pct: number
  cash_pct: number
}

export type FundNetValuePoint = {
  date: string
  net_value: number
}

export type FundProfile = {
  manager?: string
  manager_tenure?: string
  manager_star?: number
  rank_in_category?: number
  category_total?: number
  rank_date?: string
  scale_yi?: number
  scale_date?: string
  asset_allocation?: FundAssetAllocation
  net_value_trend?: FundNetValuePoint[]
}

export type AnalyzedHolding = {
  code: string
  amount: number
  allocation: number
  quote: AssetQuote
}

export type PortfolioSummary = {
  total_amount: number
  holdings_count: number
}

export type PortfolioAnalysis = {
  report: string
  summary: PortfolioSummary
  holdings: AnalyzedHolding[]
  warnings: string[]
  data_sources: string[]
  source_results: SourceResult[]
  generated_at: string
}

export const ANALYSIS_STAGES = ['quotes', 'sources', 'ai'] as const
export type AnalysisStage = (typeof ANALYSIS_STAGES)[number]

/** Narrows an arbitrary backend value to a known AnalysisStage. */
export function isAnalysisStage(value: unknown): value is AnalysisStage {
  return typeof value === 'string' && (ANALYSIS_STAGES as readonly string[]).includes(value)
}

export type AnalysisProgress = {
  stage: AnalysisStage
  message: string
  current?: number
  total?: number
}

export type AnalyzeRequest = {
  holdings: HoldingInput[]
  // AI + source config are resolved server-side (per-user AI, global source);
  // callers may omit them.
  ai_config?: AIConfig
  source_config?: SourceConfig
}

export type SourceResult = {
  id: string
  name: string
  type: InformationSourceType
  status: SourceResultStatus
  url?: string
  title?: string
  summary?: string
  published_at?: string
  fetched_at: string
  error?: string
}

export type TaskType =
  | 'quick_analysis'
  | 'portfolio_analysis'
  | 'recommendation'
  | 'industry_recommendation'
  | 'portfolio_import'
export type TaskStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'canceled'

export type Task = {
  id: string
  type: TaskType
  label: string
  portfolio_id?: string
  status: TaskStatus
  stage?: string
  stage_message?: string
  current?: number
  total?: number
  result_run_id?: string
  error?: string
  created_at: number
  started_at?: number
  finished_at?: number
  can_retry: boolean
}
