import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { CommandPalette } from './CommandPalette'

vi.mock('@/lib/portfolio-api', () => ({
  listPortfolios: vi.fn().mockResolvedValue([{ id: 'p1', name: '核心组合' }]),
}))

function renderPalette() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={['/']}>
        <CommandPalette />
        <Routes>
          <Route path="/" element={<div>HOME</div>} />
          <Route path="/news" element={<div>NEWS PAGE</div>} />
          <Route path="/portfolios/p1" element={<div>PORTFOLIO P1</div>} />
        </Routes>
      </MemoryRouter>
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
