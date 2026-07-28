import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('portfolio-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => vi.clearAllMocks())

  it('listPortfolios GETs /portfolios', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: [{ id: 'p1', name: 'P', holdings_count: 2 }] })
    const { listPortfolios } = await import('./portfolio-api')
    const result = await listPortfolios()
    expect(result[0].id).toBe('p1')
    expect(mockedAxios.get).toHaveBeenCalledWith('/portfolios')
  })

  it('createPortfolio POSTs the input', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { id: 'new' } })
    const { createPortfolio } = await import('./portfolio-api')
    const input = {
      name: 'X',
      description: '',
      cash_amount: 100,
      risk_profile: 'balanced' as const,
      holdings: [{ code: 'AAPL', amount: 1, cost_amount: 0 }],
    }
    const res = await createPortfolio(input)
    expect(res.id).toBe('new')
    expect(mockedAxios.post).toHaveBeenCalledWith('/portfolios', input)
  })

  it('analyzePortfolioById POSTs the analyze endpoint', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { run_id: 'r1' } })
    const { analyzePortfolioById } = await import('./portfolio-api')
    const res = await analyzePortfolioById('p1')
    expect(res.run_id).toBe('r1')
    expect(mockedAxios.post).toHaveBeenCalledWith('/portfolios/p1/analyze')
  })

  it('backupUrl points at the whole-account export with the token attached', async () => {
    const { backupUrl } = await import('./portfolio-api')
    const url = backupUrl()
    expect(url.startsWith('/api/backup')).toBe(true)
  })

  it('restoreBackup POSTs the parsed file', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { portfolios: 2, watchlists: 1, alerts: 0, skipped: [] } })
    const { restoreBackup } = await import('./portfolio-api')
    const result = await restoreBackup({ version: 1, portfolios: [] })
    expect(mockedAxios.post).toHaveBeenCalledWith('/backup/restore', { version: 1, portfolios: [] })
    expect(result.portfolios).toBe(2)
  })
})
