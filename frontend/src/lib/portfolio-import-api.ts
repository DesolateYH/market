import axios from 'axios'

const client = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 120_000,
})

export type FundMatchCandidate = {
  code: string
  name: string
  source: string
  confidence: number
}

export type ImportedHoldingPreview = {
  name: string
  amount: number
  yesterday_gain?: number
  holding_gain?: number
  recommended_code?: string
  match_confidence?: number
  candidates: FundMatchCandidate[]
  warnings: string[]
}

export type PortfolioImportPreview = {
  id: string
  items: ImportedHoldingPreview[]
  warnings: string[]
  ocr_provider: string
  generated_at?: string
}

export async function importPortfolioScreenshot(file: File): Promise<PortfolioImportPreview> {
  const form = new FormData()
  form.append('image', file)
  return (await client.post<PortfolioImportPreview>('/portfolio-imports/screenshot', form, {
    headers: { 'Content-Type': 'multipart/form-data' },
  })).data
}
