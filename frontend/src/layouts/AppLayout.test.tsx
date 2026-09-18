import { describe, expect, it, afterEach, beforeEach, vi } from 'vitest'
import { lazy, type ReactNode } from 'react'
import { act, render, screen, cleanup, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider, onlineManager } from '@tanstack/react-query'
import { RouterProvider, createMemoryRouter } from 'react-router-dom'
import { ThemeProvider } from '@/components/theme-provider'
import { TaskCenterContext, type TaskCenterValue } from '@/components/task-center-context'
import { AuthContext, type AuthContextValue } from '@/components/auth-context'
import { AppLayout } from './AppLayout'

vi.mock('@/lib/me-api', () => ({
  getMyAIModel: vi.fn().mockResolvedValue({ provider: 'acp', model_label: 'Opus 4.8（默认）', ready: true }),
}))

const taskCenterStub: TaskCenterValue = {
  tasks: [],
  enqueuePortfolioAnalysis: vi.fn(),
  enqueueRecommendation: vi.fn(),
  enqueueQuickAnalysis: vi.fn(),
  getTask: () => undefined,
  cancel: vi.fn(),
  retry: vi.fn(),
  clear: vi.fn(),
  clearFinished: vi.fn(),
} as unknown as TaskCenterValue

/**
 * A data router, not MemoryRouter: the app runs on createBrowserRouter, and the
 * header reads the page name off `handle.title` through useMatches, which only
 * exists on a data router. The old plain-router harness could not have caught a
 * regression in it.
 */
function renderLayout(role: 'user' | 'admin', child: ReactNode = <div>home-content</div>, extra: Record<string, unknown> = {}) {
  const authStub: AuthContextValue = {
    user: { id: 'u1', name: 'tester', role, ...extra },
    status: 'authenticated',
    login: vi.fn(),
    logout: vi.fn(),
  }
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const router = createMemoryRouter(
    [
      {
        path: '/',
        element: <AppLayout />,
        children: [{ index: true, element: child, handle: { title: '仪表盘' } }],
      },
    ],
    { initialEntries: ['/'] },
  )
  return render(
    <ThemeProvider>
      <QueryClientProvider client={qc}>
        <AuthContext.Provider value={authStub}>
          <TaskCenterContext.Provider value={taskCenterStub}>
            <RouterProvider router={router} />
          </TaskCenterContext.Provider>
        </AuthContext.Provider>
      </QueryClientProvider>
    </ThemeProvider>,
  )
}

/**
 * The shell now picks the phone layout at runtime from the viewport width, rather
 * than rendering both and hiding one with CSS. A test that wants the drawer has to
 * say it is on a phone — jsdom defaults to 1024px.
 */
function useMobileViewport() {
  const original = window.innerWidth
  Object.defineProperty(window, 'innerWidth', { configurable: true, writable: true, value: 500 })
  return () => Object.defineProperty(window, 'innerWidth', { configurable: true, writable: true, value: original })
}

afterEach(() => cleanup())

describe('AppLayout', () => {
  it('renders nav and outlet', () => {
    renderLayout('user')
    expect(screen.getByText('home-content')).toBeInTheDocument()
    expect(screen.getAllByText('仪表盘').length).toBeGreaterThan(0)
  })

  it('shows a placeholder while a code-split page is still loading', () => {
    // Routes are lazily imported; the layout must render a skeleton in the
    // content area instead of blanking out (or throwing) while a chunk arrives.
    const NeverResolves = lazy(() => new Promise<never>(() => {}))
    const { container } = renderLayout('user', <NeverResolves />)
    expect(container.querySelector('.animate-pulse')).not.toBeNull()
    expect(screen.getAllByText('仪表盘').length).toBeGreaterThan(0)
  })

  it('hides admin-only nav from regular users', () => {
    renderLayout('user')
    expect(screen.queryByText('全局设置')).toBeNull()
    expect(screen.queryByText('账号管理')).toBeNull()
    expect(screen.queryByText('访问记录')).toBeNull()
  })

  it('shows admin-only nav to admins', () => {
    renderLayout('admin')
    expect(screen.getAllByText('全局设置').length).toBeGreaterThan(0)
    expect(screen.getAllByText('账号管理').length).toBeGreaterThan(0)
    expect(screen.getAllByText('访问记录').length).toBeGreaterThan(0)
  })

  // Thirteen flat items is a list you read top to bottom every time.
  it('groups the nav instead of listing thirteen items flat', () => {
    renderLayout('admin')
    expect(screen.getByText('投资')).toBeInTheDocument()
    expect(screen.getByText('监控与产出')).toBeInTheDocument()
    expect(screen.getByText('管理')).toBeInTheDocument()
  })

  // Tailwind heights are border-box: a fixed h-12 plus pt-[var(--sa-top)] left
  // the content 48px minus the inset — on a hole-punch screen the icons climbed
  // halfway under the cutout. The header has to grow by the inset instead.
  it('grows the phone header by the top inset instead of eating the content strip', () => {
    const restore = useMobileViewport()
    try {
      renderLayout('user')
      const header = document.querySelector('header')!
      expect(header.className).toContain('h-[calc(3rem+var(--sa-top))]')
    } finally {
      restore()
    }
  })

  /**
   * Landscape has a safe area too, and it is horizontal.
   *
   * Nothing locks the orientation — the Android manifest handles a rotation
   * rather than refusing it — so a cutout phone turned sideways puts the camera
   * over one long edge and the gesture bar over the other. `--sa-left` and
   * `--sa-right` were being computed by Capacitor's SystemBars plugin and then
   * used by nothing at all, which left the header's controls and the first
   * character of every row underneath the cutout.
   *
   * The full-bleed `-mx-4` pattern composes with this correctly: a row pulling
   * itself out by exactly 1rem now lands on the safe-area boundary rather than
   * under the cutout, which is where a full-bleed row should stop.
   */
  it('clears the horizontal insets on a phone, which is what landscape needs', () => {
    const restore = useMobileViewport()
    try {
      renderLayout('user')
      const header = document.querySelector('header')!
      expect(header.className).toContain('var(--sa-left)')
      expect(header.className).toContain('var(--sa-right)')

      const content = document.getElementById('main-content')!
      expect(content.className).toContain('var(--sa-left)')
      expect(content.className).toContain('var(--sa-right)')
    } finally {
      restore()
    }
  })

  /**
   * The phone header draws its edge only once content is sliding under it.
   *
   * A hairline plus a frosted panel across the top of an unscrolled page is a
   * boundary between the top of the page and the top of the content — the same
   * thing twice — and it spends the only visual break a 390px screen has to give.
   */
  it('holds the phone header edge back until the page has moved', () => {
    const restore = useMobileViewport()
    try {
      renderLayout('user')
      const header = document.querySelector('header')!
      expect(header.className).toContain('border-transparent')

      act(() => {
        Object.defineProperty(window, 'scrollY', { configurable: true, writable: true, value: 300 })
        window.dispatchEvent(new Event('scroll'))
      })
      expect(document.querySelector('header')!.className).toContain('border-border')
    } finally {
      Object.defineProperty(window, 'scrollY', { configurable: true, writable: true, value: 0 })
      restore()
    }
  })

  // The drawer is gone: thirteen items behind a hamburger cost two taps per page
  // change. The bottom bar carries the four routes worth a permanent slot and
  // sends the rest to /more.
  it('navigates from a bottom bar on a phone, not a hamburger', () => {
    const restore = useMobileViewport()
    try {
      renderLayout('user')
      const bar = screen.getByRole('navigation', { name: '主导航' })
      for (const label of ['仪表盘', '组合', '告警', '更多']) {
        expect(within(bar).getByText(label)).toBeInTheDocument()
      }
      expect(screen.queryByRole('button', { name: '打开菜单' })).toBeNull()
    } finally {
      restore()
    }
  })

  // Recording a trade by talking is the one thing this app gets asked to do on a
  // phone rather than at a desk, which is why the assistant holds the middle slot.
  it('raises the assistant from the middle of the bottom bar', async () => {
    const restore = useMobileViewport()
    const opened = vi.fn()
    window.addEventListener('open-assistant', opened)
    try {
      const user = userEvent.setup()
      renderLayout('user')
      const bar = screen.getByRole('navigation', { name: '主导航' })
      await user.click(within(bar).getByRole('button', { name: 'AI 助手' }))
      expect(opened).toHaveBeenCalled()
    } finally {
      window.removeEventListener('open-assistant', opened)
      restore()
    }
  })

  // The rail is a desktop affordance. Rendering it on a phone as well would put a
  // second route to the same ten pages one tap from the first.
  it('drops the sidebar entirely on a phone', () => {
    const restore = useMobileViewport()
    try {
      renderLayout('admin')
      expect(screen.queryByText('投资组合工作台')).toBeNull()
      expect(screen.queryByRole('button', { name: '收起或展开侧栏' })).toBeNull()
    } finally {
      restore()
    }
  })

  // Five controls do not fit beside a page name on a phone. Theme moved to /more
  // and the assistant to the bar; search, alerts and the account menu stayed.
  it('keeps three header controls on a phone', () => {
    const restore = useMobileViewport()
    try {
      renderLayout('user')
      const header = screen.getByRole('banner')
      expect(within(header).getByRole('button', { name: '搜索' })).toBeInTheDocument()
      expect(within(header).getByRole('button', { name: '账号菜单' })).toBeInTheDocument()
      expect(within(header).queryByRole('button', { name: 'AI 助手' })).toBeNull()
    } finally {
      restore()
    }
  })

  /**
   * All three at 44px, on both axes.
   *
   * They sit in a `gap-0.5` row — two pixels between one control and the next —
   * so a target that is short on either axis hands the tap to its neighbour, and
   * one of the neighbours opens the menu that logs you out.
   *
   * Asserted here rather than in `lib/mobile-touch-target.test.ts` because the
   * account menu's trigger is the shape that rule cannot see: `inline-flex h-9 …
   * px-2` around a `size-6` avatar carries no width token at all, so a source
   * scan for a 36px *square* is silent on a control that renders 40×36.
   */
  it('gives every phone header control a 44px box on both axes', () => {
    const restore = useMobileViewport()
    try {
      renderLayout('user')
      const header = screen.getByRole('banner')
      const controls = [
        within(header).getByRole('button', { name: '搜索' }),
        within(header).getByRole('link', { name: '通知' }),
        within(header).getByRole('button', { name: '账号菜单' }),
      ]
      for (const control of controls) {
        expect(control.className.split(/\s+/)).toContain('max-md:size-11')
      }
    } finally {
      restore()
    }
  })

  // The same control collapses the rail on a desktop, so it cannot claim to open
  // a menu there.
  it('names the trigger for what it does on a desktop', () => {
    renderLayout('user')
    expect(screen.getByRole('button', { name: '收起或展开侧栏' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '打开菜单' })).toBeNull()
  })

  // 16 tabs from a fresh page load to the first control in the content —
  // the whole sidebar, then the header — repeated on every refresh.
  it('offers a skip link to the content as the first stop', () => {
    const { container } = renderLayout('admin')
    const skip = screen.getByRole('link', { name: '跳到主要内容' })
    expect(skip).toHaveAttribute('href', '#main-content')
    // First focusable thing in the document, or it does not save any tabs.
    const focusable = container.querySelectorAll('a[href], button, input, [tabindex="0"]')
    expect(focusable[0]).toBe(skip)
    // Exactly one <main>: the shell's inset is the landmark, and the skip target
    // is a focusable wrapper inside it — nesting a second <main> would be invalid
    // HTML and leave "jump to main" ambiguous.
    expect(container.querySelectorAll('main')).toHaveLength(1)
    const target = container.querySelector('#main-content')
    expect(target).not.toBeNull()
    expect(target!.closest('main')).not.toBeNull()
    expect(target!.getAttribute('tabindex')).toBe('-1')
  })

  // The rail used to sit in a stretched flex row with no sticky, so it scrolled
  // away on any long page — taking the model and version lines with it. The
  // mechanism is now a fixed, viewport-height container.
  it('keeps the sidebar in view on a long page', () => {
    const { container } = renderLayout('user')
    const rail = container.querySelector('[data-sidebar="sidebar"]')
    expect(rail).not.toBeNull()
    const fixedParent = rail!.closest('.fixed')
    expect(fixedParent, 'the rail must sit in a fixed container').not.toBeNull()
    expect(fixedParent!.className).toContain('inset-y-0')
  })

  // ⌘K was the only way in: invisible to anyone who never tried it, and
  // impossible on a phone.
  it('opens the command palette from a visible control', async () => {
    const user = userEvent.setup()
    renderLayout('user')
    await user.click(screen.getByRole('button', { name: /搜索页面或组合/ }))
    expect(await screen.findByLabelText('跳转到页面或组合')).toBeInTheDocument()
  })

  it('offers the same search as an icon where there is no room for the field', async () => {
    const user = userEvent.setup()
    renderLayout('user')
    await user.click(screen.getByRole('button', { name: '搜索' }))
    expect(await screen.findByLabelText('跳转到页面或组合')).toBeInTheDocument()
  })

  // The header names the page from the same handle.title the browser tab uses, so
  // the two cannot disagree about where you are.
  it('names the current page in the header', () => {
    renderLayout('user')
    // Once in the nav, once in the header.
    expect(screen.getAllByText('仪表盘').length).toBeGreaterThan(1)
  })

  // 修改口令 and 退出登录 were two unlabelled icon buttons sitting next to the bell
  // and the theme toggle — four adjacent glyphs, one of which logs you out.
  it('puts the account actions behind a labelled menu', async () => {
    const user = userEvent.setup()
    renderLayout('user')
    await user.click(screen.getByRole('button', { name: '账号菜单' }))
    expect(await screen.findByRole('menuitem', { name: /修改口令/ })).toBeInTheDocument()
    expect(screen.getByRole('menuitem', { name: /退出登录/ })).toBeInTheDocument()
  })
})

describe('AppLayout 初始口令提醒', () => {
  afterEach(() => cleanup())

  // The app is reachable over plain HTTP on a public IP and the default is a
  // constant in the source; nothing in the product ever mentioned it.
  it('管理员还在用初始口令时给出提醒', () => {
    renderLayout('admin', <div>home</div>, { using_default_passphrase: true })
    expect(screen.getByText(/管理员仍在使用初始口令/)).toBeInTheDocument()
  })

  /**
   * The status-bar inset has exactly one owner, and it is the header.
   *
   * The header is `sticky top-0`, so once the page moves it is the element
   * sitting against the physical top of an edge-to-edge WebView — which is why
   * it, and not the page, carries `pt-[var(--sa-top)]`. A banner rendered above
   * it therefore gets no inset at all: at rest it was the topmost element and
   * its two lines of text ran underneath the clock and the signal icons, while
   * the header below it held a status-bar-sized strip of nothing.
   *
   * Padding both would double the gap at rest, so the fix is order, not more
   * padding: the header goes first and everything else is content under it.
   */
  it('横幅排在头部下面，而不是压在状态栏上', () => {
    const restore = useMobileViewport()
    try {
      renderLayout('admin', <div>home</div>, { using_default_passphrase: true })
      const header = document.querySelector('header')!
      const banner = screen.getByText(/管理员仍在使用初始口令/)
      const follows = header.compareDocumentPosition(banner) & Node.DOCUMENT_POSITION_FOLLOWING
      expect(follows).toBeTruthy()
      // And the header is still the one carrying the inset.
      expect(header.className).toContain('pt-[var(--sa-top)]')
    } finally {
      restore()
    }
  })

  it('改过口令就不再提醒', () => {
    renderLayout('admin')
    expect(screen.queryByText(/管理员仍在使用初始口令/)).toBeNull()
  })

  // A normal user can neither see nor fix the admin's passphrase.
  it('普通用户不显示这条', () => {
    renderLayout('user', <div>home</div>, { using_default_passphrase: true })
    expect(screen.queryByText(/管理员仍在使用初始口令/)).toBeNull()
  })
})

/**
 * Nothing was restoring the scroll position: a data router does not do it until
 * something asks, so opening a page from row 25 of a list landed a thousand
 * pixels down, and going back lost the reader's place. See
 * lib/scroll-restoration for why the key is the pathname.
 */
describe('AppLayout 滚动位置', () => {
  beforeEach(() => {
    vi.mocked(window.scrollTo).mockClear()
  })

  function renderTwoPageApp() {
    const authStub: AuthContextValue = {
      user: { id: 'u1', name: 'tester', role: 'user' },
      status: 'authenticated',
      login: vi.fn(),
      logout: vi.fn(),
    }
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const router = createMemoryRouter(
      [
        {
          path: '/',
          element: <AppLayout />,
          children: [
            { index: true, element: <div>home-content</div>, handle: { title: '仪表盘' } },
            { path: 'second', element: <div>second-content</div>, handle: { title: '第二页' } },
          ],
        },
      ],
      { initialEntries: ['/'] },
    )
    render(
      <ThemeProvider>
        <QueryClientProvider client={qc}>
          <AuthContext.Provider value={authStub}>
            <TaskCenterContext.Provider value={taskCenterStub}>
              <RouterProvider router={router} />
            </TaskCenterContext.Provider>
          </AuthContext.Provider>
        </QueryClientProvider>
      </ThemeProvider>,
    )
    return router
  }

  it('打开另一个页面时回到顶部', async () => {
    const router = renderTwoPageApp()
    vi.mocked(window.scrollTo).mockClear()

    await act(async () => {
      await router.navigate('/second')
    })

    expect(screen.getByText('second-content')).toBeInTheDocument()
    // (0, 0) specifically: a page with nothing filed under its path opens at its
    // own top, not wherever the previous one had been scrolled to.
    expect(window.scrollTo).toHaveBeenCalledWith(0, 0)
  })
})

// The bar is about the whole app rather than a route, so it lives in the shell
// beside the passphrase banner. Mounted here, it is the only place a reader ever
// learns the figures on screen stopped being current.
describe('AppLayout 断网提示', () => {
  afterEach(() => {
    act(() => onlineManager.setOnline(true))
  })

  it('断网时在页面之外说出来', () => {
    renderLayout('user')
    expect(screen.queryByText(/网络已断开/)).toBeNull()

    act(() => onlineManager.setOnline(false))
    expect(screen.getByText(/网络已断开/)).toBeInTheDocument()
  })
})
