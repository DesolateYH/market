import { createClient } from './http'

const client = createClient(120_000)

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
  engine: string
  ocr_provider: string
  items_total?: number
  declared_total?: number
  total_diff?: number
  generated_at?: string
}

export async function importPortfolioScreenshot(file: File, totalAmount?: number): Promise<PortfolioImportPreview> {
  const form = new FormData()
  form.append('image', file)
  if (totalAmount !== undefined) {
    form.append('total_amount', String(totalAmount))
  }
  return (await client.post<PortfolioImportPreview>('/portfolio-imports/screenshot', form, {
    headers: { 'Content-Type': 'multipart/form-data' },
  })).data
}

export async function importPortfolioText(text: string, totalAmount?: number): Promise<PortfolioImportPreview> {
  return (await client.post<PortfolioImportPreview>('/portfolio-imports/text', {
    text,
    total_amount: totalAmount ?? 0,
  })).data
}
