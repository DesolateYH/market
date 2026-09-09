import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { CommandPalette } from './CommandPalette'
import { AuthContext } from './auth-context'
import { withMobileViewport } from '@/test/viewport'
import { OPEN_COMMAND_PALETTE } from '@/lib/command-palette-open'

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
          <Route path="/assets/:code" element={<div>ASSET PAGE</div>} />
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

  /**
   * The Android back gesture closes the topmost layer by dispatching Escape at
   * the document, and it finds that layer in the DOM. This overlay has no role
   * and no Radix `data-state`, so it says so with an attribute — and its Escape
   * handling has to sit somewhere a dispatched event reaches, which the input's
   * own `onKeyDown` is not. Before this, a back swipe out of the palette
   * navigated the page away underneath it, or exited the app.
   */
  it('安卓返回键找得到它，并且 document 上派发的 Escape 能关掉它', async () => {
    const user = userEvent.setup()
    renderPalette()
    await user.keyboard('{Control>}k{/Control}')
    await screen.findByPlaceholderText(/跳转/)
    expect(document.querySelector('[data-back-dismissable]')).not.toBeNull()

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))

    await waitFor(() => expect(screen.queryByPlaceholderText(/跳转/)).toBeNull())
    expect(document.querySelector('[data-back-dismissable]')).toBeNull()
  })

  // A code-shaped query always keeps the 标的 row (see 标的跳转 below), so the
  // empty state is about a query that cannot be a code at all.
  it('says so when nothing matches', async () => {
    const user = userEvent.setup()
    renderPalette()
    await user.keyboard('{Control>}k{/Control}')
    await user.type(await screen.findByPlaceholderText(/跳转/), '不存在的东西')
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

describe('CommandPalette 标的跳转', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // Every other route to the detail page went through finding the code in a
  // table first, and it is the richest single view in the app.
  it('输入代码就能跳到标的详情', async () => {
    const user = userEvent.setup()
    renderPalette()
    await user.keyboard('{Control>}k{/Control}')
    await user.type(await screen.findByPlaceholderText(/跳转/), '600519')
    await user.keyboard('{Enter}')

    expect(await screen.findByText('ASSET PAGE')).toBeInTheDocument()
  })

  // Almost any latin word is a plausible ticker, so the row cannot be the default
  // one: "news" would send Enter to /assets/NEWS and leave the page unreachable.
  it('页面能匹配时，标的行排在后面而不是抢走回车', async () => {
    const user = userEvent.setup()
    renderPalette()
    await user.keyboard('{Control>}k{/Control}')
    await user.type(await screen.findByPlaceholderText(/跳转/), 'news')
    await user.keyboard('{Enter}')

    expect(await screen.findByText('NEWS PAGE')).toBeInTheDocument()
  })

  // A ticker the app has never seen still gets a row: the detail page answers
  // "you do not hold this" rather than 404, which is the useful answer.
  it('没有页面匹配时，代码行就是默认项', async () => {
    const user = userEvent.setup()
    renderPalette()
    await user.keyboard('{Control>}k{/Control}')
    await user.type(await screen.findByPlaceholderText(/跳转/), 'NVDA')
    await user.keyboard('{Enter}')

    expect(await screen.findByText('ASSET PAGE')).toBeInTheDocument()
  })

  // Otherwise every page name typed grows a bogus 「标的详情 组合」 row under it.
  it('中文搜索词不会多出一个标的行', async () => {
    const user = userEvent.setup()
    renderPalette()
    await user.keyboard('{Control>}k{/Control}')
    await user.type(await screen.findByPlaceholderText(/跳转/), '组合')

    expect(screen.queryByText(/标的详情/)).toBeNull()
  })

  /**
   * The panel opened at `pt-[15vh]` with a 288px result list. On a phone the soft
   * keyboard comes up the moment the input takes focus — which is immediately,
   * this thing autofocuses — and the bottom two thirds of the list were behind
   * it, along with the backdrop that is the only way to dismiss it.
   */
  describe('在手机上', () => {
    it('贴着顶部打开，并避开状态栏', async () => {
      await withMobileViewport(async () => {
        renderPalette()
        window.dispatchEvent(new Event(OPEN_COMMAND_PALETTE))
        const input = await screen.findByLabelText('跳转到页面或组合')
        const overlay = input.closest('[data-testid="command-palette-overlay"]')!
        expect(overlay.className).toContain('pt-[calc(0.5rem+var(--sa-top))]')
        // 15vh survives, but only from `md` up.
        expect(overlay.className).toContain('md:pt-[15vh]')
        expect(overlay.className.split(/\s+/)).not.toContain('pt-[15vh]')
      })
    })

    // iOS zooms the whole page on focusing anything under 16px and does not zoom
    // back out. Every other input in the app is already `max-md:text-base`; this
    // one is hand-written and was missed.
    it('输入框在手机上是 16px，聚焦不会把整页放大', async () => {
      await withMobileViewport(async () => {
        renderPalette()
        window.dispatchEvent(new Event(OPEN_COMMAND_PALETTE))
        const input = await screen.findByLabelText('跳转到页面或组合')
        expect(input.className).toContain('max-md:text-base')
      })
    })

    it('结果行至少 44px 高', async () => {
      await withMobileViewport(async () => {
        renderPalette()
        window.dispatchEvent(new Event(OPEN_COMMAND_PALETTE))
        const row = await screen.findByRole('button', { name: '财经资讯' })
        expect(row.className).toContain('max-md:min-h-11')
      })
    })

    // The backdrop is the desktop's dismiss, and on a phone the keyboard covers
    // most of it. There is no Escape key either.
    it('有一个看得见的关闭按钮', async () => {
      const user = userEvent.setup()
      await withMobileViewport(async () => {
        renderPalette()
        window.dispatchEvent(new Event(OPEN_COMMAND_PALETTE))
        const close = await screen.findByRole('button', { name: '关闭' })
        await user.click(close)
        expect(screen.queryByLabelText('跳转到页面或组合')).toBeNull()
      })
    })

    it('桌面上不加那个关闭按钮，背景点击一直够用', async () => {
      renderPalette()
      window.dispatchEvent(new Event(OPEN_COMMAND_PALETTE))
      await screen.findByLabelText('跳转到页面或组合')
      expect(screen.queryByRole('button', { name: '关闭' })).toBeNull()
    })
  })
})
