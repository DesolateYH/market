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
