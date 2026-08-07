import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('schedule-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => vi.clearAllMocks())

  it('listSchedules GETs /schedules', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: [{ id: 's1', name: 'daily' }] })
    const { listSchedules } = await import('./schedule-api')
    const result = await listSchedules()
    expect(result[0].id).toBe('s1')
    expect(mockedAxios.get).toHaveBeenCalledWith('/schedules')
  })

  it('createSchedule POSTs the input', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { id: 'new' } })
    const { createSchedule } = await import('./schedule-api')
    const res = await createSchedule({
      name: 'daily', kind: 'run_portfolio_analysis', cron_expr: '0 16 * * *',
      payload: { portfolio_id: 'p1' }, enabled: true,
    })
    expect(res.id).toBe('new')
    expect(mockedAxios.post).toHaveBeenCalledWith('/schedules', expect.objectContaining({ name: 'daily' }))
  })

  it('labels generate_recommendation jobs', async () => {
    const { JOB_KIND_LABELS } = await import('./schedule-api')
    expect(JOB_KIND_LABELS.generate_recommendation).toBe('生成调仓建议')
  })

  it('enableSchedule POSTs the enable endpoint', async () => {
    mockedAxios.post.mockResolvedValueOnce({})
    const { enableSchedule } = await import('./schedule-api')
    await enableSchedule('s1')
    expect(mockedAxios.post).toHaveBeenCalledWith('/schedules/s1/enable')
  })
})

describe('refresh_backtest', () => {
  it('is labelled and explains why a scheduled refresh is needed at all', async () => {
    const { JOB_KIND_LABELS, JOB_KIND_HINTS } = await import('./schedule-api')
    expect(JOB_KIND_LABELS.refresh_backtest).toBe('刷新推荐回测')
    expect(JOB_KIND_HINTS.refresh_backtest).toMatch(/打开页面时才算/)
  })

  // Asking which portfolio to refresh the account-wide backtest for would be a
  // question with no answer, so the form must not require one.
  it('needs no target, unlike every other kind', async () => {
    const { JOB_KIND_TARGET } = await import('./schedule-api')
    expect(JOB_KIND_TARGET.refresh_backtest).toBe('none')
    expect(JOB_KIND_TARGET.generate_report).toBe('template')
    expect(JOB_KIND_TARGET.run_portfolio_analysis).toBe('portfolio')
  })
})
