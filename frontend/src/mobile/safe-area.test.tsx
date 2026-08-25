import { describe, expect, it, afterEach, vi } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Sheet, SheetContent } from '@/components/ui/sheet'

afterEach(cleanup)

/**
 * Asking for `viewport-fit=cover` is what makes `env(safe-area-inset-*)` resolve
 * to anything, and it is also what lets the page paint under the status bar and
 * the gesture area. Every surface pinned to a viewport edge had to be told about
 * the insets in the same change, or it ends up beneath one of them.
 *
 * These assert the classes rather than a rendered geometry because jsdom has no
 * safe area and resolves every `env()` to 0 — there is nothing to measure. What
 * can regress is someone dropping the inset out of a class string, and that is
 * exactly what these catch.
 */
describe('safe-area handling on the surfaces pinned to a viewport edge', () => {
  it('pads the sheet away from the status bar and the gesture area', () => {
    render(
      <Sheet open>
        <SheetContent title="面板">panel</SheetContent>
      </Sheet>,
    )
    const panel = screen.getByText('panel')
    expect(panel.className).toContain('safe-area-inset-top')
    expect(panel.className).toContain('safe-area-inset-bottom')
  })

  // Absolute positioning measures from the border edge, so the padding above
  // does not move this one.
  it('moves the sheet close button below the status bar too', () => {
    render(
      <Sheet open>
        <SheetContent title="面板">panel</SheetContent>
      </Sheet>,
    )
    expect(screen.getByRole('button', { name: '关闭' }).className).toContain('safe-area-inset-top')
  })

  // 100vh inside an edge-to-edge WebView is the whole screen, so a dialog capped
  // at 100vh-2rem and centred put its first line under the clock.
  it('caps the dialog against the visible viewport, not the whole screen', () => {
    render(
      <Dialog open onOpenChange={vi.fn()}>
        <DialogContent title="对话框">body</DialogContent>
      </Dialog>,
    )
    const content = screen.getByText('body').closest('[role="dialog"]')!
    expect(content.className).toContain('100dvh')
    expect(content.className).toContain('safe-area-inset-top')
  })
})
