import { describe, expect, it, vi, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { NotificationBell } from './NotificationBell'

vi.mock('@/lib/notification-api', () => ({ unreadCount: vi.fn() }))
import { unreadCount } from '@/lib/notification-api'

function renderBell() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter><NotificationBell /></MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('NotificationBell', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('links to the notification centre', async () => {
    vi.mocked(unreadCount).mockResolvedValue(0)
    renderBell()
    expect(screen.getByRole('link', { name: '通知' })).toHaveAttribute('href', '/notifications')
  })

  it('badges the unread count', async () => {
    vi.mocked(unreadCount).mockResolvedValue(3)
    renderBell()
    expect(await screen.findByText('3')).toBeInTheDocument()
  })

  it('caps a big backlog at 99+', async () => {
    vi.mocked(unreadCount).mockResolvedValue(250)
    renderBell()
    expect(await screen.findByText('99+')).toBeInTheDocument()
  })

  it('shows no badge when everything is read', async () => {
    vi.mocked(unreadCount).mockResolvedValue(0)
    renderBell()
    await waitFor(() => expect(unreadCount).toHaveBeenCalled())
    expect(screen.queryByText('0')).not.toBeInTheDocument()
  })

  it('stays quiet when the count cannot be loaded', async () => {
    vi.mocked(unreadCount).mockRejectedValue(new Error('offline'))
    renderBell()
    await waitFor(() => expect(unreadCount).toHaveBeenCalled())
    expect(screen.getByRole('link', { name: '通知' })).toBeInTheDocument()
  })
})
