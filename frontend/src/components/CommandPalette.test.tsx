import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { CommandPalette } from './CommandPalette'
import { AuthContext } from './auth-context'

vi.mock('@/lib/portfolio-api', () => ({
  listPortfolios: vi.fn().mockResolvedValue([{ id: 'p1', name: '核心组合' }]),
}))

const authValue = (role: 'user' | 'admin') => ({
  user: { id: 'u1', name: 'tester', role },
  status: 'authenticated' as const,
  login: vi.fn(),
  logout: vi.fn(),
})

function renderPalette() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <AuthContext.Provider value={authValue('admin')}>
        <MemoryRouter initialEntries={['/']}>
        <CommandPalette />
        <Routes>
          <Route path="/" element={<div>HOME</div>} />
          <Route path="/news" element={<div>NEWS PAGE</div>} />
          <Route path="/portfolios/p1" element={<div>PORTFOLIO P1</div>} />
        </Routes>
      </MemoryRouter>
      </AuthContext.Provider>
    </QueryClientProvider>,
  )
}

describe('CommandPalette', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('stays out of the way until the shortcut is pressed', async () => {
    const user = userEvent.setup()
    renderPalette()
    expect(screen.queryByPlaceholderText(/跳转/)).toBeNull()
    await user.keyboard('{Meta>}k{/Meta}')
    expect(await screen.findByPlaceholderText(/跳转/)).toBeInTheDocument()
  })

  it('navigates to the page that is typed and enter-ed', async () => {
    const user = userEvent.setup()
    renderPalette()
    await user.keyboard('{Control>}k{/Control}')
    await user.type(await screen.findByPlaceholderText(/跳转/), 'news')
    await user.keyboard('{Enter}')
    expect(await screen.findByText('NEWS PAGE')).toBeInTheDocument()
    expect(screen.queryByPlaceholderText(/跳转/)).toBeNull() // closes behind you
  })

  it('offers the account\'s portfolios, not just static pages', async () => {
    const user = userEvent.setup()
    renderPalette()
    await user.keyboard('{Control>}k{/Control}')
    await user.type(await screen.findByPlaceholderText(/跳转/), '核心')
    await user.keyboard('{Enter}')
    expect(await screen.findByText('PORTFOLIO P1')).toBeInTheDocument()
  })

  it('closes on escape without navigating', async () => {
    const user = userEvent.setup()
    renderPalette()
    await user.keyboard('{Control>}k{/Control}')
    await screen.findByPlaceholderText(/跳转/)
    await user.keyboard('{Escape}')
    expect(screen.queryByPlaceholderText(/跳转/)).toBeNull()
    expect(screen.getByText('HOME')).toBeInTheDocument()
  })

  it('says so when nothing matches', async () => {
    const user = userEvent.setup()
    renderPalette()
    await user.keyboard('{Control>}k{/Control}')
    await user.type(await screen.findByPlaceholderText(/跳转/), 'zzzzz')
    expect(await screen.findByText('没有匹配项')).toBeInTheDocument()
  })
})

describe('CommandPalette role filtering', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  function renderPaletteAs(role: 'user' | 'admin') {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    return render(
      <QueryClientProvider client={qc}>
        <AuthContext.Provider value={authValue(role)}>
          <MemoryRouter initialEntries={['/']}>
            <CommandPalette />
            <Routes>
              <Route path="/" element={<div>HOME</div>} />
              <Route path="/settings" element={<div>SETTINGS</div>} />
            </Routes>
          </MemoryRouter>
        </AuthContext.Provider>
      </QueryClientProvider>,
    )
  }

  it('hides admin-only destinations from a normal user', async () => {
    // /settings is wrapped in RequireAdmin, which redirects to "/" — so
    // offering it means ⌘K → 设置 → Enter lands on the dashboard with no
    // message, looking like the shortcut broke.
    const user = userEvent.setup()
    renderPaletteAs('user')
    await user.keyboard('{Control>}k{/Control}')
    await user.type(await screen.findByPlaceholderText(/跳转/), '设置')
    expect(screen.getByText('没有匹配项')).toBeInTheDocument()
  })

  it('still offers them to an admin', async () => {
    const user = userEvent.setup()
    renderPaletteAs('admin')
    await user.keyboard('{Control>}k{/Control}')
    await user.type(await screen.findByPlaceholderText(/跳转/), '设置')
    expect(screen.getByRole('button', { name: /全局设置/ })).toBeInTheDocument()
  })
})
