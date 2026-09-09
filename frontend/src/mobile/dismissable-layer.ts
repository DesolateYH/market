import { useEffect, useRef } from 'react'

/**
 * The layers an Escape — or an Android back gesture, which is the same thing
 * here — is expected to close, and the rule that only one of them closes.
 *
 * Radix owns its own layers: `Dialog`, `Sheet` and `DropdownMenu` all run
 * through its dismissable-layer stack, which already knows which one is topmost
 * and closes exactly that one. Everything below is about the layers this app
 * built by hand, which have no such stack: the portfolio page's actions menu
 * (deliberately not `role="menu"`, since it does not implement the arrow-key
 * navigation that role promises), the command palette, and the task panel.
 */
export const RADIX_OPEN_LAYER = '[role="dialog"][data-state="open"], [role="menu"][data-state="open"]'

/** How a hand-rolled layer says "there is something to close before you navigate". */
export const BACK_DISMISSABLE = '[data-back-dismissable]'

/** Everything the back gesture should close before it does anything else. */
export const DISMISSABLE_LAYER = `${RADIX_OPEN_LAYER}, ${BACK_DISMISSABLE}`

/**
 * The hand-rolled layers, innermost last. Module-level because the whole point
 * is to be shared: two components that never meet still have to agree on which
 * of them is on top.
 */
const stack: object[] = []

/**
 * Closes this layer on Escape, but only if it is the one the reader means.
 *
 * A single Escape event travels to every listener on the path — `document` and
 * `window` are ancestors of everything — so one back press with the task panel
 * and the command palette both open closed both at once. Two rules fix that:
 *
 *  - If a Radix layer is open, it is on top: its content is portalled to the end
 *    of the body and it will close itself. Nothing here should also fire.
 *  - Otherwise only the most recently opened hand-rolled layer closes.
 *
 * `open` rather than mounting the hook conditionally: a layer that renders
 * nothing while closed must not hold a place in the stack.
 */
export function useDismissOnEscape(open: boolean, close: () => void): void {
  const latest = useRef(close)
  useEffect(() => {
    latest.current = close
  })

  useEffect(() => {
    if (!open) return
    // An identity of its own, so the same component opening twice is two
    // entries and a re-render is not.
    const token = {}
    stack.push(token)

    const onKey = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return
      if (stack[stack.length - 1] !== token) return
      if (document.querySelector(RADIX_OPEN_LAYER)) return
      latest.current()
    }

    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('keydown', onKey)
      const at = stack.indexOf(token)
      if (at >= 0) stack.splice(at, 1)
    }
  }, [open])
}
