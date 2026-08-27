import { useEffect, useState } from 'react'

/**
 * The height of the *visual* viewport, or null where the browser has no
 * `visualViewport` to ask.
 *
 * A panel pinned with `inset-y-0` is pinned to the LAYOUT viewport, and the soft
 * keyboard does not change that: on Android the keyboard slides over the page,
 * the layout viewport keeps its full height, and anything at the bottom of the
 * panel — for the assistant, the text field and the send button, i.e. all of it —
 * ends up underneath the keys. Only `visualViewport.height` shrinks, so it is
 * what a panel has to be measured against.
 *
 * `scroll` is listened to alongside `resize` because iOS reports the keyboard by
 * scrolling the visual viewport rather than only resizing it.
 *
 * Returns null rather than `window.innerHeight` when the API is missing, so a
 * caller can tell "no keyboard handling available" from "the viewport is this
 * tall" and leave its own layout alone.
 */
export function useViewportHeight(): number | null {
  const [height, setHeight] = useState<number | null>(
    () => (typeof window === 'undefined' ? null : window.visualViewport?.height ?? null),
  )

  useEffect(() => {
    const vv = window.visualViewport
    if (!vv) return
    const onChange = () => setHeight(vv.height)
    vv.addEventListener('resize', onChange)
    vv.addEventListener('scroll', onChange)
    // The listener may have missed a change between the lazy initializer and
    // this effect — a drawer opened by a tap on an already-focused field, say.
    onChange()
    return () => {
      vv.removeEventListener('resize', onChange)
      vv.removeEventListener('scroll', onChange)
    }
  }, [])

  return height
}
