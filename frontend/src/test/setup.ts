import '@testing-library/jest-dom/vitest'
import { vi } from 'vitest'

function createStorage(): Storage {
  const store = new Map<string, string>()
  return {
    get length() {
      return store.size
    },
    clear() {
      store.clear()
    },
    getItem(key: string) {
      return store.has(key) ? store.get(key)! : null
    },
    key(index: number) {
      return Array.from(store.keys())[index] ?? null
    },
    removeItem(key: string) {
      store.delete(key)
    },
    setItem(key: string, value: string) {
      store.set(key, String(value))
    },
  }
}

vi.stubGlobal('localStorage', createStorage())
vi.stubGlobal('sessionStorage', createStorage())

// jsdom does not implement ResizeObserver; recharts ResponsiveContainer needs it.
if (!('ResizeObserver' in globalThis)) {
  vi.stubGlobal('ResizeObserver', class {
    observe() {}
    unobserve() {}
    disconnect() {}
  })
}

// jsdom does not implement scrollIntoView; anything that brings a control back
// into view after a tap needs it (see TradesTab's startEdit).
if (!Element.prototype.scrollIntoView) {
  Element.prototype.scrollIntoView = vi.fn()
}

// jsdom does not implement scrollTo either — it logs "Not implemented" to the
// virtual console for every call. The router's ScrollRestoration calls it on
// every navigation, so without this the output of any test that mounts the
// layout is buried under the notice.
window.scrollTo = vi.fn() as unknown as typeof window.scrollTo

// jsdom does not implement matchMedia; ThemeProvider and any responsive code need it.
//
// A width query is answered from `window.innerWidth`, which is what the harness
// sets to simulate a phone (see test/viewport.ts). A stub that always said "no"
// was only harmless while the responsive code read the width itself: the moment
// `useIsMobile` started reading the query it subscribes to, an always-false stub
// would have reported a desktop for every phone-viewport test in the suite.
// `matches` is a getter so it re-reads the width rather than freezing it at the
// moment the list was created. Everything else — prefers-color-scheme, print —
// stays false, as before.
if (!window.matchMedia) {
  window.matchMedia = vi.fn().mockImplementation((query: string) => {
    const max = /\(\s*max-width:\s*(\d+)px\s*\)/.exec(query)
    const min = /\(\s*min-width:\s*(\d+)px\s*\)/.exec(query)
    return {
      get matches() {
        if (max) return window.innerWidth <= Number(max[1])
        if (min) return window.innerWidth >= Number(min[1])
        return false
      },
      media: query,
      onchange: null,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      addListener: vi.fn(),
      removeListener: vi.fn(),
      dispatchEvent: vi.fn(),
    }
  })
}
