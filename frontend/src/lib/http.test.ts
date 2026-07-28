import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { createClient, notifyUnauthorized, setUnauthorizedHandler } from './http'
import { clearToken, setToken } from './auth-token'

// The interceptors are what matter here, so drive them through a real axios
// instance with its adapter stubbed.
function stubAdapter(client: ReturnType<typeof createClient>, respond: (url: string) => Promise<unknown>) {
  client.defaults.adapter = async (config) => {
    const res = await respond(config.url ?? '')
    return { data: res, status: 200, statusText: 'OK', headers: {}, config } as never
  }
}

function failingAdapter(client: ReturnType<typeof createClient>, status: number) {
  client.defaults.adapter = async (config) => {
    const error = new Error(`status ${status}`) as Error & { response?: unknown; config?: unknown }
    error.response = { status, data: {}, headers: {}, config, statusText: '' }
    error.config = config
    throw error
  }
}

describe('http client', () => {
  beforeEach(() => {
    clearToken()
    setUnauthorizedHandler(null)
  })
  afterEach(() => {
    clearToken()
    setUnauthorizedHandler(null)
  })

  it('attaches the stored token as a bearer header', async () => {
    setToken('tok-123')
    const client = createClient()
    let seen: string | undefined
    client.defaults.adapter = async (config) => {
      seen = config.headers?.get?.('Authorization') as string | undefined
      return { data: {}, status: 200, statusText: 'OK', headers: {}, config } as never
    }
    await client.get('/anything')
    expect(seen).toBe('Bearer tok-123')
  })

  it('sends no Authorization header when signed out', async () => {
    const client = createClient()
    let seen: unknown
    client.defaults.adapter = async (config) => {
      seen = config.headers?.get?.('Authorization')
      return { data: {}, status: 200, statusText: 'OK', headers: {}, config } as never
    }
    await client.get('/anything')
    expect(seen).toBeFalsy()
  })

  it('clears the session and notifies on a 401', async () => {
    setToken('tok-123')
    const onUnauthorized = vi.fn()
    setUnauthorizedHandler(onUnauthorized)
    const client = createClient()
    failingAdapter(client, 401)

    await expect(client.get('/portfolios')).rejects.toThrow()
    expect(onUnauthorized).toHaveBeenCalledTimes(1)
    // The stale token must not survive, or every later request re-401s.
    const probe = createClient()
    let seen: unknown
    stubAdapter(probe, async () => ({}))
    probe.defaults.adapter = async (config) => {
      seen = config.headers?.get?.('Authorization')
      return { data: {}, status: 200, statusText: 'OK', headers: {}, config } as never
    }
    await probe.get('/anything')
    expect(seen).toBeFalsy()
  })

  it('leaves a login 401 to the login page', async () => {
    const onUnauthorized = vi.fn()
    setUnauthorizedHandler(onUnauthorized)
    const client = createClient()
    failingAdapter(client, 401)

    await expect(client.post('/auth/login', {})).rejects.toThrow()
    expect(onUnauthorized).not.toHaveBeenCalled()
  })

  it('does not treat other failures as a lost session', async () => {
    const onUnauthorized = vi.fn()
    setUnauthorizedHandler(onUnauthorized)
    const client = createClient()
    failingAdapter(client, 500)

    await expect(client.get('/portfolios')).rejects.toThrow()
    expect(onUnauthorized).not.toHaveBeenCalled()
  })

  it('notifyUnauthorized is safe with no handler registered', () => {
    setToken('tok-123')
    expect(() => notifyUnauthorized()).not.toThrow()
  })

  it('leaves a change-passphrase 401 to the dialog', async () => {
    // A 401 there means "your current passphrase is wrong", not "your session
    // expired" — bouncing to /login destroys a valid session over a typo.
    setToken('tok-123')
    const onUnauthorized = vi.fn()
    setUnauthorizedHandler(onUnauthorized)
    const client = createClient()
    failingAdapter(client, 401)

    await expect(client.post('/auth/change-passphrase', {})).rejects.toBeTruthy()

    expect(onUnauthorized).not.toHaveBeenCalled()
  })
})
