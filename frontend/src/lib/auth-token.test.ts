import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { clearToken, ensureTicket, setToken, withTicket } from './auth-token'

describe('withTicket', () => {
  it('returns the url unchanged without a ticket', () => {
    expect(withTicket('/api/report-runs/1/download', '')).toBe('/api/report-runs/1/download')
  })
  it('appends the ticket with ? when the url has no query', () => {
    expect(withTicket('/api/stream', 'tkt')).toBe('/api/stream?ticket=tkt')
  })
  it('appends the ticket with & when the url already has a query', () => {
    expect(withTicket('/api/stream?x=1', 'tkt')).toBe('/api/stream?x=1&ticket=tkt')
  })
  // The server issues URL-safe tickets by construction, so escaping here would
  // corrupt them — and a test that escaped would hide a server-side regression.
  it('does not escape the ticket', () => {
    expect(withTicket('/api/x', 'a-b_c')).toBe('/api/x?ticket=a-b_c')
  })
})

describe('ensureTicket', () => {
  const fetchMock = vi.fn()

  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock)
    fetchMock.mockReset()
    clearToken()
  })
  afterEach(() => {
    clearToken()
    vi.unstubAllGlobals()
  })

  const ok = (ticket: string, secondsFromNow = 120) =>
    Promise.resolve({
      ok: true,
      json: () => Promise.resolve({ ticket, expires_at: new Date(Date.now() + secondsFromNow * 1000).toISOString() }),
    })

  it('fetches a ticket with the session in the header, not the query', async () => {
    setToken('session-abc')
    fetchMock.mockReturnValue(ok('tkt-1'))

    expect(await ensureTicket()).toBe('tkt-1')
    const [url, init] = fetchMock.mock.calls[0]
    // The whole point: the session token must never appear in a URL, because nginx
    // writes the full request line into its access log.
    expect(String(url)).not.toContain('session-abc')
    expect((init as RequestInit).headers).toMatchObject({ Authorization: 'Bearer session-abc' })
  })

  it('reuses a live ticket instead of asking again', async () => {
    setToken('session-abc')
    fetchMock.mockReturnValue(ok('tkt-1'))

    await ensureTicket()
    await ensureTicket()
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  // A ticket about to expire is renewed early, or a slow download starts on a dead
  // credential and fails for no reason the user can see.
  it('renews a ticket that is nearly expired', async () => {
    setToken('session-abc')
    fetchMock.mockReturnValueOnce(ok('tkt-1', 10)).mockReturnValueOnce(ok('tkt-2'))

    expect(await ensureTicket()).toBe('tkt-1')
    expect(await ensureTicket()).toBe('tkt-2')
  })

  // Concurrent downloads must not each mint their own.
  it('shares one request between concurrent callers', async () => {
    setToken('session-abc')
    fetchMock.mockReturnValue(ok('tkt-1'))

    const [a, b] = await Promise.all([ensureTicket(), ensureTicket()])
    expect([a, b]).toEqual(['tkt-1', 'tkt-1'])
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  // A ticket belongs to the session that minted it; the next account must not inherit
  // the previous one's download credential.
  it('drops the ticket when the session changes', async () => {
    setToken('session-abc')
    fetchMock.mockReturnValueOnce(ok('tkt-1')).mockReturnValueOnce(ok('tkt-2'))
    expect(await ensureTicket()).toBe('tkt-1')

    setToken('session-xyz')
    expect(await ensureTicket()).toBe('tkt-2')
  })

  it('propagates a refusal rather than returning an empty ticket', async () => {
    setToken('session-abc')
    fetchMock.mockReturnValue(Promise.resolve({ ok: false, status: 401 }))

    await expect(ensureTicket()).rejects.toThrow()
  })

  // A failed attempt must not leave the shared promise behind, or every later caller
  // gets the same rejection forever.
  it('recovers after a failed attempt', async () => {
    setToken('session-abc')
    fetchMock
      .mockReturnValueOnce(Promise.resolve({ ok: false, status: 500 }))
      .mockReturnValueOnce(ok('tkt-1'))

    await expect(ensureTicket()).rejects.toThrow()
    expect(await ensureTicket()).toBe('tkt-1')
  })
})
