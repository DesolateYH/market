import { describe, expect, it } from 'vitest'
import { SOURCES, isTestFile, productionSources } from './source-scan'

/**
 * The scan surface itself is worth a test, because nine guards trusted it.
 *
 * Every mechanical UI rule in this directory globbed `*.tsx` only, so none of
 * them could see a plain module — and the things they read the source for are
 * not all JSX. A `confirm(` call, a hand-written `<select`, a bare 「暂无」, a
 * token in a URL: all of those can be written in a `.ts` file, and eight of the
 * nine rules would have looked straight past it.
 *
 * What this does not fix: the rules that pull class lists out of `className=`
 * sites still cannot judge a `cva` map or a `Record<K, string>` of classes. The
 * files are in scope now; the extraction is the part that has to catch up.
 */
describe('the source set the UI guards scan', () => {
  it('includes the plain modules, not only the components', () => {
    expect(Object.keys(SOURCES)).toContain('../components/ui/button-variants.ts')
    expect(Object.keys(SOURCES)).toContain('./severity.ts')
    expect(Object.keys(SOURCES)).toContain('../components/ui/button.tsx')
  })

  /**
   * A guard's own example of what it forbids is not a violation. That was free
   * while only `.tsx` was in scope; a `.test.ts` carries the literals its own
   * pattern is written against.
   *
   * `src/test/` is not excused. It is the harness, but it is also real code: the
   * session-token rule scanned it before this module existed, and excusing it
   * would have quietly given back that coverage.
   */
  it('treats a guard .test.ts as the guard, and everything else as source', () => {
    expect(isTestFile('./checkbox-target.test.ts')).toBe(true)
    expect(isTestFile('../mobile/HoldingList.test.tsx')).toBe(true)
    expect(isTestFile('./api.ts')).toBe(false)
    expect(isTestFile('../mobile/HoldingList.tsx')).toBe(false)
    expect(isTestFile('../test/viewport.ts')).toBe(false)
  })

  it('keeps the test harness in scope, the way the token rule had it', () => {
    expect(Object.keys(SOURCES)).toContain('../test/viewport.ts')
    expect(productionSources().map(([path]) => path)).toContain('../test/viewport.ts')
  })

  /**
   * One declaration, or the next guard gets its own narrower one. This test is
   * excused because the assertion has to name the thing it looks for; the module
   * itself needs no excusing — Vite leaves the globbing module out of its own
   * results, which is also why nothing here judges `source-scan.ts`.
   */
  it('is the only place the scan surface is declared', () => {
    const declaring = Object.entries(SOURCES)
      .filter(([path]) => path !== './source-scan.test.ts')
      .filter(([, source]) => source.includes('import.meta.glob'))
      .map(([path]) => path)
    expect(declaring).toEqual([])
    expect(Object.keys(SOURCES)).not.toContain('./source-scan.ts')
  })
})
