import { describe, expect, it } from 'vitest'

/**
 * Every checkbox goes through the primitive that gives it a finger-sized row.
 *
 * A browser's default `<input type="checkbox">` is 13×13 CSS pixels with about
 * 16px of hit area. Every button and input in this app grew to `max-md:h-11` for
 * a finger about 9mm across; the checkboxes were missed, and several of them
 * decide something that matters — 启用邮件通知, 启用（这条告警）, 深度分析, and
 * which sections a report template renders. Missing one of those by 15px reads
 * as a tap that did nothing at all.
 *
 * Structural, like the DataTable rule: `CheckboxField` owns the `<label>` so the
 * whole row is the target, and the scan below stops a hand-written
 * `type="checkbox"` from reopening the hole. A caller can still restyle the row
 * through `className` — what it cannot do is skip the primitive.
 *
 * import.meta.glob rather than node:fs — the app tsconfig has no @types/node,
 * and one test is not a reason to add it.
 */
const SOURCES = import.meta.glob('../**/*.tsx', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

const isTestFile = (path: string) => path.endsWith('.test.tsx')
/** The primitive is the thing enforcing the rule, not a caller subject to it. */
const isCheckboxPrimitive = (path: string) => path.endsWith('components/ui/checkbox.tsx')

describe('checkboxes', () => {
  it('go through the primitive that makes the whole row tappable', () => {
    const offenders: string[] = []
    for (const [path, source] of Object.entries(SOURCES)) {
      if (isTestFile(path) || isCheckboxPrimitive(path)) continue
      if (/type="checkbox"/.test(source)) {
        offenders.push(`${path} — use <CheckboxField label={…}> instead`)
      }
    }
    expect(offenders).toEqual([])
  })

  it('is actually looking at the checkboxes, not passing on an empty scan', () => {
    const uses = Object.entries(SOURCES)
      .filter(([path]) => !isTestFile(path))
      .flatMap(([, source]) => source.match(/<CheckboxField[\s>]/g) ?? [])
    expect(uses.length).toBeGreaterThan(12)
  })
})
