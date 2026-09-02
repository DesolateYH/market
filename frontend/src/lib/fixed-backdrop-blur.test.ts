import { describe, expect, it } from 'vitest'

/**
 * Nothing pinned with `fixed` may also carry a backdrop filter.
 *
 * `backdrop-filter` promotes an element to its own composited layer whose paint
 * is sampled from whatever is behind it — so the layer has to be re-rasterised
 * every time the content underneath moves. Android's WebView does not always do
 * that when the scroll offset jumps programmatically rather than under a finger,
 * and the layer is then left holding nothing at all.
 *
 * That is exactly the situation on every tab press in the phone shell: tapping
 * `BottomNav` navigates, `ScrollRestoration` calls `window.scrollTo(0, 0)` in a
 * layout effect, and the bar — `fixed bottom-0` with `backdrop-blur-xl` — went
 * blank. The whole bar, the raised assistant button included, because they are
 * one layer. Any real scroll afterwards invalidated it and brought it back,
 * which is what made it read as a flicker rather than as a bug.
 *
 * A `sticky` header is not the same case: it is painted with the scroller it
 * lives in rather than as a viewport-anchored layer of its own.
 *
 * The way out is an opaque background. The frost was never legible behind a 56px
 * bar full of icons anyway, and a bar that is sometimes not there costs more than
 * the effect is worth.
 */
const SOURCES = import.meta.glob('../**/*.tsx', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

/** Same shape the other class-list scanners in this directory read. */
const CLASS_LIST = /className=(?:"([^"]*)"|\{[`'"]([^`'"]*)[`'"]\})/gs

const isTestFile = (path: string) => path.endsWith('.test.tsx')
const tokensOf = (list: string) => list.split(/\s+/).filter(Boolean)
const bare = (token: string) => token.replace(/^(?:[a-z-]+:)+/, '')

describe('viewport-pinned surfaces', () => {
  it('do not ask the WebView for a backdrop filter it drops on a scripted scroll', () => {
    const offenders: string[] = []
    for (const [path, source] of Object.entries(SOURCES)) {
      if (isTestFile(path)) continue
      for (const match of source.matchAll(CLASS_LIST)) {
        const tokens = tokensOf(match[1] ?? match[2] ?? '').map(bare)
        if (!tokens.includes('fixed')) continue
        const filters = tokens.filter((t) => t.startsWith('backdrop-'))
        if (filters.length > 0) {
          offenders.push(`${path}: fixed + ${filters.join(' ')} — use an opaque background instead`)
        }
      }
    }
    expect(offenders).toEqual([])
  })

  it('is actually looking at the pinned elements, not passing on an empty scan', () => {
    const pinned = Object.entries(SOURCES)
      .filter(([path]) => !isTestFile(path))
      .flatMap(([, source]) => [...source.matchAll(CLASS_LIST)])
      .filter((match) => tokensOf(match[1] ?? match[2] ?? '').map(bare).includes('fixed'))
    expect(pinned.length).toBeGreaterThan(3)
  })
})
