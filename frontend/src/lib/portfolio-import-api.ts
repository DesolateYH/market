import { createClient } from './http'

/**
 * 180s, not the usual 30s.
 *
 * A scrolling screenshot is sliced server-side and each slice is its own vision
 * call, so the cost is ceil(slices / 4) waves of up to 45s. The backend caps its
 * own recognition at 150s and answers with whatever it read plus a warning about
 * the rest, so this only has to be comfortably above that — the backend should
 * always be the one to decide the request is over, never the browser. nginx
 * allows 300s (deploy/nginx/conf.d/market.conf), so 180 fits.
 *
 * Keep in step with visionBudget / visionClientTimeoutHint in
 * backend/internal/application/portfolio_import_service.go.
 */
const client = createClient(180_000)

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
