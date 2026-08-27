import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { NotificationsPage } from './NotificationsPage'

vi.mock('@/lib/notification-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/notification-api')>('@/lib/notification-api')
  return {
    ...actual, listNotifications: vi.fn(), markRead: vi.fn(), markAllRead: vi.fn(),
    deleteNotification: vi.fn(), deleteReadNotifications: vi.fn().mockResolvedValue(3),
  }
})
import { deleteNotification, deleteReadNotifications, listNotifications, markRead } from '@/lib/notification-api'
import { acceptConfirm, rejectConfirm } from '@/test/confirm'
import { withMobileViewport } from '@/test/viewport'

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
    vi.mocked(markRead).mockClear().mockResolvedValue(undefined)
    vi.mocked(deleteNotification).mockClear().mockResolvedValue(undefined)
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

  it('badges the severity and links an alert to what that rule has fired', async () => {
    vi.mocked(listNotifications).mockResolvedValue([
      {
        id: 'n1', kind: 'alert', severity: 'critical', title: 'AAPL 告警', body_md: '价格跌破阈值',
        created_at: '2026-06-02T00:00:00Z', payload: { portfolio_id: 'p1', rule_id: 'a1' },
      },
    ] as never)
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 告警')).toBeInTheDocument())
    expect(screen.getByText('严重')).toBeInTheDocument()
    // The rule list under the portfolio tab is not what fired; the event list is —
    // and narrowed to the rule this notification is actually about, which is the
    // next question after reading it.
    expect(screen.getByRole('link', { name: /查看详情/ })).toHaveAttribute('href', '/alert-events?rule=a1')
  })

  // Older notifications predate the rule id in the payload; the book is still a
  // better answer than the whole history.
  it('falls back to the portfolio when the notification predates the rule id', async () => {
    vi.mocked(listNotifications).mockResolvedValue([
      {
        id: 'n1', kind: 'alert', severity: 'warning', title: '旧告警', body_md: '',
        created_at: '2026-01-02T00:00:00Z', payload: { portfolio_id: 'p1' },
      },
    ] as never)
    renderPage()
    await waitFor(() => expect(screen.getByText('旧告警')).toBeInTheDocument())
    expect(screen.getByRole('link', { name: /查看详情/ })).toHaveAttribute('href', '/alert-events?portfolio=p1')
  })

  it('links an alert without a portfolio to the event list, and a digest to the news page', async () => {
    vi.mocked(listNotifications).mockResolvedValue([
      { id: 'n1', kind: 'alert', severity: 'warning', title: '组合告警', body_md: '', created_at: '2026-06-02T00:00:00Z' },
      { id: 'n2', kind: 'system', severity: 'info', title: '资讯解读已更新', body_md: '', created_at: '2026-06-02T00:00:00Z', payload: { digest_id: 'd1' } },
    ] as never)
    renderPage()
    await waitFor(() => expect(screen.getByText('组合告警')).toBeInTheDocument())
    const links = screen.getAllByRole('link', { name: /查看详情/ })
    expect(links[0]).toHaveAttribute('href', '/alert-events')
    expect(links[1]).toHaveAttribute('href', '/news')
  })

  // The in-app copy always succeeds, so an email that never went out looks exactly
  // like one that did. Someone who set up SMTP for a stop-loss could go a month
  // without learning it was never delivered.
  it('说明这条只到了站内，以及为什么', async () => {
    vi.mocked(listNotifications).mockResolvedValue([
      {
        id: 'n1', kind: 'alert', severity: 'critical', title: '止损告警', body_md: '跌破 -15%',
        created_at: '2026-06-02T00:00:00Z',
        delivery_error: 'smtp：dial tcp: connection refused',
      },
    ] as never)
    renderPage()

    expect(await screen.findByText(/这条只到了站内：smtp：dial tcp: connection refused/)).toBeInTheDocument()
  })

  it('全部送达时不提这件事', async () => {
    vi.mocked(listNotifications).mockResolvedValue([
      {
        id: 'n1', kind: 'alert', severity: 'warning', title: '告警', body_md: '正文',
        created_at: '2026-06-02T00:00:00Z',
      },
    ] as never)
    renderPage()

    await waitFor(() => expect(screen.getByText('正文')).toBeInTheDocument())
    expect(screen.queryByText(/只到了站内/)).toBeNull()
  })

  it('gives the delete button an accessible name', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 告警')).toBeInTheDocument())
    expect(screen.getByRole('button', { name: '删除通知' })).toBeInTheDocument()
  })

  it('shows mark-all-read button', async () => {
    renderPage()
    await waitFor(() => screen.getByText('AAPL 告警'))
    expect(screen.getByRole('button', { name: '全部已读' })).toBeInTheDocument()
  })

  it('filters to unread only when the toggle is clicked', async () => {
    renderPage()
    await waitFor(() => expect(listNotifications).toHaveBeenLastCalledWith(false, 50))
    fireEvent.click(screen.getByRole('button', { name: /只看未读/ }))
    await waitFor(() => expect(listNotifications).toHaveBeenLastCalledWith(true, 50))
  })

  it('shows error state with retry when loading fails', async () => {
    vi.mocked(listNotifications).mockRejectedValue(new Error('boom'))
    renderPage()
    await waitFor(() => expect(screen.getByText('加载失败')).toBeInTheDocument())
    expect(screen.getByRole('button', { name: '重试' })).toBeInTheDocument()
    expect(screen.queryByText('暂无通知。')).not.toBeInTheDocument()
  })

  it('loads an older slice when the page comes back full', async () => {
    const user = userEvent.setup()
    const full = Array.from({ length: 50 }, (_, i) => ({
      id: `n${i}`, title: `通知 ${i}`, body_md: '', severity: 'info', read: false,
      created_at: '2026-07-27T00:00:00Z',
    }))
    vi.mocked(listNotifications).mockResolvedValue(full as never)
    renderPage()
    await waitFor(() => expect(screen.getByText('通知 0')).toBeInTheDocument())
    await user.click(screen.getByRole('button', { name: '加载更多' }))
    await waitFor(() => expect(vi.mocked(listNotifications).mock.calls.at(-1)?.[1]).toBe(100))
  })

  it('marks the notifications it just rendered as read, and leaves the rest alone', async () => {
    vi.mocked(listNotifications).mockResolvedValue([
      { id: 'n1', kind: 'alert', severity: 'warning', title: '未读一', body_md: '', created_at: '2026-06-02T00:00:00Z' },
      { id: 'n2', kind: 'alert', severity: 'info', title: '已读一', body_md: '', created_at: '2026-06-01T00:00:00Z', read_at: '2026-06-01T01:00:00Z' },
    ] as never)
    renderPage()
    await waitFor(() => expect(markRead).toHaveBeenCalledWith('n1'))
    expect(markRead).toHaveBeenCalledTimes(1) // the already-read one is not touched
  })

  it('does not re-mark the same notification on a later render', async () => {
    renderPage()
    await waitFor(() => expect(markRead).toHaveBeenCalledWith('n1'))
    fireEvent.click(screen.getByRole('button', { name: /只看未读/ }))
    await waitFor(() => expect(listNotifications).toHaveBeenLastCalledWith(true, 50))
    await waitFor(() => expect(markRead).toHaveBeenCalledTimes(1))
  })

  it('asks before deleting a single notification', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 告警')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '删除通知' }))
    await screen.findByRole('dialog')
    rejectConfirm()
    expect(deleteNotification).not.toHaveBeenCalled()

    fireEvent.click(screen.getByRole('button', { name: '删除通知' }))
    await screen.findByRole('dialog')
    acceptConfirm()
    await waitFor(() => expect(deleteNotification).toHaveBeenCalledWith('n1'))
  })

  it('clears the read notifications after confirming', async () => {
    renderPage()
    await waitFor(() => expect(listNotifications).toHaveBeenCalled())

    fireEvent.click(screen.getByRole('button', { name: /清空已读/ }))
    await screen.findByRole('dialog')
    acceptConfirm()
    await waitFor(() => expect(deleteReadNotifications).toHaveBeenCalled())
  })

  it('does nothing when the confirm is dismissed', async () => {
    vi.mocked(deleteReadNotifications).mockClear() // calls carry over between tests here
    renderPage()
    await waitFor(() => expect(listNotifications).toHaveBeenCalled())
    fireEvent.click(screen.getByRole('button', { name: /清空已读/ }))
    await screen.findByRole('dialog')
    rejectConfirm()
    expect(deleteReadNotifications).not.toHaveBeenCalled()
  })

  describe('在手机上', () => {
    const withPayload = [{
      id: 'n1', kind: 'alert', severity: 'critical' as const,
      title: '核心组合回撤超过 -10%', body_md: '组合回撤 -12.3%，超过阈值 -10%',
      created_at: '2026-06-02T00:00:00Z', payload: { portfolio_id: 'p1', rule_id: 'a1' },
    }]

    // A Card per notification is ~150px, i.e. two and a half to a screen for a
    // list of one-line events.
    it('换成列表行，整行就是「查看详情」', async () => {
      vi.mocked(listNotifications).mockResolvedValue(withPayload as never)
      await withMobileViewport(async () => {
        renderPage()
        const row = await screen.findByRole('link', { name: /核心组合回撤超过 -10%/ })
        expect(row).toHaveAttribute('href', '/alert-events?rule=a1')
        expect(row).toHaveTextContent('严重')
        expect(row).toHaveTextContent('组合回撤 -12.3%，超过阈值 -10%')
        // The separate 「查看详情 →」 link is what the whole row now is.
        expect(screen.queryByRole('link', { name: /查看详情/ })).toBeNull()
      })
    })

    // The page already marks rows read as they render — that is what the bell's
    // count means — so the button was a second way to do something that had
    // already happened, paid for in the width of the title.
    it('去掉每行的「标记已读」，把宽度还给标题', async () => {
      vi.mocked(listNotifications).mockResolvedValue(withPayload as never)
      await withMobileViewport(async () => {
        renderPage()
        await screen.findByText('核心组合回撤超过 -10%')
        expect(screen.queryByRole('button', { name: '标记已读' })).toBeNull()
        // 全部已读 is a page action and stays.
        expect(screen.getByRole('button', { name: '全部已读' })).toBeInTheDocument()
      })
    })

    // Deleting is the one thing here that cannot be undone, so it keeps its own
    // control and its own confirmation.
    it('删除仍是单独按钮，且仍要确认', async () => {
      vi.mocked(listNotifications).mockResolvedValue(withPayload as never)
      await withMobileViewport(async () => {
        renderPage()
        fireEvent.click(await screen.findByRole('button', { name: /删除通知 核心组合回撤超过 -10%/ }))
        await screen.findByRole('dialog')
        await acceptConfirm()
        await waitFor(() => expect(deleteNotification).toHaveBeenCalledWith('n1'))
      })
    })

    // An email that never arrived otherwise looks exactly like one that did.
    it('保留「这条只到了站内」', async () => {
      vi.mocked(listNotifications).mockResolvedValue([
        { ...withPayload[0], delivery_error: 'SMTP 认证失败' },
      ] as never)
      await withMobileViewport(async () => {
        renderPage()
        expect(await screen.findByText(/这条只到了站内：SMTP 认证失败/)).toBeInTheDocument()
      })
    })
  })
})
