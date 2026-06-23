import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('quote-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => vi.clearAllMocks())

  it('getQuote GETs /assets/quote with code and token params', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: { code: '600519', name: '贵州茅台', close: 1680, pct_chg: 1.23 } })
    const { getQuote } = await import('./quote-api')
    const result = await getQuote('600519', 'tok')
    expect(result.code).toBe('600519')
    expect(mockedAxios.get).toHaveBeenCalledWith('/assets/quote', { params: { code: '600519', tushare_token: 'tok' } })
  })

  it('defaults tushare_token to empty string', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: { code: 'NVDA', name: 'NVDA', price: 120.5 } })
    const { getQuote } = await import('./quote-api')
    await getQuote('NVDA')
    expect(mockedAxios.get).toHaveBeenCalledWith('/assets/quote', { params: { code: 'NVDA', tushare_token: '' } })
  })
})
