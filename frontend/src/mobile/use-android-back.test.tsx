import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, cleanup, waitFor } from '@testing-library/react'
import { useAndroidBack } from './use-android-back'

function Harness() {
  useAndroidBack()
  return null
}

type BackHandler = (event: { canGoBack: boolean }) => void

/**
 * Stands in for the bridge the native shell injects. `addListener` hands back the
 * registered handler so a test can fire a back gesture at it. It returns the
 * handle SYNCHRONOUSLY — that is what the shell's generated bridge does, and the
 * mismatch with @capacitor/core's promise-returning shape is exactly the bug
 * that crashed the app at startup.
 */
function stubBridge() {
  const exitApp = vi.fn().mockResolvedValue(undefined)
  const remove = vi.fn().mockResolvedValue(undefined)
  let handler: BackHandler | undefined
  window.Capacitor = {
    isNativePlatform: () => true,
    Plugins: {
      App: {
        addListener: (_event, h) => {
          handler = h
          return { remove }
        },
        exitApp,
        getInfo: () => Promise.resolve({ build: '1', version: '1.0' }),
      },
    },
  }
  return { exitApp, remove, fire: (canGoBack: boolean) => handler!({ canGoBack }) }
}

beforeEach(() => {
  delete window.Capacitor
})
afterEach(() => {
  cleanup()
  delete window.Capacitor
  document.body.innerHTML = ''
})

describe('useAndroidBack', () => {
  // Capacitor 8's BridgeActivity has no back handling at all, so registering a
  // listener is what switches it on. Without this the gesture finishes the
  // activity and the app closes from any page.
  it('registers a back handler when the native bridge is there', async () => {
    const bridge = stubBridge()
    render(<Harness />)
    await waitFor(() => expect(typeof bridge.fire).toBe('function'))
    bridge.fire(true)
  })

  it('does nothing at all in a browser', () => {
    // No window.Capacitor. Mounting must not throw.
    expect(() => render(<Harness />)).not.toThrow()
  })

  // The case that made the bug so easy to hit: the assistant is a full-screen
  // sheet, so backing out of it quit the app instead of returning to the page.
  it('closes the topmost open overlay before anything else', async () => {
    const bridge = stubBridge()
    const back = vi.spyOn(window.history, 'back').mockImplementation(() => {})
    const onKeyDown = vi.fn()
    document.addEventListener('keydown', onKeyDown)

    const overlay = document.createElement('div')
    overlay.setAttribute('role', 'dialog')
    overlay.setAttribute('data-state', 'open')
    document.body.appendChild(overlay)

    render(<Harness />)
    await waitFor(() => expect(typeof bridge.fire).toBe('function'))
    bridge.fire(true)

    // Escape is dispatched rather than any component's state being touched:
    // Radix's dismissable layer already knows which layer is topmost.
    expect(onKeyDown).toHaveBeenCalled()
    expect(onKeyDown.mock.calls[0][0].key).toBe('Escape')
    // And the page must not move underneath the overlay that just closed.
    expect(back).not.toHaveBeenCalled()
    expect(bridge.exitApp).not.toHaveBeenCalled()

    document.removeEventListener('keydown', onKeyDown)
    back.mockRestore()
  })

  it('goes back a page when there is one', async () => {
    const bridge = stubBridge()
    const back = vi.spyOn(window.history, 'back').mockImplementation(() => {})
    render(<Harness />)
    await waitFor(() => expect(typeof bridge.fire).toBe('function'))
    bridge.fire(true)
    expect(back).toHaveBeenCalled()
    expect(bridge.exitApp).not.toHaveBeenCalled()
    back.mockRestore()
  })

  // Only at the first history entry does back mean leave.
  it('exits only at the first history entry', async () => {
    const bridge = stubBridge()
    const back = vi.spyOn(window.history, 'back').mockImplementation(() => {})
    render(<Harness />)
    await waitFor(() => expect(typeof bridge.fire).toBe('function'))
    bridge.fire(false)
    expect(bridge.exitApp).toHaveBeenCalled()
    expect(back).not.toHaveBeenCalled()
    back.mockRestore()
  })

  it('removes its listener on unmount', async () => {
    const bridge = stubBridge()
    const { unmount } = render(<Harness />)
    await waitFor(() => expect(typeof bridge.fire).toBe('function'))
    unmount()
    await waitFor(() => expect(bridge.remove).toHaveBeenCalled())
  })
})
