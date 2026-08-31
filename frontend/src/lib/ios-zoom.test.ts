import { describe, expect, it } from 'vitest'

/**
 * No hand-written text field may be smaller than 16px on a phone.
 *
 * iOS zooms the whole page when a field under 16px takes focus, and it does not
 * zoom back out when the field is blurred: the app is left scaled up with its
 * right edge off-screen until the user pinches it back. The shared `Input`,
 * `Select` and every textarea already carry `max-md:text-base` for exactly this
 * reason — it was fixed by hand once, and then the command palette's own input,
 * the phone holdings filter and the phone rebalance field arrived without it.
 *
 * File inputs are exempt: they are `sr-only` triggers behind a styled label and
 * never take a keyboard.
 *
 * The scan reads the first `className` within 800 characters of each tag rather
 * than parsing JSX. A regex cannot match a whole JSX tag — attribute values
 * contain `>` (`onChange={(e) => …}`) — and in this codebase the class list is
 * always within a few lines of the tag it belongs to.
 */
const SOURCES = import.meta.glob('../**/*.tsx', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

const isTestFile = (path: string) => path.endsWith('.test.tsx')

type Offender = { path: string; classes: string }

function offendersIn(path: string, source: string): Offender[] {
  const found: Offender[] = []
  for (const match of source.matchAll(/<(?:input|textarea)\b/g)) {
    const window = source.slice(match.index, match.index + 800)
    if (/type="file"/.test(window)) continue
    const classes = window.match(/className="([^"]*)"/)?.[1]
    if (!classes) continue
    if (/\btext-sm\b/.test(classes) && !/\bmax-md:text-base\b/.test(classes)) {
      found.push({ path, classes })
    }
  }
  return found
}

describe('hand-written text fields', () => {
  it('are at least 16px on a phone, so focusing one does not zoom the page', () => {
    const offenders = Object.entries(SOURCES)
      .filter(([path]) => !isTestFile(path))
      .flatMap(([path, source]) => offendersIn(path, source))
      .map((o) => `${o.path}: ${o.classes} — add max-md:text-base`)
    expect(offenders).toEqual([])
  })

  it('is actually looking at the fields, not passing on an empty scan', () => {
    const guarded = Object.entries(SOURCES)
      .filter(([path]) => !isTestFile(path))
      .flatMap(([, source]) => source.match(/max-md:text-base/g) ?? [])
    expect(guarded.length).toBeGreaterThan(4)
  })
})
