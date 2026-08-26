import { describe, expect, it, afterEach } from 'vitest'
import { act, renderHook, cleanup } from '@testing-library/react'
import { useScrolled } from './use-scrolled'

function scrollTo(y: number) {
  act(() => {
    Object.defineProperty(window, 'scrollY', { configurable: true, writable: true, value: y })
    window.dispatchEvent(new Event('scroll'))
  })
}

afterEach(() => {
  cleanup()
  Object.defineProperty(window, 'scrollY', { configurable: true, writable: true, value: 0 })
})

describe('useScrolled', () => {
  it('reports the top of the document as not scrolled', () => {
    const { result } = renderHook(() => useScrolled())
    expect(result.current).toBe(false)
  })

  it('flips once the page has moved and back when it returns', () => {
    const { result } = renderHook(() => useScrolled())
    scrollTo(120)
    expect(result.current).toBe(true)
    scrollTo(0)
    expect(result.current).toBe(false)
  })

  // A phone's rubber-band overscroll and the one-pixel drift a focus() causes are
  // both "scrolled" to a `> 0` test, and a border that blinks on at rest reads as
  // a rendering fault rather than as a boundary.
  it('ignores a nudge too small to hide anything behind the header', () => {
    const { result } = renderHook(() => useScrolled())
    scrollTo(2)
    expect(result.current).toBe(false)
  })

  /**
   * The answer has to be right on the first render.
   *
   * A restored scroll position — which is what a back gesture produces, and the
   * back gesture is how a phone reader leaves every detail page — mounts the
   * header already covering content. Deciding inside an effect would paint one
   * frame of borderless header over that content first.
   */
  it('starts out true when the page is restored part-way down', () => {
    Object.defineProperty(window, 'scrollY', { configurable: true, writable: true, value: 400 })
    const { result } = renderHook(() => useScrolled())
    expect(result.current).toBe(true)
  })

  it('detaches its listener on unmount', () => {
    const { result, unmount } = renderHook(() => useScrolled())
    unmount()
    scrollTo(300)
    expect(result.current).toBe(false)
  })
})
