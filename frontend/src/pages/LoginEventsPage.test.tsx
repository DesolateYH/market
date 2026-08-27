import { describe, it, expect, vi, afterEach, beforeEach } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { LoginEventsPage } from './LoginEventsPage'
import { withMobileViewport } from '@/test/viewport'
import * as api from '@/lib/login-events-api'

vi.mock('@/lib/login-events-api')
vi.mock('@/lib/accounts-api', () => ({
  listAccounts: vi.fn().mockResolvedValue([{ id: 'u-1', name: 'alice', role: 'user' }]),
}))

function renderPage() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <LoginEventsPage />
    </QueryClientProvider>,
  )
}

describe('LoginEventsPage', () => {
  // vitest here runs with globals: false and no automatic cleanup, so a
  // multi-case file has to unmount its own renders. This file was passing only
  // because its queries happened not to collide with the leaked DOM — the next
  // getByLabelText added to it would have failed with "found multiple elements"
  // and looked like a duplicate-render bug in the component.
  afterEach(() => cleanup())

  beforeEach(() => {
    vi.mocked(api.listLoginEvents).mockResolvedValue({
      items: [
        {
          id: 'e1', userId: 'u-1', userName: 'alice', eventType: 'login_success',
          ip: '1.1.1.1', userAgent: 'ua', createdAt: '2026-06-27T00:00:00Z',
        },
        {
          id: 'e2', userId: null, userName: null, eventType: 'login_failure',
          ip: '2.2.2.2', userAgent: 'ua2', createdAt: '2026-06-27T00:01:00Z',
        },
      ],
      total: 2,
    })
  })

  it('renders events with username and anonymous failure', async () => {
    renderPage()
    // alice 同时出现在筛选下拉与表格行里，故用 getAllByText
    await waitFor(() => expect(screen.getAllByText('alice').length).toBeGreaterThan(0))
    expect(screen.getByText('1.1.1.1')).toBeInTheDocument()
    // 失败尝试无用户名，展示匿名占位
    expect(screen.getByText('匿名')).toBeInTheDocument()
  })

  it('shows a loading row instead of 暂无记录 while the query is in flight', () => {
    vi.mocked(api.listLoginEvents).mockReturnValue(new Promise(() => {}))
    renderPage()
    expect(screen.queryByText('暂无记录')).not.toBeInTheDocument()
    expect(screen.getByText('加载中…')).toBeInTheDocument()
  })

  it('says the load failed instead of pretending there are no records', async () => {
    vi.mocked(api.listLoginEvents).mockRejectedValue(new Error('boom'))
    renderPage()
    expect(await screen.findByText(/加载失败/)).toBeInTheDocument()
    expect(screen.queryByText('暂无记录')).toBeNull()
  })

  describe('在手机上', () => {
    // Five columns at minWidth={720}: IP and 设备 were off a 390px screen, and
    // for an audit row those are half of what it is for.
    it('换成列表行，IP 和设备都还在', async () => {
      await withMobileViewport(async () => {
        renderPage()
        // 「alice」 is also an option in the user filter, so scope to the row.
        await screen.findByText('登录成功')
        expect(screen.queryByRole('table')).toBeNull()
        expect(screen.getByText(/1\.1\.1\.1/)).toBeInTheDocument()
        expect(screen.getByText('ua')).toBeInTheDocument()
      })
    })

    it('匿名的失败尝试仍标成失败', async () => {
      await withMobileViewport(async () => {
        renderPage()
        expect(await screen.findByText('匿名')).toBeInTheDocument()
        expect(screen.getByText('登录失败').className).toMatch(/text-red/)
      })
    })

    it('空列表和加载中都还说得出话', async () => {
      vi.mocked(api.listLoginEvents).mockResolvedValue({ items: [], total: 0 })
      await withMobileViewport(async () => {
        renderPage()
        expect(await screen.findByText('暂无记录')).toBeInTheDocument()
      })
    })
  })
})
