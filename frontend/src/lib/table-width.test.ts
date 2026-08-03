import { describe, expect, it } from 'vitest'

/**
 * Every data table needs its own minimum width.
 *
 * table-layout is auto at width:100%, so a container narrower than the natural
 * table width does not scroll — the browser squeezes each column down to its
 * min-content first, and the min-content of a Chinese string is one glyph. On a
 * 375px phone that turned 「易方达蓝筹精选混合」 into nine stacked characters and
 * a 180px-tall row; on the alert events page the horizontal scrollbar never
 * appeared at all, because the crushed table still "fit".
 *
 * Asserted by scanning the source rather than page by page: nine tables all had
 * the same omission, so what is worth pinning is the rule, not nine instances.
 * import.meta.glob rather than node:fs — the app tsconfig has no @types/node,
 * and one test is not a reason to add it.
 */
const SOURCES = import.meta.glob('../**/*.tsx', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

// Tables currently being rewritten elsewhere; fix and remove these entries.
const PENDING = [
  'PortfolioDetailPage.tsx',
  'PortfolioHistoryPage.tsx',
  'ScheduleDetailPage.tsx',
]

const isTestFile = (path: string) => path.endsWith('.test.tsx')
const isPending = (path: string) => PENDING.some((p) => path.endsWith(p))

describe('data tables', () => {
  it('give every table a minimum width so a narrow screen scrolls it', () => {
    const offenders: string[] = []
    for (const [path, source] of Object.entries(SOURCES)) {
      if (isTestFile(path) || isPending(path)) continue
      for (const tag of source.match(/<table[^>]*>/g) ?? []) {
        if (!tag.includes('min-w-[')) offenders.push(`${path}: ${tag}`)
      }
    }
    expect(offenders).toEqual([])
  })

  it('is actually looking at the tables, not passing on an empty scan', () => {
    const tables = Object.entries(SOURCES)
      .filter(([path]) => !isTestFile(path))
      .flatMap(([, source]) => source.match(/<table[^>]*>/g) ?? [])
    expect(tables.length).toBeGreaterThan(5)
  })
})
