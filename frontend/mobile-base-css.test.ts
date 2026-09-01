import { readFileSync } from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'

// Same approach as theme-tokens.test.ts: Tailwind v4 keeps everything in CSS, so
// the only way to assert on the app's base layer is to read it as text. These are
// declarations no component test can reach — they apply to the document, and
// jsdom ships no viewport, no touch and no user agent styling to observe them
// through. What they protect against is deletion during a restyle, and reading
// the file catches exactly that.
const css = readFileSync(path.resolve(import.meta.dirname, 'src/index.css'), 'utf8')

describe('the base layer a phone needs', () => {
  /**
   * The WebView paints its own translucent grey box over anything tappable, about
   * 100ms after the touch and for a fixed duration. Every interactive surface in
   * this app already answers a press itself (`active:bg-accent` on rows,
   * `active:scale-90` on the assistant button), so the highlight is a second,
   * later, differently-shaped answer to the same touch — and on a rounded card it
   * is a rectangle.
   */
  it('turns off the WebView tap highlight, since every surface answers a press itself', () => {
    expect(css).toMatch(/-webkit-tap-highlight-color:\s*transparent/)
  })

  /**
   * Android and iOS inflate text when a page is rotated or when a block is wider
   * than the viewport. The app is laid out in rem against a design that assumes
   * the root size, so an inflated paragraph does not reflow gracefully — it
   * overflows the card it is in.
   */
  it('stops the OS inflating text on rotation', () => {
    expect(css).toMatch(/text-size-adjust:\s*100%/)
  })

  /**
   * The phone header is sticky, so the browser's idea of "scrolled into view" is
   * about 3rem too high: focusing a field near the top of a form, or following an
   * in-page anchor, lands it underneath the header. `scroll-padding-top` is the
   * only thing that tells the browser the top of the viewport is not the top of
   * the content, and it has to carry the status-bar inset for the same reason the
   * header does.
   */
  it('keeps a scrolled-to target clear of the sticky phone header', () => {
    expect(css).toMatch(/scroll-padding-top:\s*calc\(3rem \+ var\(--sa-top\)\)/)
  })

  /**
   * Nothing in the app scrolls the document past its own end usefully — there is
   * no pull-to-refresh — so the overscroll glow is a stray animation, and scroll
   * chaining lets a fling inside the assistant drawer drag the page behind it.
   */
  it('does not let a scroll chain out of the surface it started in', () => {
    expect(css).toMatch(/overscroll-behavior:\s*none/)
  })

  /**
   * Reduced motion is a system setting, and on a phone it is one people actually
   * turn on. The app animates on every route change, drawer, sheet and tab press;
   * honouring the setting has to happen once at the base layer, because it can
   * never be remembered at ~200 call sites.
   */
  it('honours the reduced-motion setting for everything at once', () => {
    expect(css).toMatch(/@media\s*\(prefers-reduced-motion:\s*reduce\)/)
  })
})

/**
 * The report is the longest text in the app, and on a phone it is the whole
 * screen. 14px is a desktop reading size, chosen next to a sidebar and a table;
 * there is nothing beside it here.
 *
 * Read out of the CSS for the same reason as the block above: `markdown` is a
 * Tailwind utility applied to a container, so no component test can observe the
 * size the text ends up at — jsdom applies no stylesheet.
 */
describe('the markdown utility on a phone', () => {
  const markdown = css.slice(css.indexOf('@utility markdown'))

  it('reads the body at 16px rather than 14', () => {
    expect(markdown).toMatch(/@apply text-sm leading-relaxed text-foreground max-md:text-base;/)
  })

  /**
   * Every heading moves up with the body. Leaving h3 (text-base) and h4
   * (text-sm) where they were would have put them at or below the phone's body
   * size — which takes the outline off a long report exactly where the reader
   * most needs to skim it.
   */
  it('moves every heading level up with it, so the outline survives', () => {
    for (const [tag, size] of [['h1', 'text-2xl'], ['h2', 'text-xl'], ['h3', 'text-lg'], ['h4', 'text-base']]) {
      const block = markdown.slice(markdown.indexOf(`& ${tag} {`))
      expect(block.slice(0, block.indexOf('}'))).toContain(`max-md:${size}`)
    }
  })
})
