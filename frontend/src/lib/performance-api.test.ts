import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

const emptySeries = {
  points: [], cumulative_return_pct: 0, max_drawdown_pct: 0,
  start_value: 0, end_value: 0, count: 0, monthly_returns: [],
}

describe('performance-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => vi.clearAllMocks())

  it('getPerformance sends the range and omits the benchmark when there is none', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: emptySeries })
    const { getPerformance } = await import('./performance-api')
    await getPerformance('p1', '30d')
    // An empty benchmark= would reach the server as an unknown code rather than
    // as "no comparison".
    expect(mockedAxios.get).toHaveBeenCalledWith('/portfolios/p1/performance', { params: { range: '30d' } })
  })

  it('getPerformance passes the benchmark through when one is chosen', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: emptySeries })
    const { getPerformance } = await import('./performance-api')
    await getPerformance('p1', 'all', 'sh000300')
    expect(mockedAxios.get).toHaveBeenCalledWith('/portfolios/p1/performance', {
      params: { range: 'all', benchmark: 'sh000300' },
    })
  })

  it('getPerformance defaults to the full range', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: emptySeries })
    const { getPerformance } = await import('./performance-api')
    await getPerformance('p1')
    expect(mockedAxios.get).toHaveBeenCalledWith('/portfolios/p1/performance', { params: { range: 'all' } })
  })

  it('getPerformance returns the series including the benchmark block', async () => {
    mockedAxios.get.mockResolvedValueOnce({
      data: {
        ...emptySeries,
        count: 2,
        cumulative_return_pct: 12,
        source: 'daily',
        monthly_returns: [{ month: '2026-03', return_pct: 1.5 }],
        benchmark: {
          code: 'sh000300', name: '沪深300', cumulative_return_pct: 4, excess_return_pct: 8,
          points: [{ t: '2026-03-01T00:00:00Z', return_pct: null }],
        },
      },
    })
    const { getPerformance } = await import('./performance-api')
    const got = await getPerformance('p1', 'all', 'sh000300')
    expect(got.source).toBe('daily')
    expect(got.benchmark?.excess_return_pct).toBe(8)
    // A null return_pct is a gap in the index history and has to survive as null,
    // not become 0 — a 0 would draw the index as flat.
    expect(got.benchmark?.points[0].return_pct).toBeNull()
    expect(got.monthly_returns?.[0].month).toBe('2026-03')
  })

  it('listBenchmarks unwraps the envelope', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: { benchmarks: [{ code: 'sh000300', name: '沪深300' }] } })
    const { listBenchmarks } = await import('./performance-api')
    expect(await listBenchmarks()).toEqual([{ code: 'sh000300', name: '沪深300' }])
    expect(mockedAxios.get).toHaveBeenCalledWith('/benchmarks')
  })

  it('listBenchmarks yields an empty list rather than undefined', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: {} })
    const { listBenchmarks } = await import('./performance-api')
    // The caller maps over this straight into <option>s.
    expect(await listBenchmarks()).toEqual([])
  })

  it('recordSnapshot POSTs and returns the day it wrote', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { trade_date: '2026-03-04', total_value: 12345.67 } })
    const { recordSnapshot } = await import('./performance-api')
    const got = await recordSnapshot('p1')
    expect(got.trade_date).toBe('2026-03-04')
    expect(mockedAxios.post).toHaveBeenCalledWith('/portfolios/p1/snapshot')
  })

  it('performanceExportUrl carries the range and the benchmark, and no credential', async () => {
    const { setToken, clearToken } = await import('./auth-token')
    setToken('tok-123')
    const { performanceExportUrl } = await import('./performance-api')
    const url = performanceExportUrl('p1', '30d', 'sh000300')
    clearToken()
    expect(url).toContain('/portfolios/p1/performance/export')
    expect(url).toContain('range=30d')
    expect(url).toContain('benchmark=sh000300')
    // The session token must never reach a URL: nginx writes the full request line
    // into its access log. openDownload attaches a two-minute ticket at click time.
    expect(url).not.toContain('tok-123')
    expect(url).not.toContain('access_token')
  })

  it('performanceExportUrl omits the benchmark when none is chosen', async () => {
    const { performanceExportUrl } = await import('./performance-api')
    expect(performanceExportUrl('p1')).not.toContain('benchmark')
  })
})
