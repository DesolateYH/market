import { describe, expect, it } from 'vitest'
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
