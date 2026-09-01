import { expect, it, afterEach, beforeEach, vi } from 'vitest'
import { act, render, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { RouterProvider, createMemoryRouter } from 'react-router-dom'
import { ThemeProvider } from '@/components/theme-provider'
import { TaskCenterContext, type TaskCenterValue } from '@/components/task-center-context'
import { AuthContext, type AuthContextValue } from '@/components/auth-context'
import { AppLayout } from './AppLayout'

vi.mock('@/lib/me-api', () => ({
  getMyAIModel: vi.fn().mockResolvedValue({ provider: 'acp', model_label: 'x', ready: true }),
}))

const taskCenterStub = {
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

function renderApp() {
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
          { path: 'portfolios', element: <div>list</div>, handle: { title: '组合' } },
          { path: 'portfolios/:id', element: <div>detail</div>, handle: { title: '组合详情' } },
        ],
      },
    ],
    { initialEntries: ['/portfolios'] },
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

/** jsdom has no layout, so the router's `() => window.scrollY` has to be told. */
function scrolledTo(y: number) {
  Object.defineProperty(window, 'scrollY', { configurable: true, writable: true, value: y })
}

afterEach(() => {
  cleanup()
  scrolledTo(0)
  sessionStorage.clear()
})

beforeEach(() => {
  vi.mocked(window.scrollTo).mockClear()
  scrolledTo(0)
})

/**
 * Opening a page starts at the top of it, even one visited before.
 *
 * Keying saved positions on the pathname made every entry into a page a
 * restoration: scroll down inside a portfolio, go back to the list, tap the same
 * portfolio again, and it opened wherever you had been — past its own header,
 * summary and tab bar. Worse on a phone, where the page is several screens tall
 * and there is no window position to orient by, and worse again because the
 * restore runs while the page is still the loading skeleton, so the browser
 * clamps it to some third position that belongs to neither visit.
 */
it('opens a page the reader has been in before at its top', async () => {
  const router = renderApp()

  await act(async () => { await router.navigate('/portfolios/p1') })
  scrolledTo(800)
  await act(async () => { await router.navigate('/portfolios') })

  vi.mocked(window.scrollTo).mockClear()
  await act(async () => { await router.navigate('/portfolios/p1') })

  expect(window.scrollTo).toHaveBeenCalledWith(0, 0)
  expect(window.scrollTo).not.toHaveBeenCalledWith(0, 800)
})

// The half worth keeping: going back lands where the reader left off.
it('restores the list when the reader goes back to it', async () => {
  const router = renderApp()

  scrolledTo(650)
  await act(async () => { await router.navigate('/portfolios/p1') })
  vi.mocked(window.scrollTo).mockClear()
  await act(async () => { await router.navigate(-1) })

  expect(window.scrollTo).toHaveBeenCalledWith(0, 650)
})
