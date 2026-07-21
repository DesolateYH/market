import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('news-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => vi.clearAllMocks())

  it('listNews unwraps { items }', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: { items: [{ id: 'n1' }] } })
    const { listNews } = await import('./news-api')
    const res = await listNews()
    expect(res).toHaveLength(1)
    expect(res[0].id).toBe('n1')
  })

  it('getNewsDigest unwraps { digest }', async () => {
    mockedAxios.get.mockResolvedValueOnce({
      data: { digest: { id: 'd1', summary: '摘要', industries: [], status: 'completed' } },
    })
    const { getNewsDigest } = await import('./news-api')
    const d = await getNewsDigest()
    expect(d?.id).toBe('d1')
  })

  it('getNewsDigest returns null when empty', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: { digest: null } })
    const { getNewsDigest } = await import('./news-api')
    const d = await getNewsDigest()
    expect(d).toBeNull()
  })

  it('listNewsDigests unwraps { items }', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: { items: [{ id: 'd1' }] } })
    const { listNewsDigests } = await import('./news-api')
    const list = await listNewsDigests()
    expect(list).toHaveLength(1)
  })
})
