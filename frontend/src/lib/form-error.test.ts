import { describe, expect, it } from 'vitest'

/**
 * Every "why the submit failed" line goes through the primitive that announces
 * it.
 *
 * Sixteen surfaces wrote this by hand, twelve of them as a bare paragraph with
 * no role. Pressing 保存 and hearing nothing is the same experience as a button
 * that does not work, and it is worst on a phone, where the reader is being
 * spoken to rather than scanning the page for a red line.
 *
 * The rule is structural like the DataTable and CheckboxField ones: the styling
 * is still the caller's through className — what a caller cannot do is skip the
 * live region.
 *
 * import.meta.glob rather than node:fs — the app tsconfig has no @types/node,
 * and one test is not a reason to add it.
 */
const SOURCES = import.meta.glob('../**/*.tsx', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

const isTestFile = (path: string) => path.endsWith('.test.tsx')
/** The primitive is the thing enforcing the rule, not a caller subject to it. */
const isFormErrorPrimitive = (path: string) => path.endsWith('components/ui/form-error.tsx')

/**
 * Specifically a destructive paragraph whose whole content is a local error
 * variable — the shape every hand-written submit error had. Two narrowings, both
 * deliberate. `text-destructive` on its own is far broader than this rule: a
 * failed-run label, a delete item in a menu and a negative return all wear the
 * same colour and none of them answers a button. And a dotted path
 * (`sourceResult.error`, `task.error`) is a field of a row in a list — describing
 * something that happened, not announcing something the reader just caused, and
 * an alert per row would be a page that shouts.
 */
const HAND_WRITTEN = /<p[^>]*\btext-destructive\b[^>]*>\s*\{[\w$]*(?:[Ee]rror|Err)\}\s*<\/p>/g

describe('form errors', () => {
  it('go through the primitive that announces them', () => {
    const offenders: string[] = []
    for (const [path, source] of Object.entries(SOURCES)) {
      if (isTestFile(path) || isFormErrorPrimitive(path)) continue
      const hits = source.match(HAND_WRITTEN) ?? []
      if (hits.length > 0) {
        offenders.push(`${path} — ${hits.length} hand-written destructive line(s); use <FormError error={…}>`)
      }
    }
    expect(offenders).toEqual([])
  })

  it('is actually looking at the forms, not passing on an empty scan', () => {
    const uses = Object.entries(SOURCES)
      .filter(([path]) => !isTestFile(path))
      .flatMap(([, source]) => source.match(/<FormError[\s/>]/g) ?? [])
    expect(uses.length).toBeGreaterThan(12)
  })
})
