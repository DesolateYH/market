import { afterEach, describe, expect, it, vi } from 'vitest'
import { act, cleanup, renderHook } from '@testing-library/react'
import { useIsMobile } from './use-mobile'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

/**
 * A media list that answers whatever the test says, independently of the width.
 *
 * That independence is the point: the hook subscribes to a media query and has
 * to read its answer from the same place, not from a second measurement that
 * usually agrees.
 */
function stubMatchMedia(initial: boolean) {
  let matches = initial
  const listeners = new Set<() => void>()
  const queries: string[] = []
  const list = (query: string) => {
    queries.push(query)
    return {
      get matches() {
        return matches
      },
      media: query,
      onchange: null,
      addEventListener: (_: string, fn: () => void) => listeners.add(fn),
      removeEventListener: (_: string, fn: () => void) => listeners.delete(fn),
      addListener: (fn: () => void) => listeners.add(fn),
      removeListener: (fn: () => void) => listeners.delete(fn),
      dispatchEvent: () => true,
    }
  }
  vi.stubGlobal('matchMedia', vi.fn(list))
  return {
    queries,
    listenerCount: () => listeners.size,
    change(next: boolean) {
      matches = next
      act(() => {
        for (const fn of listeners) fn()
      })
    },
  }
}

function setInnerWidth(width: number) {
  Object.defineProperty(window, 'innerWidth', { configurable: true, writable: true, value: width })
}

describe('useIsMobile', () => {
  /**
   * The two measurements disagree because `innerWidth` is a whole number and a
   * viewport is not: a 767.8px viewport reports 768. The query is already
   * matching at that point, so no `change` event is coming to correct anything.
   *
   * What that produced: the desktop shell, with a sidebar and no BottomNav,
   * while every `max-md:` rule in the stylesheet was live. `PageHeader`'s h1 is
   * `max-md:sr-only`, so the page had no visible title at all.
   *
   * The stub answers the query independently of the width, which is the point —
   * the hook must not consult a second source.
   */
  it('信任它订阅的那个测量，而不是另一个', () => {
    setInnerWidth(775)
    stubMatchMedia(false)
    const { result } = renderHook(() => useIsMobile())
    expect(result.current).toBe(true)
  })

  it('宽视口下仍然是桌面', () => {
    setInnerWidth(1280)
    stubMatchMedia(true)
    const { result } = renderHook(() => useIsMobile())
    expect(result.current).toBe(false)
  })

  it('视口跨过断点时跟着变', () => {
    setInnerWidth(775)
    const media = stubMatchMedia(true)
    const { result } = renderHook(() => useIsMobile())
    expect(result.current).toBe(false)

    media.change(false)
    expect(result.current).toBe(true)
  })

  /**
   * The query is the inclusive desktop one, negated — which is exactly what
   * `max-md:` is in the built stylesheet (`not all and (width>=48rem)`).
   *
   * `(max-width: 767px)` is the tempting spelling and it is wrong: a viewport is
   * not always an integer. This assertion is the only thing standing between the
   * shell and the CSS disagreeing again.
   */
  it('订阅的是样式表用的那个谓词', () => {
    setInnerWidth(1280)
    const media = stubMatchMedia(true)
    renderHook(() => useIsMobile())
    expect(media.queries).toContain('(min-width: 768px)')
  })

  /**
   * 125% zoom on a 959px window. The CSS calls this a phone — the breakpoint is
   * `width < 48rem` and 767.2 is under it — so the shell has to as well.
   *
   * No stub here on purpose: this one goes through the harness's own matchMedia
   * (see test/setup.ts), so it also pins that the harness answers the same way a
   * browser would.
   */
  it('小数宽度（浏览器缩放）算手机', () => {
    setInnerWidth(767.2)
    const { result } = renderHook(() => useIsMobile())
    expect(result.current).toBe(true)
  })

  it('卸载时退订', () => {
    setInnerWidth(1280)
    const media = stubMatchMedia(true)
    const { unmount } = renderHook(() => useIsMobile())
    expect(media.listenerCount()).toBe(1)
    unmount()
    expect(media.listenerCount()).toBe(0)
  })
})
