import { describe, expect, it } from 'vitest'
import { SOURCES, isTestFile } from './source-scan'
import { classLists } from './class-lists'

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
 * The scan takes the first class list within 800 characters of each tag rather
 * than parsing JSX. A regex cannot match a whole JSX tag — attribute values
 * contain `>` (`onChange={(e) => …}`) — and in this codebase the class list is
 * always within a few lines of the tag it belongs to.
 *
 * Which class list that is comes from `class-lists.ts`. This rule used to read
 * `className="…"` itself, so the one field in the app whose classes are composed
 * — the shared `Input`, wrapping them in `cn(...)` — was excused for the wrong
 * reason: not because it carries `max-md:text-base`, but because the scan could
 * not read it at all.
 */

type Offender = { path: string; classes: string }

function offendersIn(path: string, source: string): Offender[] {
  const lists = classLists(source)
  const found: Offender[] = []
  for (const match of source.matchAll(/<(?:input|textarea)\b/g)) {
    const window = source.slice(match.index, match.index + 800)
    if (/type="file"/.test(window)) continue
    const list = lists.find((l) => l.index > match.index && l.index < match.index + 800)
    if (!list) continue
    // Per segment, like the dark-mode rule and for the same reason: the 16px is
    // a pairing, and a `max-md:text-base` inside one arm of a ternary does not
    // apply to the other. A field that is 14px in one of its states zooms the
    // page in that state.
    for (const segment of list.segments) {
      const classes = segment.join(' ')
      if (/\btext-sm\b/.test(classes) && !/\bmax-md:text-base\b/.test(classes)) {
        found.push({ path, classes })
      }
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
