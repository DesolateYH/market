import { describe, expect, it } from 'vitest'

/**
 * The session token travels in a header and nowhere else.
 *
 * It used to ride along as an `access_token` query parameter, because
 * EventSource cannot set headers and a download has to be a plain URL. nginx
 * logs the full request line by default, so every export and every task stream
 * wrote a 30-day credential into a plaintext file — over unencrypted HTTP.
 * Short-lived signed tickets replaced it: those are safe in a URL precisely
 * because they expire in two minutes, cannot reach the admin routes, and cannot
 * mint more of themselves.
 *
 * README has described this pair of rules as enforced by a scan since the change
 * landed. It was not — the only check anywhere was a single assertion about one
 * URL in performance-api.test.ts — so the guard that was supposed to stop the
 * parameter coming back existed only as a sentence.
 *
 * `.ts` as well as `.tsx`: all of the token plumbing lives in plain modules, so
 * a rule that only reads components would not look at any of it.
 */
const SOURCES = {
  ...(import.meta.glob('../**/*.ts', { query: '?raw', import: 'default', eager: true }) as Record<string, string>),
  ...(import.meta.glob('../**/*.tsx', { query: '?raw', import: 'default', eager: true }) as Record<string, string>),
}

const isTestFile = (path: string) => /\.test\.tsx?$/.test(path)
/** auth-token.ts owns the token; the rule is about who may take it out of there. */
const isTokenModule = (path: string) => path.endsWith('auth-token.ts')

const production = Object.entries(SOURCES).filter(([path]) => !isTestFile(path))

describe('the session token', () => {
  it('never appears as a URL parameter', () => {
    const offenders: string[] = []
    for (const [path, source] of production) {
      for (const hit of source.match(/\b(access_token|withAccessToken)\b/g) ?? []) {
        offenders.push(`${path}: ${hit}`)
      }
    }
    expect(offenders).toEqual([])
  })

  it('is read only to be put in an Authorization header', () => {
    const offenders: string[] = []
    let callSites = 0
    for (const [path, source] of production) {
      if (isTokenModule(path)) continue
      const lines = source.split('\n')
      lines.forEach((line, index) => {
        if (!/\bgetToken\s*\(/.test(line)) return
        callSites++
        // The header assignment is either on this line or within the next few:
        // the repo's shape is `const token = getToken()` followed by a guarded
        // `headers.Authorization = ...`.
        const window = lines.slice(index, index + 5).join('\n')
        if (!/Authorization/.test(window)) {
          offenders.push(`${path}:${index + 1}: ${line.trim()}`)
        }
      })
    }
    // A glob that matches nothing passes every rule it is given.
    expect(callSites).toBeGreaterThan(2)
    expect(offenders).toEqual([])
  })

  it('is actually looking at plain modules, not only at components', () => {
    const scanned = production.filter(([path]) => path.endsWith('.ts')).length
    expect(scanned).toBeGreaterThan(20)
  })
})
