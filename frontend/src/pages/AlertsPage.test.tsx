import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { AlertsPage } from './AlertsPage'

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
      '/alert-events?portfolio=p1',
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
