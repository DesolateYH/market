import * as React from 'react'

const MOBILE_BREAKPOINT = 768

/**
 * The stylesheet's own predicate, so the shell and the CSS cannot disagree.
 *
 * Tailwind compiles `md:` to `@media (width>=48rem)` and `max-md:` to `not all
 * and (width>=48rem)` — check the built CSS, it is there once. `min-width: 768px`
 * is that same inclusive question in the syntax every engine has always
 * understood, and `max-md:` is its negation.
 *
 * Not `(max-width: 767px)`: a viewport is not always an integer. At 125% zoom a
 * 959px window is a 767.2px viewport, which is under the breakpoint — the CSS
 * agrees — but over 767, so a `max-width: 767px` query would answer desktop.
 */
const DESKTOP = `(min-width: ${MOBILE_BREAKPOINT}px)`

/**
 * useIsMobile reports whether the viewport is below the shell's breakpoint.
 *
 * Adapted from shadcn/ui: upstream starts at `undefined` and assigns the real
 * value inside the effect, which renders once with the wrong answer and then
 * again with the right one — the sidebar visibly flips on mount, and React 19's
 * lint rule flags the synchronous setState. Reading the query in the lazy
 * initializer is correct on the first render; the listener then only handles
 * actual viewport changes.
 *
 * The query is also what the value is read from. It used to subscribe to a media
 * query and then answer from `window.innerWidth`, which is a coarser
 * measurement: `innerWidth` is rounded to a whole pixel and a viewport is not.
 * A 767.8px viewport — an ordinary consequence of zooming — reports 768, so
 * `innerWidth < 768` said desktop while the stylesheet, whose breakpoint is
 * `width < 48rem`, said phone. And since the query itself already matched, no
 * `change` event was coming to settle it.
 *
 * What that looked like: the desktop shell, sidebar and no BottomNav, under a
 * stylesheet where every `max-md:` rule was live — including the one that makes
 * `PageHeader`'s h1 sr-only, so the page had no visible title at all.
 */
export function useIsMobile() {
  const [isMobile, setIsMobile] = React.useState(
    () => typeof window !== 'undefined' && !window.matchMedia(DESKTOP).matches,
  )

  React.useEffect(() => {
    const mql = window.matchMedia(DESKTOP)
    const onChange = () => setIsMobile(!mql.matches)
    mql.addEventListener('change', onChange)
    return () => mql.removeEventListener('change', onChange)
  }, [])

  return isMobile
}
