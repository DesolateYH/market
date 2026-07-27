import { describe, expect, it, afterEach, vi } from 'vitest'
import { lazy, type ReactNode } from 'react'
import { render, screen, cleanup, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Routes, Route } from 'react-router-dom'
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

function renderLayout(role: 'user' | 'admin', child: ReactNode = <div>home-content</div>) {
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
          <TaskCenterContext.Provider value={taskCenterStub}>
            <MemoryRouter initialEntries={['/']}>
              <Routes>
                <Route path="/" element={<AppLayout />}>
                  <Route index element={child} />
                </Route>
              </Routes>
            </MemoryRouter>
          </TaskCenterContext.Provider>
        </AuthContext.Provider>
      </QueryClientProvider>
    </ThemeProvider>,
  )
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

  it('opens the mobile drawer from the menu button', async () => {
    const user = userEvent.setup()
    renderLayout('user')
    await user.click(screen.getByRole('button', { name: '打开菜单' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText('仪表盘')).toBeInTheDocument()
  })
})
