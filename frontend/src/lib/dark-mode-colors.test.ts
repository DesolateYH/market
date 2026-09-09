import { describe, expect, it } from 'vitest'
import { SOURCES, isTestFile } from './source-scan'
import { classLists } from './class-lists'

/**
 * A fixed palette colour has to say what it becomes in the dark.
 *
 * The theme is CSS variables, so `text-foreground` and `bg-card` follow it for
 * free. A literal like `text-emerald-600` does not: #059669 on the dark theme's
 * near-black background is about 3.4:1, under the 4.5:1 a sentence needs — and
 * every one of the offenders this test was written for was a success or warning
 * message, i.e. the text most worth being able to read.
 *
 * Two exemptions, both principled:
 *
 *   - An opacity suffix (`bg-amber-500/10`) is a tint over whatever is behind
 *     it, so it lands the same way in both themes. That is how the app's warning
 *     panels are built and there is nothing to correct.
 *   - A literal written beside any `dark:` has made the decision explicitly,
 *     which is all this test asks for. Beside, not merely on the same element:
 *     the two arms of a ternary are two different states, and reading the union
 *     of a `cn(...)` call would let `cn(on ? 'bg-red-600 dark:bg-red-400' :
 *     'bg-green-600')` pass on the strength of a counterpart the green half
 *     never gets. That is why this rule reads `segments` and the
 *     backdrop-filter rule, which is about a combination, reads the union.
 *
 * That choice has a cost, and it is the deliberate direction to pay it in: a
 * `dark:` factored out into its own `cn(...)` argument — `cn(ok ?
 * 'text-green-600' : 'text-red-600', 'dark:text-slate-200')` — does reach both
 * arms, and this rule reports both anyway. No such call exists in the app today.
 * Nothing lexical can tell that argument apart from a conditional one without
 * evaluating the expression, so the choice is which way to be wrong: a false
 * alarm stops the suite and is answered by writing the pair together, while a
 * missed one ships a 3.4:1 sentence and says nothing. The loud error is the
 * cheap one.
 *
 * Prefer a theme token over a literal where one fits: an unread dot is
 * `bg-primary`, not `bg-indigo-500`, or it stops following the theme the moment
 * the theme changes.
 *
 * The class lists come from `class-lists.ts`. While this rule read literals only,
 * the pair it was written for — the login log's success and failure colours, in a
 * `Record<K, string>` two lines apart — was outside its scan the whole time.
 */

const PALETTE = 'slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose'
/** Opaque palette utilities only — anything with a `/alpha` suffix is a tint. */
const LITERAL = new RegExp(`(?<!:)\\b(?:bg|text|border|ring|from|to|via|fill|stroke|decoration)-(?:${PALETTE})-\\d{2,3}\\b(?!/)`, 'g')

function offendersIn(source: string): string[] {
  const found: string[] = []
  for (const list of classLists(source)) {
    for (const segment of list.segments) {
      const classes = segment.join(' ')
      if (classes.includes('dark:')) continue
      const literals = classes.match(LITERAL)
      if (literals) found.push(`${literals.join(' ')} — add a dark: variant or use a theme token`)
    }
  }
  return found
}

describe('fixed palette colours', () => {
  it('come with a dark-mode counterpart', () => {
    const offenders: string[] = []
    for (const [path, source] of Object.entries(SOURCES)) {
      if (isTestFile(path)) continue
      for (const offender of offendersIn(source)) offenders.push(`${path}: ${offender}`)
    }
    expect(offenders).toEqual([])
  })

  /**
   * The rule has to be able to fail. A pattern that matches nothing also
   * reports nothing, and the assertion above cannot tell the two apart.
   */
  it('catches a bare literal in each shape a class list comes in', () => {
    expect(offendersIn(`<p className="text-emerald-600" />`)).toHaveLength(1)
    expect(offendersIn(`<p className={cn('px-2', 'text-emerald-600')} />`)).toHaveLength(1)
    expect(offendersIn('<p className={`px-2 ${x} text-emerald-600`} />')).toHaveLength(1)
    expect(offendersIn(`const T: Record<K, string> = { ok: 'text-emerald-600' }`)).toHaveLength(1)
    // The arm without a counterpart, which the union of the call would hide.
    expect(offendersIn(`<p className={cn(on ? 'bg-red-600 dark:bg-red-400' : 'bg-green-600')} />`)).toEqual([
      'bg-green-600 — add a dark: variant or use a theme token',
    ])
  })

  /**
   * The known cost of reading segments, pinned so it reads as a decision rather
   * than as a bug the next person rediscovers. If this shape ever turns up in
   * the app, the answer is to write each colour with its own counterpart.
   */
  it('also reports a shared dark: that was factored into its own argument', () => {
    expect(offendersIn(`<p className={cn(ok ? 'text-green-600' : 'text-red-600', 'dark:text-slate-200')} />`))
      .toEqual([
        'text-green-600 — add a dark: variant or use a theme token',
        'text-red-600 — add a dark: variant or use a theme token',
      ])
  })

  it('leaves alone what it is not about', () => {
    expect(offendersIn(`<p className="text-emerald-600 dark:text-emerald-400" />`)).toEqual([])
    // A tint lands the same way in both themes.
    expect(offendersIn(`<p className="bg-amber-500/10 border-amber-500/40" />`)).toEqual([])
    expect(offendersIn(`<p className="text-foreground bg-card" />`)).toEqual([])
    // A label table is not a class table.
    expect(offendersIn(`const L: Record<K, string> = { ok: '登录成功' }`)).toEqual([])
  })

  it('is actually looking at the class lists, not passing on an empty scan', () => {
    const lists = Object.entries(SOURCES)
      .filter(([path]) => !isTestFile(path))
      .flatMap(([, source]) => classLists(source))
    expect(lists.length).toBeGreaterThan(500)
  })
})
