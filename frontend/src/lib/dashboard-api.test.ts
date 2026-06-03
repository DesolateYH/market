import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('dashboard-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => vi.clearAllMocks())

  it('getOverview GETs /dashboard/overview', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: { portfolio_count: 2, total_invested: 300 } })
    const { getOverview } = await import('./dashboard-api')
    const ov = await getOverview()
    expect(ov.portfolio_count).toBe(2)
    expect(mockedAxios.get).toHaveBeenCalledWith('/dashboard/overview')
  })
})
