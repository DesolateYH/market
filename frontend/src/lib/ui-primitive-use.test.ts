import { describe, expect, it } from 'vitest'

/**
 * Two rules that were each broken in a dozen places at once, so what is worth
 * pinning is the rule rather than the instances.
 *
 * 1. No hand-rolled `<select>`. The app had 25 of them across 8 different class
 *    strings, and 15 had copied Input's base classes while dropping the
 *    `focus-visible:ring-*` half — meaning no visible keyboard focus on any form
 *    select in the app. `components/ui/select.tsx` owns that now.
 * 2. Every page has a page-level heading. Seven pages had none: their title lived
 *    in a `CardTitle`, which renders as a `div`, so those documents had no `<h1>`
 *    at all and a screen-reader's heading list skipped straight to the sections.
 *
 * Scanning the source rather than rendering each page: these are "N places make
 * the same omission" problems, and the next new page should be caught by the rule
 * before anyone thinks to review it. import.meta.glob rather than node:fs — the
 * app tsconfig has no @types/node and one test is not a reason to add it.
 */
const SOURCES = import.meta.glob('../**/*.tsx', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

const isTestFile = (path: string) => path.endsWith('.test.tsx')

/** The one legitimate `<select>`: the primitive itself. */
const SELECT_PRIMITIVE = 'components/ui/select.tsx'

describe('select primitive', () => {
  it('is the only place a raw <select> is written', () => {
    const offenders: string[] = []
    for (const [path, source] of Object.entries(SOURCES)) {
      if (isTestFile(path) || path.endsWith(SELECT_PRIMITIVE)) continue
      for (const tag of source.match(/<select[\s>]/g) ?? []) {
        offenders.push(`${path}: ${tag.trim()}`)
      }
    }
    expect(offenders).toEqual([])
  })

  it('is actually being used, so the rule above is not passing on an empty app', () => {
    const uses = Object.entries(SOURCES)
      .filter(([path]) => !isTestFile(path))
      .flatMap(([, source]) => source.match(/<Select[\s>]/g) ?? [])
    expect(uses.length).toBeGreaterThan(10)
  })
})

describe('page headings', () => {
  // Pages that legitimately have no page title:
  //  - LoginPage is a single centred card and its own screen, with the product
  //    name above the card rather than a page heading.
  //  - NotFoundPage is an EmptyState by design; a 「页面不存在」 heading over a
  //    「页面不存在」 empty state says it twice.
  const NO_TITLE_BY_DESIGN = ['LoginPage.tsx', 'NotFoundPage.tsx']

  it('gives every page either a PageHeader or its own h1', () => {
    const offenders: string[] = []
    for (const [path, source] of Object.entries(SOURCES)) {
      if (isTestFile(path) || !path.includes('/pages/')) continue
      if (NO_TITLE_BY_DESIGN.some((name) => path.endsWith(name))) continue
      if (source.includes('<PageHeader') || source.includes('<h1')) continue
      offenders.push(path)
    }
    expect(offenders).toEqual([])
  })

  it('scans a realistic number of pages', () => {
    const pages = Object.keys(SOURCES).filter((path) => path.includes('/pages/') && !isTestFile(path))
    expect(pages.length).toBeGreaterThan(20)
  })
})
