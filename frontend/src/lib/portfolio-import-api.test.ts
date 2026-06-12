import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('portfolio-import-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => vi.clearAllMocks())

  it('uploads screenshot as multipart form data', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { id: 'preview-1', items: [], warnings: [], ocr_provider: 'tencent_cloud' } })
    const { importPortfolioScreenshot } = await import('./portfolio-import-api')
    const file = new File(['png'], 'holdings.png', { type: 'image/png' })
    const result = await importPortfolioScreenshot(file)
    expect(result.id).toBe('preview-1')
    expect(mockedAxios.post).toHaveBeenCalledWith('/portfolio-imports/screenshot', expect.any(FormData), {
      headers: { 'Content-Type': 'multipart/form-data' },
    })
  })
})
