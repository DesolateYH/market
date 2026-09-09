import { describe, expect, it, afterEach, vi } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { ThemeProvider } from '@/components/theme-provider'
import { AuthContext, type AuthContextValue } from '@/components/auth-context'
import { MorePage } from './MorePage'

vi.mock('@/lib/me-api', () => ({
  getMyAIModel: vi.fn().mockResolvedValue({ provider: 'acp', model_label: 'Opus 4.8（默认）', ready: true }),
}))

function renderMore(role: 'user' | 'admin') {
  const authStub: AuthContextValue = {
    user: { id: 'u1', name: 'tester', role },
    status: 'authenticated',
    login: vi.fn(),
    logout: vi.fn(),
  }
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <ThemeProvider>
      <QueryClientProvider client={qc}>
        <AuthContext.Provider value={authStub}>
          <MemoryRouter>
            <MorePage />
          </MemoryRouter>
        </AuthContext.Provider>
      </QueryClientProvider>
    </ThemeProvider>,
  )
}

describe('MorePage', () => {
  afterEach(cleanup)

  it('lists the pages the bottom bar has no room for', () => {
    renderMore('user')
    for (const label of ['快速分析', '基金发现', '观察名单', '财经资讯', '判断记分卡', '调度', '报表']) {
      expect(screen.getByText(label)).toBeInTheDocument()
    }
  })

  // Listing them again would give the reader two routes to the same page one tap
  // apart, and make the bar look like it was missing something.
  it('leaves out what the bottom bar already shows', () => {
    renderMore('user')
    for (const label of ['仪表盘', '组合', '告警']) {
      expect(screen.queryByText(label)).toBeNull()
    }
  })

  it('shows the admin pages only to an admin', () => {
    renderMore('user')
    expect(screen.queryByText('账号管理')).toBeNull()
    cleanup()
    renderMore('admin')
    expect(screen.getByText('账号管理')).toBeInTheDocument()
    expect(screen.getByText('访问记录')).toBeInTheDocument()
  })

  // The phone header has room for three controls, so the toggle had to go
  // somewhere. Switching theme is not something you do mid-task.
  it('carries the theme toggle the header gave up', () => {
    renderMore('user')
    expect(screen.getByText('主题')).toBeInTheDocument()
  })

  /**
   * The page opens by naming the account it is showing.
   *
   * Every other tab in the bar is about the money; this one is the only place a
   * phone reader can act on the account itself. Without the identity block the
   * page is a list of links whose first line is 「投资」, and which account those
   * links belong to is behind an unlabelled glyph in the header — the same header
   * that on a shared or misremembered login is the one thing worth checking.
   */
  it('names the signed-in account and what it may do', () => {
    renderMore('user')
    expect(screen.getByText('tester')).toBeInTheDocument()
    expect(screen.getByText('普通用户')).toBeInTheDocument()
    cleanup()
    renderMore('admin')
    expect(screen.getByText('管理员')).toBeInTheDocument()
  })
})

/**
 * The page has to survive not knowing yet.
 *
 * `useAuth().user` is null until `/auth/me` answers, and every question this
 * page asks of it — the name, `role === 'admin'` — answers falsy for a null
 * user exactly the way it answers for a nameless normal user. So the untested
 * state is not "blank": it is a page that signs the account with an empty bold
 * line, tells the reader they are a 普通用户 before anyone has said so, and
 * leaves out the whole 管理 group only to splice it in once the answer lands.
 */
describe('MorePage before /auth/me answers', () => {
  afterEach(cleanup)

  // Its own stub: the suite above is about a user that has already been read,
  // and the whole point here is the window before that.
  function renderPending() {
    const authStub: AuthContextValue = {
      user: null,
      status: 'loading',
      login: vi.fn(),
      logout: vi.fn(),
    }
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    return render(
      <ThemeProvider>
        <QueryClientProvider client={qc}>
          <AuthContext.Provider value={authStub}>
            <MemoryRouter>
              <MorePage />
            </MemoryRouter>
          </AuthContext.Provider>
        </QueryClientProvider>
      </ThemeProvider>,
    )
  }

  // `role="status"` is a live region, so it takes no name from its content —
  // the announcement is the off-screen label, which is what a reader hears.
  it('says it is still reading rather than naming a role nobody granted', async () => {
    renderPending()
    expect(await screen.findByText('加载中')).toBeInTheDocument()
    expect(screen.queryByText('普通用户')).toBeNull()
    expect(screen.queryByText('管理员')).toBeNull()
  })

  // Whether there is a 管理 group at all is the answer being waited on, and a
  // menu that grows a card after it is on screen is one the reader has already
  // started reading.
  it('holds the menu back instead of laying it out as a non-admin', () => {
    renderPending()
    expect(screen.queryByText('快速分析')).toBeNull()
    expect(screen.queryByText('账号管理')).toBeNull()
  })

  // The placeholder must be a window, not a wall: a fix that never takes it
  // down passes the two cases above and shows nobody their menu.
  it('gives way to the real name, role and menu once the answer lands', () => {
    renderMore('admin')
    expect(screen.getByText('tester')).toBeInTheDocument()
    expect(screen.getByText('管理员')).toBeInTheDocument()
    expect(screen.getByText('账号管理')).toBeInTheDocument()
    expect(screen.queryByText('加载中')).toBeNull()
  })
})
