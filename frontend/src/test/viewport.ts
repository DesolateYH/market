/**
 * Run `body` with the window reporting a phone-sized viewport.
 *
 * `useIsMobile` asks a media query in its lazy initializer, so a test that wants
 * the phone branch has to set the width before rendering — and put it back
 * afterwards, because jsdom hands every test in a file the same window. Doing
 * that by hand is a five-line try/finally around a two-line assertion, and it was
 * already copied into three test files.
 *
 * The width is what the matchMedia stub in setup.ts answers width queries from,
 * so setting it here is enough for both.
 *
 * 390px is an iPhone 15 in CSS pixels, comfortably under the 768px breakpoint.
 */
export async function withMobileViewport<T>(body: () => T | Promise<T>, width = 390): Promise<T> {
  const original = window.innerWidth
  Object.defineProperty(window, 'innerWidth', { configurable: true, writable: true, value: width })
  try {
    return await body()
  } finally {
    Object.defineProperty(window, 'innerWidth', { configurable: true, writable: true, value: original })
  }
}
