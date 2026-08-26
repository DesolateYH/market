import { useEffect, useState } from 'react'

/** Below this the page has not hidden anything behind a pinned header yet. */
const SCROLLED_THRESHOLD = 8

/**
 * Whether the document has moved far enough for a pinned header to need an edge.
 *
 * A header that carries a hairline and a frosted panel at rest is a boundary
 * drawn between two things that are the same thing: the top of the page and the
 * top of the content. It costs the phone the only visual break it has to spend,
 * and it spends it on nothing. The border earns its place the moment content is
 * sliding underneath it, and not before.
 *
 * The threshold rather than `> 0` because a phone's rubber-band overscroll and
 * the one-pixel drift a `focus()` causes both register as scroll, and a border
 * that blinks on while the page sits still reads as a rendering fault.
 *
 * Reading `scrollY` in the lazy initializer rather than in the effect, for the
 * same reason `useIsMobile` reads the width there: a back gesture restores the
 * scroll position, so the very first render of a detail page is already part-way
 * down, and deciding later paints one frame of borderless header over content.
 */
export function useScrolled(): boolean {
  const [scrolled, setScrolled] = useState(
    () => typeof window !== 'undefined' && window.scrollY > SCROLLED_THRESHOLD,
  )

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > SCROLLED_THRESHOLD)
    // Once on mount as well: between the lazy initializer and this effect the
    // browser may have applied a restored scroll position.
    onScroll()
    // Passive: this listener never calls preventDefault, and saying so is what
    // keeps it off the critical path of a touch scroll.
    window.addEventListener('scroll', onScroll, { passive: true })
    return () => window.removeEventListener('scroll', onScroll)
  }, [])

  return scrolled
}
