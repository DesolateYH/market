import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('alert-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => vi.clearAllMocks())

  it('listAlerts passes portfolio_id', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: [{ id: 'a1' }] })
    const { listAlerts } = await import('./alert-api')
    const res = await listAlerts('p1')
    expect(res[0].id).toBe('a1')
    expect(mockedAxios.get).toHaveBeenCalledWith('/alerts', { params: { portfolio_id: 'p1' } })
  })

  it('createAlert POSTs the input', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { id: 'new' } })
    const { createAlert } = await import('./alert-api')
    const res = await createAlert({
      portfolio_id: 'p1', name: 'drop', metric: 'holding_price_abs', comparator: 'lt',
      threshold: 150, code: 'AAPL', severity: 'warning', channels: ['inapp'], cooldown_minutes: 60, enabled: true,
    })
    expect(res.id).toBe('new')
    expect(mockedAxios.post).toHaveBeenCalledWith('/alerts', expect.objectContaining({ name: 'drop', code: 'AAPL' }))
  })

  it('testAlert POSTs the test endpoint', async () => {
    mockedAxios.post.mockResolvedValueOnce({ data: { would_trigger: true, observed_value: 148, message: 'x' } })
    const { testAlert } = await import('./alert-api')
    const res = await testAlert('a1')
    expect(res.would_trigger).toBe(true)
    expect(mockedAxios.post).toHaveBeenCalledWith('/alerts/a1/test')
  })

  it('metricRequiresCode is true only for holding metrics', async () => {
    const { metricRequiresCode } = await import('./alert-api')
    expect(metricRequiresCode('holding_price_abs')).toBe(true)
    expect(metricRequiresCode('holding_gain_pct')).toBe(true)
    expect(metricRequiresCode('portfolio_price_pct')).toBe(false)
    expect(metricRequiresCode('portfolio_gain_pct')).toBe(false)
  })

  it('every metric has a label and a hint, so no rule form shows a bare key', async () => {
    const { METRIC_LABELS, METRIC_HINTS } = await import('./alert-api')
    for (const key of Object.keys(METRIC_LABELS)) {
      expect(METRIC_LABELS[key as keyof typeof METRIC_LABELS]).toBeTruthy()
      expect(METRIC_HINTS[key as keyof typeof METRIC_HINTS]).toBeTruthy()
    }
    // The gain hints must say the threshold is signed: a stop-loss is negative.
    expect(METRIC_HINTS.holding_gain_pct).toMatch(/-15/)
    expect(METRIC_HINTS.portfolio_gain_pct).toMatch(/负数/)
  })
})
