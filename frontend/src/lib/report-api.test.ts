import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('report-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => vi.clearAllMocks())

  it('createTemplate POSTs the input', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { id: 'new' } })
    const { createTemplate } = await import('./report-api')
    const res = await createTemplate({ name: 'W', output_format: 'xlsx', sections: ['performance'], portfolio_ids: ['p1'], email_recipients: [] })
    expect(res.id).toBe('new')
    expect(mockedAxios.post).toHaveBeenCalledWith('/report-templates', expect.objectContaining({ name: 'W', output_format: 'xlsx' }))
  })

  it('renderTemplate POSTs the render endpoint', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { run_id: 'r1' } })
    const { renderTemplate } = await import('./report-api')
    const res = await renderTemplate('t1')
    expect(res.run_id).toBe('r1')
    expect(mockedAxios.post).toHaveBeenCalledWith('/report-templates/t1/render')
  })

  it('downloadUrl builds the file URL', async () => {
    const { downloadUrl } = await import('./report-api')
    expect(downloadUrl('r9')).toContain('/report-runs/r9/download')
  })
})
