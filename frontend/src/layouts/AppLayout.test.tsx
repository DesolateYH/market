import { describe, expect, it, afterEach, vi } from 'vitest'
import { render, screen, cleanup, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Routes, Route } from 'react-router-dom'
import { ThemeProvider } from '@/components/theme-provider'
import { TaskCenterContext, type TaskCenterValue } from '@/components/task-center-context'
import { AuthContext, type AuthContextValue } from '@/components/auth-context'
import { AppLayout } from './AppLayout'

function makeAuthStub(role: 'user' | 'admin'): AuthContextValue {
  return {
    user: { id: 'u1', name: 'tester', role },
    status: 'authenticated',
    login: vi.fn(),
    logout: vi.fn(),
  }
}

const authStub: AuthContextValue = makeAuthStub('user')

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

function renderLayout(auth: AuthContextValue = authStub) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <ThemeProvider>
      <QueryClientProvider client={qc}>
        <AuthContext.Provider value={auth}>
          <TaskCenterContext.Provider value={taskCenterStub}>
            <MemoryRouter initialEntries={['/']}>
              <Routes>
                <Route path="/" element={<AppLayout />}>
                  <Route index element={<div>home-content</div>} />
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
    renderLayout()
    expect(screen.getByText('home-content')).toBeInTheDocument()
    // sidebar nav present (desktop)
    expect(screen.getAllByText('仪表盘').length).toBeGreaterThan(0)
  })

  it('shows admin-only nav for admins, hides it for regular users', () => {
    renderLayout(makeAuthStub('admin'))
    expect(screen.getAllByText('访问记录').length).toBeGreaterThan(0)
    expect(screen.getAllByText('账号管理').length).toBeGreaterThan(0)
    cleanup()
    renderLayout(makeAuthStub('user'))
    expect(screen.queryByText('访问记录')).not.toBeInTheDocument()
  })

  it('opens the mobile drawer from the menu button', async () => {
    const user = userEvent.setup()
    renderLayout()
    await user.click(screen.getByRole('button', { name: '打开菜单' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText('设置')).toBeInTheDocument()
  })
})
