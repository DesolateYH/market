import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { NotificationsPage } from './NotificationsPage'

vi.mock('@/lib/notification-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/notification-api')>('@/lib/notification-api')
  return { ...actual, listNotifications: vi.fn(), markRead: vi.fn(), markAllRead: vi.fn(), deleteNotification: vi.fn() }
})
import { listNotifications } from '@/lib/notification-api'

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter><NotificationsPage /></MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('NotificationsPage', () => {
  beforeEach(() => {
    vi.mocked(listNotifications).mockResolvedValue([
      { id: 'n1', kind: 'alert', severity: 'warning', title: 'AAPL 告警', body_md: '价格跌破阈值', created_at: '2026-06-02T00:00:00Z' },
    ])
  })
  afterEach(() => cleanup())

  it('renders notifications', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 告警')).toBeInTheDocument())
    expect(screen.getByText('价格跌破阈值')).toBeInTheDocument()
  })

  it('shows mark-all-read button', async () => {
    renderPage()
    await waitFor(() => screen.getByText('AAPL 告警'))
    expect(screen.getByRole('button', { name: '全部已读' })).toBeInTheDocument()
  })

  it('filters to unread only when the toggle is clicked', async () => {
    renderPage()
    await waitFor(() => expect(listNotifications).toHaveBeenLastCalledWith(false))
    fireEvent.click(screen.getByRole('button', { name: /只看未读/ }))
    await waitFor(() => expect(listNotifications).toHaveBeenLastCalledWith(true))
  })

  it('shows error state with retry when loading fails', async () => {
    vi.mocked(listNotifications).mockRejectedValue(new Error('boom'))
    renderPage()
    await waitFor(() => expect(screen.getByText('加载失败')).toBeInTheDocument())
    expect(screen.getByRole('button', { name: '重试' })).toBeInTheDocument()
    expect(screen.queryByText('暂无通知。')).not.toBeInTheDocument()
  })
})
