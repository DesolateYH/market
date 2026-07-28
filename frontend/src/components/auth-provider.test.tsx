import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, act } from '@testing-library/react'
import { AuthProvider } from './auth-provider'
import { useAuth } from './auth-context'
import { clearToken, getToken, setToken } from '@/lib/auth-token'
import { queryClient } from '@/lib/query-client'

vi.mock('@/lib/auth-api', () => ({
  fetchMe: vi.fn(),
  login: vi.fn(),
  logout: vi.fn(),
}))
import { fetchMe, login as loginApi, logout as logoutApi } from '@/lib/auth-api'

function Probe() {
  const { user, status, login, logout } = useAuth()
  return (
    <div>
      <span data-testid="status">{status}</span>
      <span data-testid="user">{user?.name ?? '—'}</span>
      <button type="button" onClick={() => void login('secret')}>login</button>
      <button type="button" onClick={() => void logout()}>logout</button>
    </div>
  )
}

function renderProvider() {
  return render(
    <AuthProvider>
      <Probe />
    </AuthProvider>,
  )
}

describe('AuthProvider', () => {
  beforeEach(() => {
    clearToken()
    vi.clearAllMocks()
  })
  afterEach(() => {
    cleanup()
    clearToken()
  })

  it('is unauthenticated without a token and never asks the server', () => {
    renderProvider()
    expect(screen.getByTestId('status')).toHaveTextContent('unauthenticated')
    expect(fetchMe).not.toHaveBeenCalled()
  })

  it('validates a stored token and reports the user', async () => {
    setToken('tok-1')
    vi.mocked(fetchMe).mockResolvedValue({ id: 'u1', name: '老王', role: 'user' })
    renderProvider()
    await waitFor(() => expect(screen.getByTestId('status')).toHaveTextContent('authenticated'))
    expect(screen.getByTestId('user')).toHaveTextContent('老王')
  })

  it('does not hang on a spinner when validation fails', async () => {
    // A 500 or a dropped connection at boot used to leave status='loading'
    // forever, because the effect never re-runs and the token stays put.
    setToken('tok-1')
    vi.mocked(fetchMe).mockRejectedValue(new Error('boom'))
    renderProvider()
    await waitFor(() => expect(screen.getByTestId('status')).toHaveTextContent('unauthenticated'))
  })

  it('signs in and stores the token', async () => {
    vi.mocked(loginApi).mockResolvedValue({ token: 'tok-new', account: { id: 'u1', name: '老王', role: 'user' } })
    renderProvider()
    await act(async () => {
      screen.getByRole('button', { name: 'login' }).click()
    })
    await waitFor(() => expect(screen.getByTestId('status')).toHaveTextContent('authenticated'))
    expect(getToken()).toBe('tok-new')
  })

  it('signs out locally even when the server call fails', async () => {
    setToken('tok-1')
    vi.mocked(fetchMe).mockResolvedValue({ id: 'u1', name: '老王', role: 'user' })
    vi.mocked(logoutApi).mockRejectedValue(new Error('offline'))
    renderProvider()
    await waitFor(() => expect(screen.getByTestId('status')).toHaveTextContent('authenticated'))

    await act(async () => {
      screen.getByRole('button', { name: 'logout' }).click()
    })
    await waitFor(() => expect(screen.getByTestId('status')).toHaveTextContent('unauthenticated'))
    expect(getToken()).toBeNull()
  })

  it('re-validates after a failed session is replaced by a fresh login', async () => {
    setToken('tok-old')
    vi.mocked(fetchMe).mockRejectedValue(new Error('boom'))
    renderProvider()
    await waitFor(() => expect(screen.getByTestId('status')).toHaveTextContent('unauthenticated'))

    vi.mocked(loginApi).mockResolvedValue({ token: 'tok-new', account: { id: 'u1', name: '新登录', role: 'user' } })
    await act(async () => {
      screen.getByRole('button', { name: 'login' }).click()
    })
    await waitFor(() => expect(screen.getByTestId('user')).toHaveTextContent('新登录'))
  })
})

describe('AuthProvider cache isolation between accounts', () => {
  beforeEach(() => {
    clearToken()
    vi.clearAllMocks()
  })
  afterEach(() => {
    cleanup()
    clearToken()
    queryClient.clear()
  })

  it('drops the cached data on logout so the next account cannot read it', async () => {
    // The QueryClient is a module singleton shared by every page. Without a
    // clear on logout, account B sees A's portfolios the moment it lands on the
    // dashboard — and for the first 30s (staleTime) they are not even refetched.
    queryClient.setQueryData(['portfolios'], [{ id: 'p1', name: 'A 的组合' }])
    vi.mocked(logoutApi).mockResolvedValue(undefined as never)

    renderProvider()
    await act(async () => {
      screen.getByRole('button', { name: 'logout' }).click()
    })

    expect(queryClient.getQueryData(['portfolios'])).toBeUndefined()
  })

  it('drops it on login too, in case the tab was left with another session', async () => {
    queryClient.setQueryData(['portfolios'], [{ id: 'p1', name: '上一个账号的组合' }])
    vi.mocked(loginApi).mockResolvedValue({ token: 't-new', account: { id: 'u2', name: 'B', role: 'user' } } as never)

    renderProvider()
    await act(async () => {
      screen.getByRole('button', { name: 'login' }).click()
    })

    expect(queryClient.getQueryData(['portfolios'])).toBeUndefined()
  })

  it('clears the cache even when the server logout call fails', async () => {
    queryClient.setQueryData(['portfolios'], [{ id: 'p1', name: 'A 的组合' }])
    vi.mocked(logoutApi).mockRejectedValue(new Error('offline'))

    renderProvider()
    await act(async () => {
      screen.getByRole('button', { name: 'logout' }).click()
    })

    expect(queryClient.getQueryData(['portfolios'])).toBeUndefined()
  })
})
