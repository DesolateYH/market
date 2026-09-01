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
 * A destructive paragraph whose whole content is a local error variable — the
 * shape every hand-written "the request came back with this" line had.
 *
 * `text-destructive` on its own is far broader than this rule: a failed-run
 * label, a delete item in a menu and a negative return all wear the same colour
 * and none of them answers a button.
 */
const HAND_WRITTEN = /<p[^>]*\btext-destructive\b[^>]*>\s*\{[\w$]*(?:[Ee]rror|Err)\}\s*<\/p>/g

/**
 * The other half of the same rule: what react-hook-form hands back when the
 * resolver rejects the values, `{form.formState.errors.base_url.message}`.
 *
 * The line this rule draws is who the paragraph is talking to, not whether it
 * contains a dot. The first version drew it at the dot — "a dotted path is a
 * field of a row in a list" — and a field error is a dotted path that is the
 * exact opposite: the resolver's answer to the 保存 the reader just pressed, the
 * one case role="alert" exists for. Five of them stayed silent for as long as
 * the dot was the test, in the form where 填错 base_url 是最容易犯的错.
 *
 * Still exempt, now for the stated reason rather than for their shape:
 * `sourceResult.error`, `task.error`, `run.error_message` are fields of one row
 * in a list. They report something that happened on its own, nobody is waiting
 * on them with their finger still on a button, and an alert per row is a page
 * that shouts.
 */
const FIELD_ERROR = /<p[^>]*\btext-destructive\b[^>]*>\s*\{[^{}]*\bformState\.errors\b[^{}]*\}\s*<\/p>/g

describe('form errors', () => {
  it('go through the primitive that announces them', () => {
    const offenders: string[] = []
    for (const [path, source] of Object.entries(SOURCES)) {
      if (isTestFile(path) || isFormErrorPrimitive(path)) continue
      for (const rule of [HAND_WRITTEN, FIELD_ERROR]) {
        for (const hit of source.match(rule) ?? []) {
          offenders.push(`${path}: ${hit.trim()} — use <FormError error={…}>`)
        }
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

  it('is actually looking at field errors too, not just at whole-submit ones', () => {
    const wired = Object.entries(SOURCES)
      .filter(([path]) => !isTestFile(path))
      .flatMap(([, source]) => source.match(/<FormError[^>]*\bformState\.errors\b/g) ?? [])
    expect(wired.length).toBeGreaterThan(4)
  })
})
