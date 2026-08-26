import { describe, expect, it, vi, afterEach } from 'vitest'
import { render, cleanup } from '@testing-library/react'

vi.mock('sonner', () => ({ Toaster: vi.fn(() => null) }))
import { Toaster } from 'sonner'
import { ThemeContext, type ThemeContextValue } from '@/components/theme-context'
import { ThemedToaster } from './ThemedToaster'

function renderWith(resolvedTheme: 'light' | 'dark') {
  const value: ThemeContextValue = { theme: 'system', resolvedTheme, setTheme: vi.fn() }
  return render(
    <ThemeContext.Provider value={value}>
      <ThemedToaster />
    </ThemeContext.Provider>,
  )
}

describe('ThemedToaster', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // sonner defaults to light, so every save and every error flashed a white
  // card over a dark page.
  it('follows the resolved theme', () => {
    renderWith('dark')
    expect(vi.mocked(Toaster).mock.calls[0][0]).toMatchObject({ theme: 'dark' })
  })

  it('stays light when the resolved theme is light', () => {
    renderWith('light')
    expect(vi.mocked(Toaster).mock.calls[0][0]).toMatchObject({ theme: 'light' })
  })

  it('keeps the options main.tsx used to pass inline', () => {
    renderWith('light')
    expect(vi.mocked(Toaster).mock.calls[0][0]).toMatchObject({
      richColors: true,
      closeButton: true,
      position: 'top-right',
    })
  })

  /**
   * `offset` is not the number a phone uses.
   *
   * Below 600px sonner stops using `offset` and switches to `mobileOffset`,
   * which defaults to 16px on every side. So the fix that moved toasts clear of
   * the status bar never applied to the device the status bar is on: inside an
   * edge-to-edge Android WebView a toast 16px from the top lands under the clock,
   * and the rest of it covers the header that names the page.
   *
   * Both offsets are asserted together, because the whole failure mode here is
   * one of them being updated and the other quietly left behind.
   */
  it('clears the status bar and the phone header on both offsets', () => {
    renderWith('light')
    const props = vi.mocked(Toaster).mock.calls[0][0]
    expect(props.offset).toBe('calc(2rem + var(--sa-top))')
    // The phone header is h-[calc(3rem+var(--sa-top))], so the toast starts
    // below it rather than on top of it.
    expect(props.mobileOffset).toMatchObject({ top: 'calc(3.5rem + var(--sa-top))' })
  })
})
