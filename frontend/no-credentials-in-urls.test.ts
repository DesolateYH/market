import { readFileSync, readdirSync } from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'

// Scanned rather than asserted per call site, for the same reason the theme-token test
// is scanned: the failure this guards against is not a wrong line in a known file, it
// is the next download link that reaches for the session token because that used to be
// how it was done.
//
// At the root rather than in src/ because it needs node types, which the app tsconfig
// deliberately does not ship. It is in tsconfig.node.json's include, so it is
// typechecked.
const srcRoot = path.resolve(import.meta.dirname, 'src')

function sourceFiles(dir: string): string[] {
  const out: string[] = []
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      out.push(...sourceFiles(full))
      continue
    }
    if (!/\.tsx?$/.test(entry.name)) continue
    // Tests may name the parameter to assert it is gone.
    if (/\.test\.tsx?$/.test(entry.name)) continue
    out.push(full)
  }
  return out
}

describe('credentials never travel in URLs', () => {
  const files = sourceFiles(srcRoot)

  it('finds the source to scan', () => {
    expect(files.length).toBeGreaterThan(50)
  })

  // The session token is good for thirty days. nginx writes the full request line into
  // its access log with no custom log_format here, so anything in a query string ends
  // up in a plaintext file on a box that also serves over unencrypted HTTP. Downloads
  // and EventSource carry a two-minute ticket instead.
  it('no source file puts a session token in a query parameter', () => {
    const offenders = files.filter((file) => {
      const body = readFileSync(file, 'utf8')
      return body.includes('access_token') || body.includes('withAccessToken')
    })
    expect(offenders.map((f) => path.relative(srcRoot, f))).toEqual([])
  })

  // A URL builder reaching for the token directly is the same mistake wearing a
  // different name. The ticket flow is the only sanctioned path, and it lives in
  // auth-token.ts.
  it('no URL builder reads the session token', () => {
    const offenders = files.filter((file) => {
      if (path.basename(file) === 'auth-token.ts') return false
      const body = readFileSync(file, 'utf8')
      return /Url\s*\([^)]*\)\s*:\s*string\s*\{[\s\S]{0,400}?getToken\s*\(/.test(body)
    })
    expect(offenders.map((f) => path.relative(srcRoot, f))).toEqual([])
  })
})
