import { describe, expect, it } from 'vitest'
import { classLists } from './class-lists'

/**
 * The class-list extractor four UI guards read through, tested on its own.
 *
 * Each of those rules used to carry its own copy of a literal-only pattern, so
 * all four were blind to the same two things at once: the 108 `cn(...)` call
 * sites, and every `Record<K, string>` table of classes. A guard that cannot see
 * the call it was written about does not fail — it reports nothing and reads as
 * green, which is worse than not having the guard, because the suite says the
 * rule is being enforced.
 *
 * Now that the extraction is one function, it is the single thing that has to be
 * right, and the four scans can no longer each pass for their own reasons. Hence
 * these unit tests: they are the only place the extraction itself is checked
 * against source shapes that do not appear in this repo yet.
 */

const tokensOf = (source: string) => classLists(source).map((list) => list.tokens)

describe('class lists in a source file', () => {
  it('come out of a plain literal attribute, whichever quote it uses', () => {
    expect(tokensOf('<div className="flex gap-2" />')).toEqual([['flex', 'gap-2']])
    expect(tokensOf("<div className={'flex gap-2'} />")).toEqual([['flex', 'gap-2']])
    expect(tokensOf('<div className={`flex gap-2`} />')).toEqual([['flex', 'gap-2']])
  })

  /**
   * One element is one list, not one list per argument. The `dark:` counterpart
   * of a colour is routinely in a different argument from the colour itself, and
   * `fixed` in one argument with a backdrop filter in another is the exact bug
   * the backdrop rule exists for — both only work if the arguments are unioned.
   */
  it('are unioned across a cn() call, ignoring everything that is not a literal', () => {
    expect(tokensOf("<div className={cn('flex gap-2', active && 'font-bold', className)} />")).toEqual([
      ['flex', 'gap-2', 'font-bold'],
    ])
    expect(tokensOf("<nav className={cn('fixed bottom-0', scrolled && 'backdrop-blur-xl')} />")).toEqual([
      ['fixed', 'bottom-0', 'backdrop-blur-xl'],
    ])
  })

  it('keep the literal half of a template and drop the interpolation', () => {
    expect(tokensOf('<td className={`px-4 py-2 ${TYPE_CLASS[e.eventType]}`}>')).toEqual([['px-4', 'py-2']])
  })

  it('take every branch of a nested ternary, at any depth', () => {
    expect(tokensOf("<div className={a ? 'p-1' : b ? 'p-2' : 'p-3'} />")).toEqual([['p-1', 'p-2', 'p-3']])
    expect(tokensOf("<div className={cn('base', a ? 'p-1' : `p-2 ${x ? 'p-3' : ''}`)} />")).toEqual([
      ['base', 'p-1', 'p-2', 'p-3'],
    ])
  })

  /**
   * A comment inside the call is not applied to anything. Blanking them also
   * keeps an apostrophe in prose ("it's") from opening a string literal and
   * swallowing the rest of the argument list.
   */
  it('do not pick up classes named in a comment inside the call', () => {
    expect(tokensOf("<div className={cn('flex', /* 'hidden' */ 'gap-2')} />")).toEqual([['flex', 'gap-2']])
    expect(tokensOf("<div className={cn(\n  // it's not 'p-4' any more\n  'flex',\n)} />")).toEqual([['flex']])
  })

  /**
   * Each entry is judged alone, or a sibling that got its `dark:` pairing right
   * would excuse the one that did not — which is how the login log's green/red
   * pair stayed invisible while sitting two lines apart.
   */
  it('come out of a Record<K, string> class table, one list per entry', () => {
    const source = [
      'const TYPE_CLASS: Record<LoginEventType, string> = {',
      "  login_success: 'text-green-600',",
      "  login_failure: 'text-red-600 dark:text-red-400',",
      '}',
    ].join('\n')
    expect(tokensOf(source)).toEqual([['text-green-600'], ['text-red-600', 'dark:text-red-400']])
  })

  /**
   * The tables that carry labels rather than classes outnumber the ones that
   * carry classes, and a label read as a class list is a violation reported
   * against a string no browser ever sees.
   */
  it('leave a Record<K, string> of labels alone', () => {
    const source = [
      'const TYPE_LABEL: Record<LoginEventType, string> = {',
      "  login_success: '登录成功',",
      "  logout: 'Signed out',",
      '}',
      "const headers: Record<string, string> = { 'Content-Type': 'application/json' }",
    ].join('\n')
    expect(tokensOf(source)).toEqual([])
  })

  it('drop an attribute that carries no class at all', () => {
    expect(tokensOf('<div className={isMobile ? undefined : sizing} />')).toEqual([])
  })

  /** The zoom rule pairs a list with the tag it belongs to by source offset. */
  /**
   * The union is for combinations, the segments are for pairings — a colour and
   * its `dark:` counterpart are written together, and the other arm of a ternary
   * is a different element state that excuses nothing.
   */
  it('keep the literal each class was written in, as well as the union', () => {
    const [list] = classLists(`<p className={cn(on ? 'bg-red-600 dark:bg-red-400' : 'bg-green-600', 'px-2')} />`)
    expect(list.tokens).toEqual(['bg-red-600', 'dark:bg-red-400', 'bg-green-600', 'px-2'])
    expect(list.segments).toEqual([['bg-red-600', 'dark:bg-red-400'], ['bg-green-600'], ['px-2']])
  })

  // `Partial<…>` closes with a second `>`, and `satisfies` puts a clause before
  // the `=`; both used to slip past the anchor and hide the whole table.
  it('find a class table behind a Partial<> or a satisfies clause', () => {
    const wrapped = classLists(`const T: Partial<Record<K, string>> = { ok: 'text-emerald-600' }`)
    expect(wrapped.map((l) => l.classes)).toEqual(['text-emerald-600'])
    const satisfied = classLists(`const T: Record<K, string> satisfies Styles = { ok: 'text-emerald-600' }`)
    expect(satisfied.map((l) => l.classes)).toEqual(['text-emerald-600'])
  })

  /**
   * A `Record<K, string>` that is a field type, not an assignment. Widening the
   * gap before the `=` to "anything" made this anchor here and run through the
   * closing brace to the next real table, collecting whatever it passed.
   */
  it('do not anchor on a Record<K, string> that is only a field type', () => {
    const source = [
      `interface Styles { table: Record<K, string>; ghost: 'ghost-label-not-a-class' }`,
      `const T: Record<K, string> = { ok: 'text-emerald-600' }`,
    ].join('\n')
    expect(classLists(source).map((l) => l.classes)).toEqual(['text-emerald-600'])
  })

  it('report where in the source they were found', () => {
    const source = '<input type="text" className="text-sm" />'
    const [list] = classLists(source)
    expect(source.slice(list.index)).toMatch(/^className="text-sm"/)
    expect(list.classes).toBe('text-sm')
  })
})
