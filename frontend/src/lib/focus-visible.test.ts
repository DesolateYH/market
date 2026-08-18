import { describe, expect, it } from 'vitest'

/**
 * A file input hidden with sr-only inside a styled <label> is still what the
 * keyboard focuses — but sr-only puts it in a 1px clipped box, so the ring
 * lands somewhere invisible and the label the user is looking at shows nothing.
 * Tabbing through the portfolios page, focus simply disappeared for one stop.
 *
 * The label has to take the ring on the input's behalf, via focus-within.
 */
const SOURCES = import.meta.glob('../**/*.tsx', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

describe('sr-only file inputs', () => {
  it('let their visible label show the focus ring-3', () => {
    const offenders: string[] = []
    for (const [path, source] of Object.entries(SOURCES)) {
      if (path.endsWith('.test.tsx')) continue
      // Each <label>…</label> that wraps an sr-only input must style focus-within.
      for (const label of source.match(/<label[\s\S]*?<\/label>/g) ?? []) {
        if (!label.includes('sr-only')) continue
        if (!label.includes('focus-within:')) offenders.push(`${path}: ${label.slice(0, 80)}…`)
      }
    }
    expect(offenders).toEqual([])
  })
})
