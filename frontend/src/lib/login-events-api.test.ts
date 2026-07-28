import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('login-events-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
    mockedAxios.get.mockResolvedValue({ data: { items: [], total: 0 } })
  })
  afterEach(() => vi.clearAllMocks())

  it('always sends the page window', async () => {
    const { listLoginEvents } = await import('./login-events-api')
    await listLoginEvents({ limit: 50, offset: 100 })
    expect(mockedAxios.get).toHaveBeenCalledWith('/login-events', {
      params: { limit: '50', offset: '100' },
    })
  })

  it('omits the optional filters rather than sending empty ones', async () => {
    const { listLoginEvents } = await import('./login-events-api')
    await listLoginEvents({ limit: 10, offset: 0, userId: '', onlyFailures: false })
    const params = vi.mocked(mockedAxios.get).mock.calls.at(-1)?.[1]?.params
    // An empty user_id would filter to "the user whose id is the empty string".
    expect(params).toEqual({ limit: '10', offset: '0' })
  })

  it('passes the filters that are set', async () => {
    const { listLoginEvents } = await import('./login-events-api')
    await listLoginEvents({
      limit: 20, offset: 0, userId: 'u-1', onlyFailures: true,
      from: '2026-07-01', to: '2026-07-28',
    })
    expect(vi.mocked(mockedAxios.get).mock.calls.at(-1)?.[1]?.params).toEqual({
      limit: '20', offset: '0', user_id: 'u-1', only_failures: 'true',
      from: '2026-07-01', to: '2026-07-28',
    })
  })

  it('returns the page as the server sent it', async () => {
    mockedAxios.get.mockResolvedValueOnce({
      data: { items: [{ id: 'e1', eventType: 'login_failure' }], total: 137 },
    })
    const { listLoginEvents } = await import('./login-events-api')
    const page = await listLoginEvents({ limit: 1, offset: 0 })
    expect(page.total).toBe(137)
    expect(page.items[0].eventType).toBe('login_failure')
  })
})
