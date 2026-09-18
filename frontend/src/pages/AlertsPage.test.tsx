import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { AlertsPage } from './AlertsPage'
import { withMobileViewport } from '@/test/viewport'

vi.mock('sonner', () => ({ toast: Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() }) }))
vi.mock('@/lib/alert-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/alert-api')>('@/lib/alert-api')
  return {
    ...actual,
    listAlerts: vi.fn(), updateAlert: vi.fn(), deleteAlert: vi.fn(), testAlert: vi.fn(), createAlert: vi.fn(),
  }
})
vi.mock('@/lib/portfolio-api', () => ({ listPortfolios: vi.fn() }))
import { toast } from 'sonner'
import { listAlerts, deleteAlert, testAlert, createAlert } from '@/lib/alert-api'
import { listPortfolios } from '@/lib/portfolio-api'
import { acceptConfirm, rejectConfirm } from '@/test/confirm'

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter><AlertsPage /></MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('AlertsPage', () => {
  beforeEach(() => {
    vi.mocked(listAlerts).mockResolvedValue([
      {
        id: 'a1', portfolio_id: 'p1', name: 'drop', metric: 'holding_price_abs', comparator: 'lt',
        threshold: 150, code: 'AAPL', severity: 'warning', channels: ['inapp'], cooldown_minutes: 60,
        enabled: true, created_at: '', updated_at: '',
      },
    ])
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: '核心组合' },
      { id: 'p2', name: '卫星组合' },
    ] as never)
  })
  afterEach(() => cleanup())

  it('names the portfolio each rule watches and links to it', async () => {
    renderPage()
    expect(await screen.findByRole('link', { name: '核心组合' })).toHaveAttribute(
      'href',
      '/portfolios/p1?tab=overview',
    )
  })

  it('spells out the notification channels in Chinese', async () => {
    vi.mocked(listAlerts).mockResolvedValue([
      {
        id: 'a1', portfolio_id: 'p1', name: 'drop', metric: 'holding_price_abs', comparator: 'lt',
        threshold: 150, code: 'AAPL', severity: 'warning', channels: ['inapp', 'smtp'], cooldown_minutes: 60,
        enabled: true, created_at: '', updated_at: '',
      },
    ])
    renderPage()
    expect(await screen.findByText(/渠道：站内通知、邮件/)).toBeInTheDocument()
    expect(screen.queryByText(/inapp/)).not.toBeInTheDocument()
  })

  it('links a rule to the events it has fired', async () => {
    renderPage()
    expect(await screen.findByRole('link', { name: '触发记录' })).toHaveAttribute(
      'href',
      '/alert-events?rule=a1',
    )
  })

  it('badges every severity a rule can carry', async () => {
    vi.mocked(listAlerts).mockResolvedValue(
      (['info', 'warning', 'critical'] as const).map((severity, i) => ({
        id: `a${i}`, portfolio_id: 'p1', name: `rule ${severity}`, metric: 'holding_price_abs',
        comparator: 'lt', threshold: 150, code: 'AAPL', severity, channels: ['inapp'],
        cooldown_minutes: 60, enabled: true, created_at: '', updated_at: '',
      })),
    )
    renderPage()
    expect(await screen.findByText('信息')).toBeInTheDocument()
    expect(screen.getByText('警告')).toBeInTheDocument()
    expect(screen.getByText('严重')).toBeInTheDocument()
  })

  it('duplicates a rule as a disabled copy', async () => {
    vi.mocked(createAlert).mockResolvedValue({ id: 'a2' })
    renderPage()
    await waitFor(() => expect(screen.getByText('drop')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '复制' }))
    await waitFor(() =>
      expect(createAlert).toHaveBeenCalledWith({
        portfolio_id: 'p1',
        name: 'drop 副本',
        metric: 'holding_price_abs',
        comparator: 'lt',
        threshold: 150,
        code: 'AAPL',
        severity: 'warning',
        channels: ['inapp'],
        cooldown_minutes: 60,
        // A copy carries the original's quiet window; the fixture has none.
        quiet_from: '',
        quiet_to: '',
        // A copy starts disabled so an unedited duplicate can't fire.
        enabled: false,
      }),
    )
  })

  it('reports a failed duplicate', async () => {
    vi.mocked(createAlert).mockRejectedValue(new Error('boom'))
    renderPage()
    await waitFor(() => expect(screen.getByText('drop')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '复制' }))
    await waitFor(() => expect(vi.mocked(toast.error)).toHaveBeenCalled())
  })

  it('renders alert rule cards', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('drop')).toBeInTheDocument())
    expect(screen.getByText(/持仓价格阈值/)).toBeInTheDocument()
  })

  it('shows enabled toggle + test button', async () => {
    renderPage()
    await waitFor(() => screen.getByText('drop'))
    expect(screen.getByText(/已启用/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '试跑' })).toBeInTheDocument()
  })

  it('shows the severity badge on a rule card', async () => {
    renderPage()
    await waitFor(() => screen.getByText('drop'))
    expect(screen.getByText('警告')).toBeInTheDocument()
  })

  it('shows when a rule last triggered', async () => {
    vi.mocked(listAlerts).mockResolvedValue([
      {
        id: 'a1', portfolio_id: 'p1', name: 'drop', metric: 'holding_price_abs', comparator: 'lt',
        threshold: 150, code: 'AAPL', severity: 'warning', channels: ['inapp'], cooldown_minutes: 60,
        enabled: true, created_at: '', updated_at: '', last_triggered_at: '2026-01-02T03:04:05Z',
      },
    ])
    renderPage()
    await waitFor(() => screen.getByText('drop'))
    expect(screen.getByText(/上次触发/)).toBeInTheDocument()
  })

  it('confirms before deleting and skips the call when cancelled', async () => {
    renderPage()
    await waitFor(() => screen.getByText('drop'))
    fireEvent.click(screen.getByRole('button', { name: '删除' }))
    await screen.findByRole('dialog')
    rejectConfirm()
    expect(vi.mocked(deleteAlert)).not.toHaveBeenCalled()

    fireEvent.click(screen.getByRole('button', { name: '删除' }))
    await screen.findByRole('dialog')
    acceptConfirm()
    await waitFor(() => expect(vi.mocked(deleteAlert)).toHaveBeenCalledWith('a1'))
  })

  it('shows the test-rule result as a toast, not a blocking alert', async () => {
    vi.mocked(testAlert).mockResolvedValue({ would_trigger: true, message: '当前价低于阈值' } as never)
    renderPage()
    await waitFor(() => screen.getByText('drop'))
    fireEvent.click(screen.getByRole('button', { name: '试跑' }))
    await waitFor(() =>
      expect(vi.mocked(toast)).toHaveBeenCalledWith('会触发', { description: '当前价低于阈值' }),
    )
  })

  it('shows a rule\'s quiet window so a muted rule is not mistaken for a broken one', async () => {
    vi.mocked(listAlerts).mockResolvedValue([
      {
        id: 'a1', portfolio_id: 'p1', name: '夜间静音', metric: 'portfolio_price_pct', comparator: 'lt',
        threshold: -3, code: '', severity: 'warning', channels: ['inapp', 'smtp'], cooldown_minutes: 60,
        quiet_from: '22:00', quiet_to: '08:00', enabled: true, created_at: '', updated_at: '',
      },
    ] as never)
    renderPage()
    expect(await screen.findByText(/免打扰 22:00–08:00/)).toBeInTheDocument()
  })

  it('says rules are checked automatically, so nobody goes looking for a schedule', async () => {
    renderPage()
    expect(await screen.findByText(/每 15 分钟自动检查一次/)).toBeInTheDocument()
  })
})

describe('AlertsPage 归档组合的规则', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // Archiving drops the book out of the background sweep, so the rule stops firing
  // while still reading 已启用. A silently dead alert is worse than none.
  it('说明归档组合上的规则不会再触发', async () => {
    vi.mocked(listAlerts).mockResolvedValue([
      {
        id: 'a1', portfolio_id: 'p1', name: '止损', metric: 'holding_gain_pct',
        comparator: 'lt', threshold: -10, code: '600519', severity: 'warning',
        channels: ['inapp'], cooldown_minutes: 60, enabled: true,
        portfolio_archived: true, created_at: '', updated_at: '',
      },
    ] as never)
    renderPage()

    expect(await screen.findByText(/所属组合已归档，这条规则不会再触发/)).toBeInTheDocument()
  })

  it('组合还在时不显示这句话', async () => {
    vi.mocked(listAlerts).mockResolvedValue([
      {
        id: 'a1', portfolio_id: 'p1', name: '止损', metric: 'holding_gain_pct',
        comparator: 'lt', threshold: -10, code: '600519', severity: 'warning',
        channels: ['inapp'], cooldown_minutes: 60, enabled: true,
        created_at: '', updated_at: '',
      },
    ] as never)
    renderPage()

    await waitFor(() => expect(screen.getByText('止损')).toBeInTheDocument())
    expect(screen.queryByText(/所属组合已归档/)).toBeNull()
  })
})

describe('AlertsPage 触发频率', () => {
  const base = {
    id: 'a1', portfolio_id: 'p1', name: '止损', metric: 'holding_gain_pct',
    comparator: 'lt', threshold: -10, code: '600519', severity: 'warning',
    channels: ['inapp'], cooldown_minutes: 60, enabled: true,
    created_at: '2020-01-01T00:00:00Z', updated_at: '',
  }
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // A rule firing daily is noise you learn to ignore — and nothing on this page
  // said so, because the count lived only on the events page.
  it('把刷屏的规则标出来', async () => {
    vi.mocked(listAlerts).mockResolvedValue([{ ...base, recent_fired_count: 41 }] as never)
    renderPage()

    expect(await screen.findByText(/近 30 天内触发 41 次/)).toBeInTheDocument()
    expect(screen.getByText(/这个频率更像噪音/)).toBeInTheDocument()
  })

  // The other end of the same signal: a threshold nothing can reach.
  it('从没触发过的老规则提示检查阈值', async () => {
    vi.mocked(listAlerts).mockResolvedValue([{ ...base, recent_fired_count: 0 }] as never)
    renderPage()

    expect(await screen.findByText(/近 30 天内没有触发过/)).toBeInTheDocument()
    expect(screen.getByText(/检查一下阈值和标的代码/)).toBeInTheDocument()
  })

  // A rule created two days ago has not had time to fire, which is not the same as a
  // threshold that cannot be reached. The window comes from the server, which has a
  // clock — deriving it here would be an impure read during render.
  it('新建的规则不因为没响过就被质疑', async () => {
    vi.mocked(listAlerts).mockResolvedValue([
      { ...base, fired_window_days: 2, recent_fired_count: 0 },
    ] as never)
    renderPage()

    expect(await screen.findByText(/建规则以来的 2 天内没有触发过/)).toBeInTheDocument()
    expect(screen.queryByText(/检查一下阈值/)).toBeNull()
  })

  // A rule created today has no window to be judged by, and 「0 天内没有触发过」 would
  // be a sentence about nothing.
  it('当天建的规则说自己还没有可比的时间窗', async () => {
    vi.mocked(listAlerts).mockResolvedValue([
      { ...base, fired_window_days: 0, recent_fired_count: 0 },
    ] as never)
    renderPage()

    expect(await screen.findByText(/刚建好，还没有可比的时间窗/)).toBeInTheDocument()
    expect(screen.queryByText(/没有触发过/)).toBeNull()
  })

  // A count that could not be read is not a rule that has never gone off.
  it('读不到次数时不说 0 次', async () => {
    vi.mocked(listAlerts).mockResolvedValue([{ ...base, fired_count_unknown: true }] as never)
    renderPage()

    expect(await screen.findByText(/触发次数这次没读出来/)).toBeInTheDocument()
    expect(screen.queryByText(/没有触发过/)).toBeNull()
  })

  // An archived book stops the sweep, so "check your threshold" would be wrong
  // advice — the reason it is quiet is already stated above it.
  it('归档组合上的安静规则不再叫人查阈值', async () => {
    vi.mocked(listAlerts).mockResolvedValue([
      { ...base, portfolio_archived: true, recent_fired_count: 0 },
    ] as never)
    renderPage()

    expect(await screen.findByText(/近 30 天内没有触发过/)).toBeInTheDocument()
    expect(screen.queryByText(/检查一下阈值/)).toBeNull()
  })
})

/**
 * A rule's threshold is `float64` too, and it is not always typed by hand: the
 * assistant proposes one, and a proposal derived from a position's cost arrives
 * with every digit the division produced. It is printed in the rule's own
 * subtitle on both surfaces.
 */
describe('AlertsPage 没有除尽的阈值', () => {
  beforeEach(() => {
    vi.mocked(listAlerts).mockResolvedValue([
      {
        id: 'a1', portfolio_id: 'p1', name: 'drop', metric: 'holding_gain_pct', comparator: 'lt',
        threshold: -14.666666666666666, code: 'AAPL', severity: 'warning', channels: ['inapp'],
        cooldown_minutes: 60, enabled: true, created_at: '', updated_at: '',
      },
    ] as never)
    vi.mocked(listPortfolios).mockResolvedValue([{ id: 'p1', name: '核心组合' }] as never)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('在桌面卡片上缩短', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('drop')).toBeInTheDocument())
    expect(screen.getByText(/低于 -14\.6667$/)).toBeInTheDocument()
  })

  it('在手机行上一样缩短', async () => {
    await withMobileViewport(async () => {
      renderPage()
      expect(await screen.findByText('drop')).toBeInTheDocument()
      // The phone row carries the book's name after the threshold, so this one
      // cannot anchor on the end of the line the way the card's does.
      expect(screen.getByText(/低于 -14\.6667 · 核心组合/)).toBeInTheDocument()
      expect(screen.queryByText(/-14\.666666666666666/)).toBeNull()
    })
  })
})

describe('AlertsPage 手机端', () => {
  const rule = {
    id: 'a1', portfolio_id: 'p1', name: 'drop', metric: 'holding_price_abs', comparator: 'lt',
    threshold: 150, code: 'AAPL', severity: 'warning', channels: ['inapp'], cooldown_minutes: 60,
    enabled: true, created_at: '', updated_at: '',
  }
  beforeEach(() => {
    vi.mocked(listAlerts).mockResolvedValue([rule] as never)
    vi.mocked(listPortfolios).mockResolvedValue([{ id: 'p1', name: '核心组合' }] as never)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  /**
   * 启用/停用 · 试跑 · 复制 · 触发记录 sat in one unwrapped flex at the bottom of
   * each card, plus a bin icon in its header. Their labels together are wider
   * than the ~310px a card leaves on a 390px screen, so 触发记录 was off the edge.
   */
  it('规则是列表行，开关留在行里，其余进菜单', async () => {
    await withMobileViewport(async () => {
      renderPage()
      expect(await screen.findByText('drop')).toBeInTheDocument()
      // The one action anyone does repeatedly stays a tap away.
      expect(screen.getByRole('button', { name: '已启用 · 停用' })).toBeInTheDocument()
      expect(screen.queryByRole('button', { name: '试跑' })).toBeNull()
      expect(screen.queryByRole('link', { name: '触发记录' })).toBeNull()
      expect(screen.getByRole('button', { name: 'drop 的操作' })).toBeInTheDocument()
    })
  })

  it('菜单里的删除写明删的是规则', async () => {
    const user = userEvent.setup()
    await withMobileViewport(async () => {
      renderPage()
      // Radix opens on pointerdown, which fireEvent.click does not produce.
      await user.click(await screen.findByRole('button', { name: 'drop 的操作' }))
      expect(await screen.findByRole('menuitem', { name: /试跑/ })).toBeInTheDocument()
      expect(screen.getByRole('menuitem', { name: /复制/ })).toBeInTheDocument()
      expect(screen.getByRole('menuitem', { name: /触发记录/ })).toBeInTheDocument()
      expect(screen.getByRole('menuitem', { name: /删除规则/ })).toBeInTheDocument()
    })
  })

  // Both readings of the firing count are misconfigurations, and the archived
  // warning is the difference between a working rule and a dead one. Neither may
  // be truncated away to make the row fit.
  it('触发次数与归档提醒照常写出来', async () => {
    vi.mocked(listAlerts).mockResolvedValue([
      { ...rule, recent_fired_count: 22, fired_window_days: 30, portfolio_archived: true },
    ] as never)
    await withMobileViewport(async () => {
      renderPage()
      expect(await screen.findByText(/近 30 天内触发 22 次/)).toBeInTheDocument()
      expect(screen.getByText(/所属组合已归档/)).toBeInTheDocument()
    })
  })

  // A grey slab that turns into full-bleed rows moves everything under it the
  // moment the request lands, and on a phone that is the rest of the screen.
  it('加载态就是行的形状，不是一块灰板', async () => {
    let resolve: (v: unknown) => void = () => {}
    vi.mocked(listAlerts).mockReturnValue(new Promise((r) => { resolve = r as never }) as never)
    await withMobileViewport(async () => {
      renderPage()
      // role=status is a live region, not name-from-content, so the label is
      // asserted as text — the same way ListSkeleton's own test does.
      expect(await screen.findByText('正在加载告警规则')).toBeInTheDocument()
      resolve([])
    })
  })
})
