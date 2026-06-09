import { describe, expect, it, beforeEach } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { ThemeProvider } from './theme-provider'
import { ThemeToggle } from './ThemeToggle'

describe('ThemeToggle', () => {
  beforeEach(() => { cleanup(); localStorage.clear(); document.documentElement.classList.remove('dark') })

  it('cycles system → light → dark and persists', async () => {
    const user = userEvent.setup()
    render(<ThemeProvider><ThemeToggle /></ThemeProvider>)
    const btn = screen.getByRole('button', { name: /主题/ })
    await user.click(btn)
    expect(localStorage.getItem('theme')).toBe('light')
    await user.click(btn)
    expect(localStorage.getItem('theme')).toBe('dark')
    await user.click(btn)
    expect(localStorage.getItem('theme')).toBe('system')
  })
})
