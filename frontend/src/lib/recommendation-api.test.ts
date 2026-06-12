import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('recommendation-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => vi.clearAllMocks())

  it('calls recommendation endpoints', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { id: 'r1' } }).mockResolvedValueOnce({ data: undefined })
    mockedAxios.get
      .mockResolvedValueOnce({ data: [{ id: 'r1' }] })
      .mockResolvedValueOnce({ data: { id: 'r1', actions: [] } })

    const { executeRecommendation, generateRecommendation, getRecommendationRun, listRecommendations } = await import('./recommendation-api')

    await expect(generateRecommendation('p1')).resolves.toEqual({ id: 'r1' })
    await expect(listRecommendations('p1')).resolves.toEqual([{ id: 'r1' }])
    await expect(getRecommendationRun('r1')).resolves.toEqual({ id: 'r1', actions: [] })
    await expect(executeRecommendation('r1')).resolves.toBeUndefined()

    expect(mockedAxios.post).toHaveBeenNthCalledWith(1, '/portfolios/p1/recommendations')
    expect(mockedAxios.get).toHaveBeenNthCalledWith(1, '/portfolios/p1/recommendations', { params: { limit: 50 } })
    expect(mockedAxios.get).toHaveBeenNthCalledWith(2, '/recommendation-runs/r1')
    expect(mockedAxios.post).toHaveBeenNthCalledWith(2, '/recommendation-runs/r1/execute')
  })
})
