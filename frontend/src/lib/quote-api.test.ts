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

  describe('getQuotes over the per-request cap', () => {
    // Stand in for the real handler: it prices the first `cap` codes of a
    // request and reports the rest as skipped, never attempted. A code missing
    // from the merged map therefore means the client asked for too many at once.
    function serveWithServerCap(cap: number) {
      mockedAxios.get.mockImplementation((_url: string, config?: { params?: { codes?: string } }) => {
        const asked = (config?.params?.codes ?? '').split(',').filter(Boolean)
        const priced = asked.slice(0, cap)
        return Promise.resolve({
          data: {
            quotes: Object.fromEntries(priced.map((code) => [code, { code }])),
            failed: [],
            skipped: asked.slice(cap),
          },
        })
      })
    }

    function codesOf(call: unknown[]): string[] {
      const config = call[1] as { params?: { codes?: string } } | undefined
      return (config?.params?.codes ?? '').split(',').filter(Boolean)
    }

    // Fixtures are sized off the cap rather than off a literal 60, so raising
    // the cap can't quietly leave these testing a list that fits. Assert the cap
    // is a real number first: a missing one makes `cap + extra` NaN, and an
    // empty fixture passes every assertion below without asking for anything.
    function codesOverCap(cap: number, extra: number): string[] {
      expect(cap).toBeGreaterThan(0)
      return Array.from({ length: cap + extra }, (_, i) => `C${i}`)
    }

    it('splits the list so every code still comes back with a price', async () => {
      const { getQuotes, MAX_CODES_PER_QUOTE_REQUEST } = await import('./quote-api')
      const codes = codesOverCap(MAX_CODES_PER_QUOTE_REQUEST, 3)
      serveWithServerCap(MAX_CODES_PER_QUOTE_REQUEST)

      const quotes = await getQuotes(codes)

      // The tail used to be silently absent, which on screen is indistinguishable
      // from "this holding has no market data".
      expect(Object.keys(quotes)).toHaveLength(codes.length)
      for (const code of codes) expect(quotes[code]?.code).toBe(code)
    })

    it('never puts more codes in one request than the server will serve', async () => {
      const { getQuotes, MAX_CODES_PER_QUOTE_REQUEST } = await import('./quote-api')
      const codes = codesOverCap(MAX_CODES_PER_QUOTE_REQUEST, MAX_CODES_PER_QUOTE_REQUEST + 1)
      serveWithServerCap(MAX_CODES_PER_QUOTE_REQUEST)

      await getQuotes(codes)

      expect(mockedAxios.get).toHaveBeenCalledTimes(3)
      const asked = mockedAxios.get.mock.calls.flatMap((call) => codesOf(call))
      expect(asked).toEqual(codes)
      for (const call of mockedAxios.get.mock.calls) {
        expect(codesOf(call).length).toBeLessThanOrEqual(MAX_CODES_PER_QUOTE_REQUEST)
      }
    })

    it('still sends a single request when the list fits', async () => {
      const { getQuotes, MAX_CODES_PER_QUOTE_REQUEST } = await import('./quote-api')
      serveWithServerCap(MAX_CODES_PER_QUOTE_REQUEST)

      const quotes = await getQuotes(['AAPL', '600519'])

      expect(mockedAxios.get).toHaveBeenCalledTimes(1)
      expect(Object.keys(quotes)).toHaveLength(2)
    })

    it('fails the whole read when one slice fails', async () => {
      const { getQuotes, MAX_CODES_PER_QUOTE_REQUEST } = await import('./quote-api')
      const codes = codesOverCap(MAX_CODES_PER_QUOTE_REQUEST, 1)
      serveWithServerCap(MAX_CODES_PER_QUOTE_REQUEST)
      mockedAxios.get.mockImplementationOnce(() => Promise.reject(new Error('upstream down')))

      // Returning the slices that worked would hand callers a half-priced map
      // with no way to say so — the very failure mode this fixes.
      await expect(getQuotes(codes)).rejects.toThrow('upstream down')
    })
  })
})
