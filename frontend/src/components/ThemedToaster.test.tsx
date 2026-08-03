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
})
