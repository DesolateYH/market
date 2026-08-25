import { useEffect } from 'react'

/**
 * The shape of the pieces of Capacitor's runtime bridge this file uses.
 *
 * Declared locally rather than imported from `@capacitor/app`: the page is served
 * from the web and the Android shell only points a WebView at it, so the frontend
 * has no Capacitor packages and every desktop visitor would otherwise download a
 * plugin wrapper for a bridge that is not there. The native side injects
 * `window.Capacitor` before the app boots, and these three calls are the whole
 * surface we need off it.
 */
type CapacitorBridge = {
  isNativePlatform?: () => boolean
  Plugins?: {
    App?: {
      addListener: (
        event: 'backButton',
        handler: (event: { canGoBack: boolean }) => void,
      ) => Promise<{ remove: () => Promise<void> }>
      exitApp: () => Promise<void>
    }
  }
}

declare global {
  interface Window {
    Capacitor?: CapacitorBridge
  }
}

/**
 * Makes the Android back gesture mean what it means in every other Android app.
 *
 * Capacitor 8's BridgeActivity has no back handling of its own — no
 * `onBackPressed`, no `OnBackPressedCallback`, nothing. So the gesture fell
 * through to the default activity behaviour, which is to finish the activity:
 * every back swipe closed the app outright, from any page, with the assistant
 * open or not. Registering a `backButton` listener is what turns the native
 * handling on at all.
 *
 * The order below is the one Android users already expect:
 *
 *   1. An open sheet or dialog closes. This is the case that made the bug so
 *      easy to hit — the assistant is a full-screen sheet, so a back swipe out
 *      of it quit the app rather than returning to the page underneath.
 *   2. Otherwise go back a page, if there is one.
 *   3. Only at the first history entry does back leave the app.
 *
 * Step 1 dispatches Escape rather than reaching into any component's state.
 * Radix's dismissable layer already listens for it, already knows which layer is
 * topmost, and already runs the same close path the X button does — so nested
 * overlays unwind one at a time, in the right order, with no register of what is
 * open kept anywhere.
 */
export function useAndroidBack(): void {
  useEffect(() => {
    const app = window.Capacitor?.Plugins?.App
    if (!app || window.Capacitor?.isNativePlatform?.() === false) return

    let remove: (() => Promise<void>) | undefined
    let cancelled = false

    void app
      .addListener('backButton', ({ canGoBack }) => {
        // Radix marks the content of each open layer; the last one in the
        // document is the topmost, which is the one Escape will close.
        if (document.querySelector('[role="dialog"][data-state="open"]')) {
          document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
          return
        }
        if (canGoBack) {
          window.history.back()
          return
        }
        void app.exitApp()
      })
      .then((handle) => {
        // The effect can be torn down before the bridge resolves.
        if (cancelled) void handle.remove()
        else remove = handle.remove
      })

    return () => {
      cancelled = true
      void remove?.()
    }
  }, [])
}
