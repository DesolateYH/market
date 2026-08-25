import { describe, expect, it, afterEach, vi } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Sheet, SheetContent } from '@/components/ui/sheet'

afterEach(cleanup)

/**
 * Every surface pinned to a viewport edge reads its inset from `var(--sa-*)`,
 * never from `env(safe-area-inset-*)` directly.
 *
 * The reason is in index.css: Capacitor's SystemBars plugin computes the real
 * insets natively and writes them onto <html> as `--safe-area-inset-*`, and it
 * only lets the WebView resolve `env()` itself on WebView 140 and newer. Below
 * that version `env()` is 0, which is how the header and the assistant's close
 * button ended up under the status bar on a real phone. `--sa-*` layers
 * Capacitor's property over env() over 0.
 *
 * These assert class strings rather than geometry because jsdom has no safe area
 * and resolves all of it to 0 — there is nothing to measure. What can regress is
 * someone reaching for env() again, and that is what these catch.
 */
describe('safe-area handling on the surfaces pinned to a viewport edge', () => {
  const readsInsetVar = (className: string, edge: 'top' | 'bottom') =>
    className.includes(`var(--sa-${edge})`)

  it('pads the sheet away from the status bar and the gesture area', () => {
    render(
      <Sheet open>
        <SheetContent title="面板">panel</SheetContent>
      </Sheet>,
    )
    const panel = screen.getByText('panel')
    expect(readsInsetVar(panel.className, 'top')).toBe(true)
    expect(readsInsetVar(panel.className, 'bottom')).toBe(true)
    // env() alone is the bug this replaced.
    expect(panel.className).not.toContain('env(safe-area')
  })

  // Absolute positioning measures from the border edge, so the panel's own
  // padding does not move this one.
  it('moves the sheet close button below the status bar too', () => {
    render(
      <Sheet open>
        <SheetContent title="面板">panel</SheetContent>
      </Sheet>,
    )
    const close = screen.getByRole('button', { name: '关闭' })
    expect(readsInsetVar(close.className, 'top')).toBe(true)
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
    expect(readsInsetVar(content.className, 'top')).toBe(true)
    expect(content.className).not.toContain('env(safe-area')
  })
})
