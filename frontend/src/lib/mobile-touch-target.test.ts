import { describe, expect, it } from 'vitest'
import { classLists } from './class-lists'
import { productionSources } from './source-scan'

/**
 * The icon button at the right edge of a phone list row is 44px, not 36px.
 *
 * Everything else in the app already grew: the `icon` button variant is
 * `max-md:size-11`, tabs and checkboxes carry `max-md:min-h-11`, and dropdown
 * items just got the same. The hand-written buttons under `src/mobile/` were
 * missed and stayed `size-9` — 36px, against a finger about 9mm across.
 *
 * The 8px matters more here than it sounds, because of where these sit. Each one
 * is flush against the right edge of a row whose whole width is a tap target of
 * its own, and the rows are stacked with no gap: a finger aimed at the last 4px
 * of the box lands on the neighbouring row instead. Four of the seven are
 * delete, and delete on the wrong row is not a mis-tap the reader can undo.
 *
 * Only `src/mobile/` is judged. Those components are rendered behind
 * `useIsMobile()`, which is a `(min-width: 768px)` media query — no desktop ever
 * mounts them, so they say `size-11` outright rather than hiding a phone-only
 * size behind a `max-md:` that can never be false. A component shared with
 * desktop belongs under `components/`, where the `icon` variant already owns
 * this, and where a bare `size-11` would be wrong.
 *
 * The source text comes from `source-scan.ts`, shared by every rule here.
 */

/** Tailwind's 36px box, in the three spellings that produce one. */
const SQUARE_36 = /\bsize-9\b/
const HEIGHT_36 = /\b(?:min-)?h-9\b/
const WIDTH_36 = /\b(?:min-)?w-9\b/

/**
 * Square 36px boxes, one entry per line.
 *
 * Line by line rather than per `className`: the rules that try to pull a class
 * list out of a `className=` site cannot see a `cva` map or a `Record<K, string>`
 * of classes, and a line is the one unit that holds a whole class list whichever
 * of those it is written as.
 *
 * A height alone is not reported. `h-9 w-full` is a short row, not a small
 * target — the thing being ruled out is the finger-sized box, and asking for
 * both axes is what keeps `size-96` and a `w-9` spacer out of the results.
 */
export const findSmallSquareTargets = (source: string) =>
  source
    .split('\n')
    .map((line, i) => ({ line: i + 1, text: line }))
    .filter(({ text }) => SQUARE_36.test(text) || (HEIGHT_36.test(text) && WIDTH_36.test(text)))
    .map(({ line, text }) => `${line}: ${text.trim()}`)

const mobileSources = () => productionSources().filter(([path]) => path.startsWith('../mobile/'))

describe('the icon buttons in the phone-only list rows', () => {
  it('are 44px, not the 36px box every one of them started as', () => {
    const offenders = mobileSources().flatMap(([path, source]) =>
      findSmallSquareTargets(source).map((hit) => `${path}:${hit} — use size-11 (44px)`),
    )
    expect(offenders).toEqual([])
  })

  /**
   * The rule proving itself on a violation it wrote, because an empty result is
   * also what a broken pattern returns. The scan above passes the day someone
   * renames the directory, and this is the only thing that would notice.
   */
  it('catches a 36px box in each spelling that produces one', () => {
    expect(findSmallSquareTargets('<button className="inline-flex size-9 shrink-0" />')).toEqual([
      '1: <button className="inline-flex size-9 shrink-0" />',
    ])
    expect(findSmallSquareTargets('<button className="inline-flex h-9 w-9" />')).toHaveLength(1)
    expect(findSmallSquareTargets('<button className="min-h-9 min-w-9" />')).toHaveLength(1)
    expect(findSmallSquareTargets('const trigger = { base: "size-9 rounded-md" }')).toHaveLength(1)
    expect(findSmallSquareTargets('ok\n<button className="size-9" />\nok')).toEqual([
      '2: <button className="size-9" />',
    ])
  })

  it('leaves alone the classes that only look like one', () => {
    expect(findSmallSquareTargets('<div className="size-96 max-w-96" />')).toEqual([])
    expect(findSmallSquareTargets('<Trash2 className="size-4" />')).toEqual([])
    expect(findSmallSquareTargets('<button className="size-11" />')).toEqual([])
    expect(findSmallSquareTargets('<div className="h-9 w-full" />')).toEqual([])
    expect(findSmallSquareTargets('<div className="w-9 shrink-0" />')).toEqual([])
  })

  it('is reading the phone components, not an empty file set', () => {
    expect(mobileSources().length).toBeGreaterThan(20)
  })
})

/**
 * The 36px box the rule above cannot see, because it lives outside `src/mobile/`.
 *
 * The phone header is not built from phone-only components. It is the `isMobile`
 * branch of `layouts/AppLayout.tsx`, and the controls in it — the search icon,
 * `NotificationBell`, the account menu — are the same modules the desktop header
 * mounts. Three of them were still 36px, sitting in a row whose gap is
 * `gap-0.5`: two pixels between two targets each eight pixels short. The
 * `CommandPalette` close button is worse, because it exists *only* on the phone
 * (`isMobile ? … : null`) and was written 36px anyway, and `ThemeToggle` is a
 * 36px target on `mobile/MorePage.tsx` as well as on the desktop settings page.
 *
 * So the directory is the wrong boundary for this. `src/mobile/` says where a
 * component is *filed*, not where it is *rendered*, and the phone shell reaches
 * outside it constantly.
 *
 * Judged as a shape, not as a semantic: any 36px square in a shared file must
 * say what it becomes below `md`. That over-reports — `BreadcrumbEllipsis` is
 * `aria-hidden` and nobody taps it. Over-reporting costs one `max-md:` token on
 * a presentational span; under-reporting ships a 36px control to a fingertip,
 * and the whole point of a rule like this is that nobody re-derives the
 * distinction by eye at review time.
 *
 * `max-md:` and not a bare `size-11`, which is the opposite of the rule above:
 * these files are mounted by a desktop too, and 44px on a mouse pointer is
 * wasted header.
 *
 * Two things this reads that the rule above does not, both of which it got
 * wrong first:
 *
 *   - **Class lists, not lines.** A line is fine for *finding* a box, because
 *     the box is one token. It is not fine for deciding whether that box grew,
 *     because the grow token then only has to be somewhere on the line — the
 *     icon *inside* the button (`<button className="h-9 w-9"><X
 *     className="max-md:size-11"/></button>`) silently excuses its own parent.
 *     A pairing is judged inside one written literal, which is what `segments`
 *     is for; the rules about `dark:` and about iOS zoom read it the same way,
 *     and for the same reason.
 *   - **Both axes.** `size-11` sets width and height; `max-md:h-11` sets one.
 *     `h-9 w-9 max-md:h-11` is a 36×44 control, and dropping one half of a pair
 *     is the natural slip, so a height grow alone is not an answer.
 *
 * The cost of judging a literal rather than a line is a factored-out counterpart:
 * `cn('h-9 w-9', 'max-md:size-11')` is reported even though it is correct. That
 * is the same trade the `dark:` rule makes and is resolved the same way — write
 * the pairing in one literal. The alternative, accepting any token anywhere
 * nearby, is what shipped the 36×44 control above.
 *
 * Still not covered, and each one costs something:
 *
 *   - A `cva` map (`components/ui/button-variants.ts`), which no class-list rule
 *     here can read.
 *   - A box whose width is implicit. `inline-flex h-9 … px-2` around a `size-6`
 *     icon is 40×36 and carries no width token, so `is36` is false and this rule
 *     says nothing. Two live instances: the account menu's trigger, and the
 *     screenshot label in `components/assistant/AssistantDrawer.tsx`, which
 *     `AppLayout` mounts unconditionally.
 *
 *     The account trigger is pinned instead by naming it directly in
 *     `layouts/AppLayout.test.tsx` — the phone header is rendered, the three
 *     controls are found by their accessible names, and each is asserted to
 *     carry `max-md:size-11`. That is still a token check, not a measurement:
 *     jsdom has no layout engine and builds no box. What it catches is the
 *     control being dropped from the phone header, renamed, or shipped without
 *     the token; what it does not catch is a later class in the same list
 *     overriding the one it found. The drawer's label is not covered at all.
 *
 * Two of the tokens this rule required cannot fire today: `AssistantTrigger` is
 * mounted only by the ≥768px header, and `BreadcrumbEllipsis` is exported and
 * never used. Kept anyway — the rule is about the shape a shared file is allowed
 * to contain, and the day either one moves into the phone branch is exactly the
 * day nobody would re-check it.
 */
const GROWS_TALL = /^max-md:(?:size|min-h|h)-11$/
const GROWS_WIDE = /^max-md:(?:size|min-w|w)-11$/
const IS_SQUARE_36 = /^size-9$/
const IS_TALL_36 = /^(?:min-)?h-9$/
const IS_WIDE_36 = /^(?:min-)?w-9$/

const has = (segment: string[], token: RegExp) => segment.some((t) => token.test(t))

const is36 = (segment: string[]) =>
  has(segment, IS_SQUARE_36) || (has(segment, IS_TALL_36) && has(segment, IS_WIDE_36))

const growsOnPhone = (segment: string[]) => has(segment, GROWS_TALL) && has(segment, GROWS_WIDE)

const lineOf = (source: string, index: number) => source.slice(0, index).split('\n').length

/** A 36px square, written in one literal, that does not grow on both axes below md. */
export const findUngrownSquareTargets = (source: string) =>
  classLists(source).flatMap((list) =>
    list.segments
      .filter((segment) => is36(segment) && !growsOnPhone(segment))
      .map((segment) => `${lineOf(source, list.index)}: ${segment.join(' ')}`),
  )

const sharedSources = () => productionSources().filter(([path]) => !path.startsWith('../mobile/'))

describe('the 36px boxes in the components the phone shares with the desktop', () => {
  it('each declare the size they take below md, on both axes', () => {
    const offenders = sharedSources().flatMap(([path, source]) =>
      findUngrownSquareTargets(source).map((hit) => `${path}:${hit} — add max-md:size-11 (44px)`),
    )
    expect(offenders).toEqual([])
  })

  it('catches a 36px box that grew nowhere, in each spelling and each class-list shape', () => {
    expect(findUngrownSquareTargets('<button className="inline-flex size-9" />')).toEqual([
      '1: inline-flex size-9',
    ])
    expect(findUngrownSquareTargets('<a className="h-9 w-9 rounded-md" />')).toHaveLength(1)
    expect(findUngrownSquareTargets('<div className="min-h-9 min-w-9" />')).toHaveLength(1)
    expect(findUngrownSquareTargets('<span className={cn("flex h-9 w-9", className)} />')).toHaveLength(1)
    expect(findUngrownSquareTargets('const T: Record<Size, string> = { sm: "size-9 rounded-md" }')).toHaveLength(1)
    expect(findUngrownSquareTargets('ok\nok\n<button className="size-9" />')).toEqual(['3: size-9'])
  })

  it('leaves alone a 36px box that grows on both axes, in each spelling', () => {
    expect(findUngrownSquareTargets('<button className="size-9 max-md:size-11" />')).toEqual([])
    expect(findUngrownSquareTargets('<a className="h-9 w-9 max-md:h-11 max-md:w-11" />')).toEqual([])
    expect(findUngrownSquareTargets('<div className="min-h-9 min-w-9 max-md:min-h-11 max-md:min-w-11" />')).toEqual([])
    expect(findUngrownSquareTargets('<div className="h-9 w-9 max-md:h-11 max-md:min-w-11" />')).toEqual([])
  })

  /** Half a pair is the natural slip, and it ships a 36×44 control. */
  it('is not satisfied by a grow on one axis only', () => {
    expect(findUngrownSquareTargets('<a className="h-9 w-9 max-md:h-11 rounded-md" />')).toHaveLength(1)
    expect(findUngrownSquareTargets('<a className="h-9 w-9 max-md:w-11 rounded-md" />')).toHaveLength(1)
  })

  /** A phone size that is not 44px is not an answer either. */
  it('is not satisfied by any max-md: token at all', () => {
    expect(findUngrownSquareTargets('<button className="size-9 max-md:size-10" />')).toHaveLength(1)
    expect(findUngrownSquareTargets('<button className="size-9 max-md:text-base" />')).toHaveLength(1)
  })

  /** The token has to belong to the box, not to something else on the line. */
  it('is not satisfied by a grow token that belongs to a child', () => {
    expect(
      findUngrownSquareTargets('<button className="h-9 w-9"><X className="max-md:size-11" /></button>'),
    ).toHaveLength(1)
    expect(
      findUngrownSquareTargets("const T: Record<Size, string> = { sm: 'size-9', lg: 'max-md:size-11' }"),
    ).toHaveLength(1)
  })

  /**
   * The segments-not-union case, which is the whole reason this reads
   * `list.segments` rather than `list.tokens`. Both of these are ONE class list
   * — one `className=`, one element — so a union sees the grow token and excuses
   * the box. The first is the documented false positive: a correct pairing,
   * reported because it was factored across two arguments. The second is the bug
   * the union would hide: a ternary arm that did not grow, excused by the arm
   * that did.
   */
  it('judges each literal on its own, not the union of the call', () => {
    expect(findUngrownSquareTargets(`<button className={cn('h-9 w-9', 'max-md:size-11')} />`)).toHaveLength(1)
    expect(
      findUngrownSquareTargets(`<button className={cn(on ? 'h-9 w-9' : 'size-11', 'max-md:size-11')} />`),
    ).toHaveLength(1)
  })

  /**
   * The grow token is one whole class, not a substring of one. Both of these
   * carry the letters but neither produces a 44px box below `md`: the first only
   * applies on hover, the second is 440px.
   */
  it('is not satisfied by a token that merely contains the grow class', () => {
    expect(findUngrownSquareTargets('<button className="h-9 w-9 hover:max-md:size-11" />')).toHaveLength(1)
    expect(findUngrownSquareTargets('<button className="size-9 max-md:size-110" />')).toHaveLength(1)
  })

  it('is reading the shared components, not an empty file set', () => {
    expect(sharedSources().length).toBeGreaterThan(100)
  })
})
