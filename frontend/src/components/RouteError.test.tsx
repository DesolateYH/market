import { describe, expect, it, vi, afterEach } from 'vitest'
import { render, screen, cleanup, fireEvent } from '@testing-library/react'
import { RouterProvider, createMemoryRouter } from 'react-router-dom'
import { RouteError } from './RouteError'

function Boom(): never {
  throw new Error('渲染炸了')
}

function renderWithError(element: React.ReactElement) {
  const router = createMemoryRouter(
    [
      { path: '/', element: <div>HOME</div> },
      { path: '/boom', element, errorElement: <RouteError /> },
    ],
    { initialEntries: ['/boom'] },
  )
  return render(<RouterProvider router={router} />)
}

describe('RouteError', () => {
  afterEach(() => {
    cleanup()
    vi.restoreAllMocks()
  })

  it('replaces a crashed page with a readable error and a way out', () => {
    // React logs the caught error; keep the test output clean.
    vi.spyOn(console, 'error').mockImplementation(() => {})
    renderWithError(<Boom />)
    expect(screen.getByText('页面出错了')).toBeInTheDocument()
    expect(screen.getByText('渲染炸了')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '重新加载' })).toBeInTheDocument()
  })

  it('navigates home instead of leaving the user stuck', () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    renderWithError(<Boom />)
    fireEvent.click(screen.getByRole('button', { name: '返回首页' }))
    expect(screen.getByText('HOME')).toBeInTheDocument()
  })

  it('treats an unknown URL as a missing page, not a crash', () => {
    const router = createMemoryRouter(
      [{ path: '/', element: <div>HOME</div>, errorElement: <RouteError /> }],
      { initialEntries: ['/no-such-place'] },
    )
    render(<RouterProvider router={router} />)
    expect(screen.getByText('页面不存在')).toBeInTheDocument()
    // Reloading a URL that does not exist just shows the same thing again.
    expect(screen.queryByRole('button', { name: '重新加载' })).toBeNull()
    expect(screen.getByRole('button', { name: '返回首页' })).toBeInTheDocument()
  })
})
