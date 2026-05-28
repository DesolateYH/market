export type AIConfig = {
  base_url: string
  api_key: string
  model_name: string
  tushare_token: string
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
  error?: string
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
  generated_at: string
}

export type AnalyzeRequest = {
  holdings: HoldingInput[]
  ai_config: AIConfig
}
