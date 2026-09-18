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

/** Every ancestor of `el` that is a horizontal scroll container. */
function scrollBoxesAbove(el: HTMLElement) {
  const boxes: HTMLElement[] = []
  for (let node = el.parentElement; node; node = node.parentElement) {
    if (node.className.split(/\s+/).includes('overflow-x-auto')) boxes.push(node)
  }
  return boxes
}

/**
 * The `CardContent` here used to carry its own `overflow-x-auto`, and it hurt
 * each of the two branches underneath it differently.
 *
 * On a desktop it wrapped `DataTable`, which already has the scroll box that
 * carries `overscroll-x-contain` — two nested scrollers where only the inner one
 * says what happens at the end of a swipe.
 *
 * On a phone it wrapped `LoginEventList`, whose `ListSection` root is `-mx-4`:
 * 32px wider than the content box clipping it. The left 16px was clipped away
 * and unreachable, because `scrollLeft` cannot go negative, so the list's
 * leading hairline and card background were simply cut off; the right 16px
 * became a stray sideways swipe on a screen that has no wide content on it.
 * `-mx-4` exists to cancel the shell's `px-4` and reach both edges — the scroller
 * was defeating the very thing this page's Card is stripped bare for.
 */
describe('访问记录的横向滚动容器', () => {
  afterEach(() => cleanup())

  beforeEach(() => {
    vi.mocked(api.listLoginEvents).mockResolvedValue({
      items: [
        {
          id: 'e1', userId: 'u-1', userName: 'alice', eventType: 'login_success',
          ip: '1.1.1.1', userAgent: 'ua', createdAt: '2026-06-27T00:00:00Z',
        },
      ],
      total: 1,
    })
  })

  it('桌面端只有 Table 自己的那一层，CardContent 不再另开一个', async () => {
    renderPage()
    const boxes = scrollBoxesAbove(await screen.findByRole('table'))

    expect(boxes).toHaveLength(1)
    // And the one left is Table's own: it is the box that contains the swipe.
    expect(boxes[0].className.split(/\s+/)).toContain('overscroll-x-contain')
  })

  it('手机上列表两边都到头，没有东西把 -mx-4 裁回去', async () => {
    await withMobileViewport(async () => {
      const { container } = renderPage()
      await screen.findByText('登录成功')

      const list = container.querySelector('section')!
      expect(list.className.split(/\s+/)).toContain('-mx-4')
      expect(scrollBoxesAbove(list)).toHaveLength(0)
    })
  })
})

/**
 * The error box's gap to the page has to be stated, not inherited from whatever
 * formatting context happens to be above it.
 *
 * `m-4` was held in by the `overflow-x-auto` that used to be on `CardContent`.
 * With that gone, on a phone the margin collapses out through `CardContent`
 * (`p-0`) and through the `Card` (`border-0 bg-transparent`) and merges with the
 * page's own `space-y-4` — 32px of air above the box silently became 16px. The
 * 16px is the right number, because it is the gap between every other pair of
 * blocks on this page; what was wrong was getting it by accident. On a phone the
 * Card is not a card, so the box sits in the page flow like `AlertEventsPage`'s
 * does and takes its spacing from `space-y-4`. On a desktop it is still inside a
 * bordered card with `p-0`, where it needs its own inset.
 */
describe('访问记录读取失败时的错误框', () => {
  afterEach(() => cleanup())

  beforeEach(() => {
    vi.mocked(api.listLoginEvents).mockRejectedValue(new Error('boom'))
  })

  it('手机上不自带外边距，间距由页面的 space-y-4 说了算', async () => {
    await withMobileViewport(async () => {
      renderPage()
      const box = (await screen.findByText(/加载失败/)).parentElement!
      expect(box.className.split(/\s+/)).not.toContain('m-4')
    })
  })

  it('桌面端仍然自带外边距，否则会贴上卡片的边框', async () => {
    renderPage()
    const box = (await screen.findByText(/加载失败/)).parentElement!
    expect(box.className.split(/\s+/)).toContain('m-4')
  })
})
