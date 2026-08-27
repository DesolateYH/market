import { afterEach, describe, expect, it } from 'vitest'
import { act, cleanup, render, screen } from '@testing-library/react'
import { useViewportHeight } from './use-viewport-height'

afterEach(() => {
  cleanup()
  // @ts-expect-error jsdom has no visualViewport; each test installs its own.
  delete window.visualViewport
})

/** A minimal stand-in for the real thing, with a way to fire its events. */
function installViewport(height: number) {
  const listeners = new Map<string, Set<() => void>>()
  const vv = {
    height,
    addEventListener: (type: string, fn: () => void) => {
      if (!listeners.has(type)) listeners.set(type, new Set())
      listeners.get(type)!.add(fn)
    },
    removeEventListener: (type: string, fn: () => void) => listeners.get(type)?.delete(fn),
  }
  Object.defineProperty(window, 'visualViewport', { configurable: true, writable: true, value: vv })
  return {
    /** What the keyboard opening looks like: the visual viewport gets shorter. */
    resizeTo(next: number, type: 'resize' | 'scroll' = 'resize') {
      vv.height = next
      act(() => { listeners.get(type)?.forEach((fn) => fn()) })
    },
    listenerCount: (type: string) => listeners.get(type)?.size ?? 0,
  }
}

function Probe() {
  const height = useViewportHeight()
  return <span data-testid="height">{height == null ? 'none' : String(height)}</span>
}

describe('useViewportHeight', () => {
  it('reports the visual viewport on the first render, not after it', () => {
    installViewport(844)
    render(<Probe />)
    expect(screen.getByTestId('height')).toHaveTextContent('844')
  })

  // What the keyboard does: on Android it slides over the page, so the layout
  // viewport keeps its height and only this one shrinks.
  it('follows the viewport down when the keyboard opens', () => {
    const vv = installViewport(844)
    render(<Probe />)
    vv.resizeTo(520)
    expect(screen.getByTestId('height')).toHaveTextContent('520')
  })

  // iOS reports the keyboard by scrolling the visual viewport, not only by
  // resizing it.
  it('also follows a scroll of the visual viewport', () => {
    const vv = installViewport(844)
    render(<Probe />)
    vv.resizeTo(600, 'scroll')
    expect(screen.getByTestId('height')).toHaveTextContent('600')
  })

  // Null rather than window.innerHeight, so a caller can tell "no keyboard
  // handling available" from "the viewport is this tall" and leave its layout be.
  it('is null where the browser has no visualViewport', () => {
    render(<Probe />)
    expect(screen.getByTestId('height')).toHaveTextContent('none')
  })

  it('stops listening when it goes away', () => {
    const vv = installViewport(844)
    const { unmount } = render(<Probe />)
    expect(vv.listenerCount('resize')).toBe(1)
    unmount()
    expect(vv.listenerCount('resize')).toBe(0)
    expect(vv.listenerCount('scroll')).toBe(0)
  })
})
