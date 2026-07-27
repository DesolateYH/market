import { describe, expect, it, vi, afterEach } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import type { ReactNode } from 'react'
import { AuthContext, type AuthContextValue } from '@/components/auth-context'
import { RequireAuth } from '@/components/RequireAuth'
import { RequireAdmin } from '@/components/RequireAdmin'

function renderGuarded(auth: Partial<AuthContextValue>, guarded: ReactNode, at = '/secret') {
  const value = {
    user: null,
    status: 'authenticated',
    login: vi.fn(),
    logout: vi.fn(),
    ...auth,
  } as unknown as AuthContextValue
  return render(
    <AuthContext.Provider value={value}>
      <MemoryRouter initialEntries={[at]}>
        <Routes>
          <Route path="/secret" element={guarded} />
          <Route path="/login" element={<div>LOGIN</div>} />
          <Route path="/" element={<div>HOME</div>} />
        </Routes>
      </MemoryRouter>
    </AuthContext.Provider>,
  )
}

afterEach(() => cleanup())

describe('RequireAuth', () => {
  it('renders the page for an authenticated user', () => {
    renderGuarded({ status: 'authenticated', user: { id: 'u1', name: 'a', role: 'user' } }, <RequireAuth><div>SECRET</div></RequireAuth>)
    expect(screen.getByText('SECRET')).toBeInTheDocument()
  })

  it('redirects an unauthenticated visitor to the login page', () => {
    renderGuarded({ status: 'unauthenticated', user: null }, <RequireAuth><div>SECRET</div></RequireAuth>)
    expect(screen.getByText('LOGIN')).toBeInTheDocument()
    expect(screen.queryByText('SECRET')).not.toBeInTheDocument()
  })

  it('shows a spinner instead of flashing the login page while the session is still loading', () => {
    const { container } = renderGuarded({ status: 'loading', user: null }, <RequireAuth><div>SECRET</div></RequireAuth>)
    expect(screen.queryByText('LOGIN')).not.toBeInTheDocument()
    expect(screen.queryByText('SECRET')).not.toBeInTheDocument()
    expect(container.querySelector('.animate-spin')).not.toBeNull()
  })
})

describe('RequireAdmin', () => {
  it('renders the page for an admin', () => {
    renderGuarded({ status: 'authenticated', user: { id: 'u1', name: 'a', role: 'admin' } }, <RequireAdmin><div>ADMIN</div></RequireAdmin>)
    expect(screen.getByText('ADMIN')).toBeInTheDocument()
  })

  it('sends a regular user home instead of rendering the admin page', () => {
    renderGuarded({ status: 'authenticated', user: { id: 'u2', name: 'b', role: 'user' } }, <RequireAdmin><div>ADMIN</div></RequireAdmin>)
    expect(screen.getByText('HOME')).toBeInTheDocument()
    expect(screen.queryByText('ADMIN')).not.toBeInTheDocument()
  })

  it('sends a user with no session home too', () => {
    renderGuarded({ status: 'authenticated', user: null }, <RequireAdmin><div>ADMIN</div></RequireAdmin>)
    expect(screen.getByText('HOME')).toBeInTheDocument()
  })
})
