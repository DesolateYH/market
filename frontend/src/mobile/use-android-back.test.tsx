import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { useState } from 'react'
import { render, cleanup, waitFor, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useAndroidBack } from './use-android-back'
import { useDismissOnEscape } from './dismissable-layer'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog'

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

  /**
   * A row's `⋯` menu is an overlay too, and on a phone it is the only place the
   * shell puts 删除 / 从名单移除 / 退出登录. Radix renders it with `role="menu"`,
   * not `role="dialog"`, so the back gesture walked straight past it: the menu
   * stayed open while the page navigated out from under it — or, at the first
   * history entry, the app closed with the menu still on screen.
   *
   * Through the real primitive rather than a hand-built div: what matters is
   * that the markup Radix actually emits is what the selector matches.
   */
  it('先关掉打开的行操作菜单，而不是翻页或退出', async () => {
    const bridge = stubBridge()
    const back = vi.spyOn(window.history, 'back').mockImplementation(() => {})
    const user = userEvent.setup()

    render(
      <>
        <Harness />
        <DropdownMenu>
          <DropdownMenuTrigger aria-label="更多操作">⋯</DropdownMenuTrigger>
          <DropdownMenuContent>
            <DropdownMenuItem>从名单移除</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </>,
    )
    await waitFor(() => expect(typeof bridge.fire).toBe('function'))

    // Radix menus open on pointerdown; fireEvent.click does not reach them.
    await user.click(screen.getByRole('button', { name: '更多操作' }))
    expect(screen.getByRole('menu')).toBeInTheDocument()

    bridge.fire(true)

    await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument())
    expect(back).not.toHaveBeenCalled()
    expect(bridge.exitApp).not.toHaveBeenCalled()
    back.mockRestore()
  })

  /**
   * Not every overlay in this app is a Radix one. The portfolio page's actions
   * menu is a plain positioned div — deliberately, since it does not implement
   * the arrow-key navigation `role="menu"` promises — and the command palette is
   * another. Both close on a document-level Escape already; what they had no way
   * to do was tell the back gesture they were there, so backing out of 删除组合
   * exited the app with the menu still open.
   */
  it('也关掉手写的浮层，只要它声明了自己该被关掉', async () => {
    const bridge = stubBridge()
    const back = vi.spyOn(window.history, 'back').mockImplementation(() => {})

    // The shape ActionsMenu has: rendered only while open, closing itself on a
    // document Escape.
    const layer = document.createElement('div')
    layer.setAttribute('data-back-dismissable', '')
    const close = (e: KeyboardEvent) => {
      if (e.key === 'Escape') layer.remove()
    }
    document.addEventListener('keydown', close)
    document.body.appendChild(layer)

    render(<Harness />)
    await waitFor(() => expect(typeof bridge.fire).toBe('function'))
    bridge.fire(false)

    expect(document.querySelector('[data-back-dismissable]')).toBeNull()
    expect(back).not.toHaveBeenCalled()
    expect(bridge.exitApp).not.toHaveBeenCalled()

    document.removeEventListener('keydown', close)
    back.mockRestore()
  })

  /**
   * One press, one layer.
   *
   * The task panel and the command palette are opened from two always-visible,
   * independent controls, so both can be up at once — and a single Escape event
   * reaches every listener on the path, since `document` and `window` are
   * ancestors of everything. Handled naively, one back press closed both, and
   * the press after that exited the app a step earlier than the reader meant.
   */
  it('两个手写浮层都开着时，一次返回只关最上面那层', async () => {
    const bridge = stubBridge()
    const back = vi.spyOn(window.history, 'back').mockImplementation(() => {})

    function Layer({ name }: { name: string }) {
      const [open, setOpen] = useState(true)
      useDismissOnEscape(open, () => setOpen(false))
      if (!open) return null
      return <div data-back-dismissable>{name}</div>
    }

    // Rendered in order, so the palette is the one on top.
    render(
      <>
        <Harness />
        <Layer name="任务面板" />
        <Layer name="搜索面板" />
      </>,
    )
    await waitFor(() => expect(typeof bridge.fire).toBe('function'))

    bridge.fire(true)
    await waitFor(() => expect(screen.queryByText('搜索面板')).toBeNull())
    expect(screen.getByText('任务面板')).toBeInTheDocument()
    expect(back).not.toHaveBeenCalled()

    // And the next press closes the one underneath, still without navigating.
    bridge.fire(true)
    await waitFor(() => expect(screen.queryByText('任务面板')).toBeNull())
    expect(back).not.toHaveBeenCalled()

    // Only once nothing is open does back mean back.
    bridge.fire(true)
    expect(back).toHaveBeenCalledTimes(1)
    back.mockRestore()
  })

  /**
   * A Radix layer is portalled to the end of the body, so it is on top of any
   * hand-rolled one — and it closes itself on Escape. A hand-rolled layer that
   * also fired would take two layers down with one press.
   */
  it('Radix 层在上面时，手写浮层不跟着一起关', async () => {
    const bridge = stubBridge()
    const back = vi.spyOn(window.history, 'back').mockImplementation(() => {})

    function Layer() {
      const [open, setOpen] = useState(true)
      useDismissOnEscape(open, () => setOpen(false))
      if (!open) return null
      return <div data-back-dismissable>任务面板</div>
    }

    render(
      <>
        <Harness />
        <Layer />
        {/* Uncontrolled, so Radix owns the close its own Escape handler runs. */}
        <Dialog defaultOpen>
          <DialogContent aria-describedby="">
            <DialogTitle>确认删除</DialogTitle>
          </DialogContent>
        </Dialog>
      </>,
    )
    await waitFor(() => expect(typeof bridge.fire).toBe('function'))

    bridge.fire(true)

    // Radix takes its own layer down; the panel behind it stays.
    await waitFor(() => expect(screen.queryByText('确认删除')).toBeNull())
    expect(screen.getByText('任务面板')).toBeInTheDocument()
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
