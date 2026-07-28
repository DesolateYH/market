import { afterEach, describe, expect, it } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Link, Outlet, RouterProvider, createMemoryRouter } from 'react-router-dom'
import { DocumentTitle } from './DocumentTitle'
import { APP_NAME } from '@/lib/page-title'

function renderAt(path: string) {
  const router = createMemoryRouter(
    [
      {
        path: '/',
        element: (
          <>
            <DocumentTitle />
            <Link to="/alerts">告警</Link>
            <Outlet />
          </>
        ),
        handle: { title: undefined },
        children: [
          { index: true, element: <div>dash</div>, handle: { title: '仪表盘' } },
          { path: 'alerts', element: <div>alerts</div>, handle: { title: '告警' } },
          { path: 'plain', element: <div>plain</div> },
        ],
      },
    ],
    { initialEntries: [path] },
  )
  return render(<RouterProvider router={router} />)
}

describe('DocumentTitle', () => {
  afterEach(cleanup)

  it('names the browser tab after the current page', async () => {
    renderAt('/')
    expect(document.title).toBe(`仪表盘 · ${APP_NAME}`)
  })

  it('follows navigation', async () => {
    const user = userEvent.setup()
    renderAt('/')
    await user.click(screen.getByRole('link', { name: '告警' }))
    expect(document.title).toBe(`告警 · ${APP_NAME}`)
  })

  it('falls back to the app name on a route without a title', () => {
    renderAt('/plain')
    expect(document.title).toBe(APP_NAME)
  })
})
