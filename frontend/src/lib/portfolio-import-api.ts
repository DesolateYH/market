import { createClient } from './http'

/**
 * 90s, not the usual 30s — and no longer the 180s this used to need.
 *
 * Recognition is a task now: the upload only has to hand the picture over, so
 * this timeout covers an 8MB body on a slow uplink, not the minutes of vision
 * calls that follow. The old 180s was an attempt to outwait the recognition
 * itself and it still lost — nginx logged a 499 at exactly 180s, the browser
 * having hung up on a request the backend had not finished.
 *
 * The text import still resolves fund codes inline, which is what the 90s is
 * really sized for; keep it in step with matchBudget in
 * backend/internal/application/portfolio_import_service.go.
 */
const client = createClient(90_000)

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

export type QueuedScreenshotImport = {
  /** Followed through the task centre, so it survives a reload. */
  task_id: string
  /** Where the preview will be readable once the task succeeds. */
  import_id: string
}

/**
 * Hands the screenshot over and returns the task that will read it.
 *
 * The preview does not come back here: recognition outlives the request, and the
 * page collects it with getPortfolioImportPreview once its task reports success.
 */
/**
 * Uploads one screenshot, which may arrive as several chunks.
 *
 * Repeated `image` parts, in reading order — the server takes them as the
 * top-to-bottom pieces of one capture. A single-element array is the same
 * request this has always sent, so nothing about the one-screen case changed.
 */
export async function enqueuePortfolioScreenshotImport(
  files: File[],
  totalAmount?: number,
): Promise<QueuedScreenshotImport> {
  if (files.length === 0) throw new Error('请先选择要识别的截图')
  const form = new FormData()
  for (const file of files) form.append('image', file)
  if (totalAmount !== undefined) {
    form.append('total_amount', String(totalAmount))
  }
  const { data } = await client.post<QueuedScreenshotImport>('/portfolio-imports/screenshot', form, {
    headers: { 'Content-Type': 'multipart/form-data' },
  })
  if (!data?.task_id || !data?.import_id) {
    throw new Error('服务端未返回任务编号，截图可能未成功入队')
  }
  return data
}

export async function getPortfolioImportPreview(id: string): Promise<PortfolioImportPreview> {
  return (await client.get<PortfolioImportPreview>(`/portfolio-imports/${id}`)).data
}

export async function importPortfolioText(text: string, totalAmount?: number): Promise<PortfolioImportPreview> {
  return (await client.post<PortfolioImportPreview>('/portfolio-imports/text', {
    text,
    total_amount: totalAmount ?? 0,
  })).data
}
