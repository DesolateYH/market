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
 * The rule used to be enforced by scanning every `<table>` tag for a `min-w-[…]`
 * class. It is now structural instead: DataTable takes the minimum as a required
 * prop, so TypeScript refuses a table that omits it, and the scan below only has
 * to stop a hand-written `<table>` from reopening the hole. That is a stronger
 * guarantee than the class check — a caller could always have written
 * `min-w-[1px]` and satisfied the old scan.
 *
 * import.meta.glob rather than node:fs — the app tsconfig has no @types/node,
 * and one test is not a reason to add it.
 */
const SOURCES = import.meta.glob('../**/*.tsx', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

const isTestFile = (path: string) => path.endsWith('.test.tsx')
/** The primitive is the thing enforcing the rule, not a caller subject to it. */
const isTablePrimitive = (path: string) => path.endsWith('components/ui/table.tsx')

describe('data tables', () => {
  it('go through the primitive that requires a minimum width', () => {
    const offenders: string[] = []
    for (const [path, source] of Object.entries(SOURCES)) {
      if (isTestFile(path) || isTablePrimitive(path)) continue
      for (const tag of source.match(/<table[^>]*>/g) ?? []) {
        offenders.push(`${path}: ${tag} — use <DataTable minWidth={…}> instead`)
      }
    }
    expect(offenders).toEqual([])
  })

  it('is actually looking at the tables, not passing on an empty scan', () => {
    const tables = Object.entries(SOURCES)
      .filter(([path]) => !isTestFile(path) && !isTablePrimitive(path))
      .flatMap(([, source]) => source.match(/<DataTable[\s>]/g) ?? [])
    expect(tables.length).toBeGreaterThan(15)
  })
})

/**
 * The widest thing a phone can show without a sideways swipe.
 *
 * A 390px screen, minus the shell's `px-4`, is 358px; inside a `Card` another
 * 24px each side leaves ~310px. 360 is the generous reading — a table at or
 * under it fits the page even if it would not fit a card.
 */
const PHONE_CONTENT_WIDTH = 360

/**
 * A table too wide for a phone has to have a phone presentation beside it.
 *
 * Every one of them started as a sideways swipe, and in almost every case the
 * column past the right edge was the one the table existed for: 已实现 in the
 * per-code basis, 今日 in the holdings, the whole actions column in 报表运行.
 * They are all rows now (see `src/mobile/`), and this is what stops the next
 * wide table from arriving without one.
 *
 * The check is per file rather than per table: a file that branches on
 * `useIsMobile` somewhere is one whose author thought about a phone, which is
 * the thing worth enforcing mechanically. Whether each individual table is on
 * the right side of that branch is what the page's own tests assert.
 */
describe('tables too wide for a phone', () => {
  const widths = (source: string) =>
    [...source.matchAll(/<DataTable[^>]*minWidth=\{(\d+)\}/g)].map((m) => Number(m[1]))

  it('come with a phone presentation', () => {
    const offenders: string[] = []
    for (const [path, source] of Object.entries(SOURCES)) {
      if (isTestFile(path)) continue
      const wide = widths(source).filter((w) => w > PHONE_CONTENT_WIDTH)
      if (wide.length === 0) continue
      if (source.includes('useIsMobile')) continue
      offenders.push(`${path}: minWidth ${wide.join(', ')} with no useIsMobile branch`)
    }
    expect(offenders).toEqual([])
  })

  it('is actually finding wide tables to check', () => {
    const wide = Object.entries(SOURCES)
      .filter(([path]) => !isTestFile(path))
      .flatMap(([, source]) => widths(source).filter((w) => w > PHONE_CONTENT_WIDTH))
    expect(wide.length).toBeGreaterThan(10)
  })
})
