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

    const result = await enqueuePortfolioScreenshotImport([file], 2477.09)

    expect(result).toEqual({ task_id: 'task-1', import_id: 'import-1' })
    expect(mockedAxios.post).toHaveBeenCalledWith('/portfolio-imports/screenshot', expect.any(FormData), {
      headers: { 'Content-Type': 'multipart/form-data' },
    })
  })

  /**
   * The chunks of one long capture go up as repeated `image` parts, in order.
   *
   * A phone cannot re-encode a 12-screen screenshot in one piece, so it arrives
   * cut. The server reads the parts as the top-to-bottom pieces of one picture
   * and the dedupe downstream keeps the first reading of a name — which is only
   * the right one if the order survives the wire.
   */
  it('sends every chunk of a long screenshot under the same field, in order', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { task_id: 'task-1', import_id: 'import-1' } })
    const { enqueuePortfolioScreenshotImport } = await import('./portfolio-import-api')
    const chunks = [1, 2, 3].map((i) => new File(['x'], `holdings-${i}.jpg`, { type: 'image/jpeg' }))

    await enqueuePortfolioScreenshotImport(chunks)

    const form = mockedAxios.post.mock.calls[0][1] as FormData
    expect(form.getAll('image').map((f) => (f as File).name)).toEqual([
      'holdings-1.jpg',
      'holdings-2.jpg',
      'holdings-3.jpg',
    ])
  })

  it('refuses an upload with nothing in it rather than posting an empty form', async () => {
    const { enqueuePortfolioScreenshotImport } = await import('./portfolio-import-api')
    await expect(enqueuePortfolioScreenshotImport([])).rejects.toThrow(/截图/)
    expect(mockedAxios.post).not.toHaveBeenCalled()
  })

  // Without the ids there is nothing to follow and nothing to collect, so an
  // upload that "succeeded" this way has to read as a failure.
  it('rejects a response that carries no ids', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: {} })
    const { enqueuePortfolioScreenshotImport } = await import('./portfolio-import-api')
    const file = new File(['png'], 'holdings.png', { type: 'image/png' })

    await expect(enqueuePortfolioScreenshotImport([file])).rejects.toThrow(/任务编号/)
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
