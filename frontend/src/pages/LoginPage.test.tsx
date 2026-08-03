import { describe, expect, it, vi, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { AuthContext, type AuthContextValue } from '@/components/auth-context'
import { LoginPage } from './LoginPage'

function renderLogin(auth: Partial<AuthContextValue>, state?: unknown) {
  const value = {
    user: null,
    status: 'unauthenticated',
    login: vi.fn(),
    logout: vi.fn(),
    ...auth,
  } as unknown as AuthContextValue
  return render(
    <AuthContext.Provider value={value}>
      <MemoryRouter initialEntries={[{ pathname: '/login', state }]}>
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route path="/" element={<div>HOME</div>} />
          <Route path="/alerts" element={<div>ALERTS</div>} />
        </Routes>
      </MemoryRouter>
    </AuthContext.Provider>,
  )
}

afterEach(() => cleanup())

describe('LoginPage', () => {
  it('signs in with the entered passphrase and lands on the home page', async () => {
    const login = vi.fn().mockResolvedValue(undefined)
    renderLogin({ login })
    fireEvent.change(screen.getByLabelText('口令'), { target: { value: 'secret-1' } })
    fireEvent.click(screen.getByRole('button', { name: '登录' }))
    await waitFor(() => expect(login).toHaveBeenCalledWith('secret-1'))
    await waitFor(() => expect(screen.getByText('HOME')).toBeInTheDocument())
  })

  it('returns to the page the guard came from', async () => {
    const login = vi.fn().mockResolvedValue(undefined)
    renderLogin({ login }, { from: { pathname: '/alerts' } })
    fireEvent.change(screen.getByLabelText('口令'), { target: { value: 'secret-1' } })
    fireEvent.click(screen.getByRole('button', { name: '登录' }))
    await waitFor(() => expect(screen.getByText('ALERTS')).toBeInTheDocument())
  })

  it('shows the server message and stays put on a wrong passphrase', async () => {
    const login = vi.fn().mockRejectedValue(new Error('口令错误'))
    renderLogin({ login })
    fireEvent.change(screen.getByLabelText('口令'), { target: { value: 'nope' } })
    fireEvent.click(screen.getByRole('button', { name: '登录' }))
    expect(await screen.findByText('口令错误')).toBeInTheDocument()
    expect(screen.queryByText('HOME')).not.toBeInTheDocument()
    // The button must come back so a second attempt is possible.
    await waitFor(() => expect(screen.getByRole('button', { name: '登录' })).toBeEnabled())
  })

  it('bounces an already-signed-in visitor away from the login page', async () => {
    renderLogin({ status: 'authenticated', user: { id: 'u1', name: 'a', role: 'user' } })
    await waitFor(() => expect(screen.getByText('HOME')).toBeInTheDocument())
  })
})

// The submit button keeps focus, so a message merely inserted into the DOM is
// never announced — the user hears nothing and presses Enter again.
describe('LoginPage feedback', () => {
  it('announces a rejected passphrase', async () => {
    const login = vi.fn().mockRejectedValue(new Error('口令错误'))
    renderLogin({ login })
    fireEvent.change(screen.getByLabelText('口令'), { target: { value: 'nope' } })
    fireEvent.click(screen.getByRole('button', { name: '登录' }))
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('口令错误')
  })
})
