import * as React from 'react'

const MOBILE_BREAKPOINT = 768

/**
 * useIsMobile reports whether the viewport is below the shell's breakpoint.
 *
 * Adapted from shadcn/ui: upstream starts at `undefined` and assigns the real
 * value inside the effect, which renders once with the wrong answer and then
 * again with the right one — the sidebar visibly flips on mount, and React 19's
 * lint rule flags the synchronous setState. Reading the width in the lazy
 * initializer is correct on the first render; the listener then only handles
 * actual viewport changes.
 */
export function useIsMobile() {
  const [isMobile, setIsMobile] = React.useState(
    () => typeof window !== 'undefined' && window.innerWidth < MOBILE_BREAKPOINT,
  )

  React.useEffect(() => {
    const mql = window.matchMedia(`(max-width: ${MOBILE_BREAKPOINT - 1}px)`)
    const onChange = () => setIsMobile(window.innerWidth < MOBILE_BREAKPOINT)
    mql.addEventListener('change', onChange)
    return () => mql.removeEventListener('change', onChange)
  }, [])

  return isMobile
}
