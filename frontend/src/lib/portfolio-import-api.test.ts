import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('portfolio-import-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => vi.clearAllMocks())

  it('uploads the screenshot as multipart form data and returns the queued task', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { task_id: 'task-1', import_id: 'import-1' } })
    const { enqueuePortfolioScreenshotImport } = await import('./portfolio-import-api')
    const file = new File(['png'], 'holdings.png', { type: 'image/png' })

    const result = await enqueuePortfolioScreenshotImport(file, 2477.09)

    expect(result).toEqual({ task_id: 'task-1', import_id: 'import-1' })
    expect(mockedAxios.post).toHaveBeenCalledWith('/portfolio-imports/screenshot', expect.any(FormData), {
      headers: { 'Content-Type': 'multipart/form-data' },
    })
  })

  // Without the ids there is nothing to follow and nothing to collect, so an
  // upload that "succeeded" this way has to read as a failure.
  it('rejects a response that carries no ids', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: {} })
    const { enqueuePortfolioScreenshotImport } = await import('./portfolio-import-api')
    const file = new File(['png'], 'holdings.png', { type: 'image/png' })

    await expect(enqueuePortfolioScreenshotImport(file)).rejects.toThrow(/任务编号/)
  })

  it('reads a finished preview back by id', async () => {
    mockedAxios.get.mockResolvedValueOnce({
      data: { id: 'import-1', items: [], warnings: [], engine: 'vision', ocr_provider: 'vision' },
    })
    const { getPortfolioImportPreview } = await import('./portfolio-import-api')

    const preview = await getPortfolioImportPreview('import-1')

    expect(preview.id).toBe('import-1')
    expect(mockedAxios.get).toHaveBeenCalledWith('/portfolio-imports/import-1')
  })
})
