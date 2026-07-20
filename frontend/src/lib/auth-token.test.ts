import { afterEach, describe, expect, it } from 'vitest'
import { clearToken, setToken, withAccessToken } from './auth-token'

describe('withAccessToken', () => {
  afterEach(() => clearToken())

  it('returns the url unchanged when no token is set', () => {
    clearToken()
    expect(withAccessToken('/api/report-runs/1/download')).toBe('/api/report-runs/1/download')
  })
  it('appends access_token with ? when the url has no query', () => {
    setToken('abc123')
    expect(withAccessToken('/api/stream')).toBe('/api/stream?access_token=abc123')
  })
  it('appends access_token with & when the url already has a query', () => {
    setToken('abc123')
    expect(withAccessToken('/api/stream?x=1')).toBe('/api/stream?x=1&access_token=abc123')
  })
  it('url-encodes the token', () => {
    const raw = 'a b/c+d'
    setToken(raw)
    expect(withAccessToken('/api/x')).toBe(`/api/x?access_token=${encodeURIComponent(raw)}`)
  })
})
