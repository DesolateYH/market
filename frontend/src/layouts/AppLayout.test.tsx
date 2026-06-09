import { describe, expect, it, afterEach } from 'vitest'
import { render, screen, cleanup, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Routes, Route } from 'react-router-dom'
import { ThemeProvider } from '@/components/theme-provider'
import { AppLayout } from './AppLayout'

function renderLayout() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <ThemeProvider>
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={['/']}>
          <Routes>
            <Route path="/" element={<AppLayout />}>
              <Route index element={<div>home-content</div>} />
            </Route>
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>
    </ThemeProvider>,
  )
}

afterEach(() => cleanup())

describe('AppLayout', () => {
  it('renders nav and outlet', () => {
    renderLayout()
    expect(screen.getByText('home-content')).toBeInTheDocument()
    // sidebar nav present (desktop)
    expect(screen.getAllByText('仪表盘').length).toBeGreaterThan(0)
  })

  it('opens the mobile drawer from the menu button', async () => {
    const user = userEvent.setup()
    renderLayout()
    await user.click(screen.getByRole('button', { name: '打开菜单' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText('设置')).toBeInTheDocument()
  })
})
