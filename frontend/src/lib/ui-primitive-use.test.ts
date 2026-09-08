import { describe, expect, it } from 'vitest'
import { SOURCES, isTestFile } from './source-scan'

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
 * before anyone thinks to review it. The source text comes from
 * `source-scan.ts`, shared by every rule here.
 */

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

describe('confirmation dialogs', () => {
  /**
   * Rule 3: no native modal. Fifteen destructive actions used window.confirm and
   * one used window.prompt. They are blocking, unstyled, limited to a single
   * paragraph of plain text, and suppressed by browsers when called after an
   * await — which turns "ask first" into "just do it" with no visible symptom.
   * `components/ui/dialog.tsx` owns confirmation now.
   */
  const DIALOG_PRIMITIVE = 'components/ui/dialog.tsx'
  // `confirm(` without a preceding dot or letter is the bare global call; the
  // hook's own `confirm({...})` reads the same, so options-object calls are the
  // shape allowed through.
  const NATIVE_MODAL = /(?<![\w.])(?:window\.)?(confirm|alert|prompt)\s*\(\s*(?!\{)/g

  it('never falls back to a native modal', () => {
    const offenders: string[] = []
    for (const [path, source] of Object.entries(SOURCES)) {
      if (isTestFile(path) || path.endsWith(DIALOG_PRIMITIVE)) continue
      for (const call of source.match(NATIVE_MODAL) ?? []) {
        offenders.push(`${path}: ${call.trim()}`)
      }
    }
    expect(offenders).toEqual([])
  })

  it('is actually being used, so the rule above is not passing on an app with no confirmations', () => {
    const uses = Object.entries(SOURCES)
      .filter(([path]) => !isTestFile(path))
      .flatMap(([, source]) => source.match(/useConfirm\(\)/g) ?? [])
    expect(uses.length).toBeGreaterThan(8)
  })
})

describe('page headings', () => {
  // Pages that legitimately have no page title:
  //  - LoginPage is a single centred card and its own screen, with the product
  //    name above the card rather than a page heading.
  //  - NotFoundPage is an EmptyState by design; a 「页面不存在」 heading over a
  //    「页面不存在」 empty state says it twice.
  const NO_TITLE_BY_DESIGN = ['LoginPage.tsx', 'NotFoundPage.tsx']

  /**
   * A page is a component, not everything filed under `pages/`. The rule asks
   * for a heading in the rendered output, which a JSX-free module — a column
   * table, a set of labels, the co-location pattern already used in
   * `components/` and `mobile/` — cannot have.
   */
  const isPageComponent = (path: string) => path.includes('/pages/') && path.endsWith('.tsx')

  it('gives every page either a PageHeader or its own h1', () => {
    const offenders: string[] = []
    for (const [path, source] of Object.entries(SOURCES)) {
      if (isTestFile(path) || !isPageComponent(path)) continue
      if (NO_TITLE_BY_DESIGN.some((name) => path.endsWith(name))) continue
      if (source.includes('<PageHeader') || source.includes('<h1')) continue
      offenders.push(path)
    }
    expect(offenders).toEqual([])
  })

  it('asks only components for a heading, not the helpers filed beside them', () => {
    expect(isPageComponent('../pages/ReportsPage.tsx')).toBe(true)
    expect(isPageComponent('../pages/report-columns.ts')).toBe(false)
    expect(isPageComponent('../mobile/AdminLists.tsx')).toBe(false)
  })

  it('scans a realistic number of pages', () => {
    const pages = Object.keys(SOURCES).filter((path) => isPageComponent(path) && !isTestFile(path))
    expect(pages.length).toBeGreaterThan(20)
  })
})

describe('empty states', () => {
  /**
   * Rule 4: an empty placeholder has to say what is empty. Four dashboard cards
   * each rendered a bare 「暂无」, so scanning the page you could not tell whether
   * that meant "nothing has happened", "nothing is configured" or "the feature is
   * off" — three states with different next actions. EmptyState and InlineEmpty
   * both require a title/hint, so the rule is simply: no bare one.
   */
  const BARE_PLACEHOLDER = /[>{]\s*暂无\s*[<}]/g

  it('never renders a bare 暂无 with nothing after it', () => {
    const offenders: string[] = []
    for (const [path, source] of Object.entries(SOURCES)) {
      if (isTestFile(path)) continue
      for (const hit of source.match(BARE_PLACEHOLDER) ?? []) {
        offenders.push(`${path}: ${hit.trim()}`)
      }
    }
    expect(offenders).toEqual([])
  })

  it('is actually being used, so the rule above is not passing on an app with no lists', () => {
    const uses = Object.entries(SOURCES)
      .filter(([path]) => !isTestFile(path))
      .flatMap(([, source]) => source.match(/<(EmptyState|InlineEmpty)[\s>]/g) ?? [])
    expect(uses.length).toBeGreaterThan(15)
  })
})

describe('error states', () => {
  /**
   * Rule 5: a failure has to say why. The backend writes its messages for this
   * audience — "组合不存在", "行情数据源暂时不可用，请稍后重试" — and 25 of the 32
   * `<ErrorState>` call sites passed nothing, so all of that was thrown away and
   * the user got 「加载失败」 plus a retry button. The toast that carried the
   * reason is gone by the time the page is read, and a reload never raises it
   * again.
   *
   * Passing the error also decides whether 重试 is offered at all: a 404 answers
   * the same way however many times it is asked.
   */
  const ERROR_STATE = /<ErrorState\b[^>]*>?/g

  it('always hands ErrorState the failure it is reporting', () => {
    const offenders: string[] = []
    for (const [path, source] of Object.entries(SOURCES)) {
      if (isTestFile(path)) continue
      for (const usage of source.match(ERROR_STATE) ?? []) {
        if (usage.includes('error=')) continue
        offenders.push(`${path}: ${usage.trim()}`)
      }
    }
    expect(offenders).toEqual([])
  })

  it('is actually being used, so the rule above is not passing on an app with no error states', () => {
    const uses = Object.entries(SOURCES)
      .filter(([path]) => !isTestFile(path))
      .flatMap(([, source]) => source.match(ERROR_STATE) ?? [])
    expect(uses.length).toBeGreaterThan(25)
  })
})
