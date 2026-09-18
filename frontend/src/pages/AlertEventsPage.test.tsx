import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent, within } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { AlertEventsPage } from './AlertEventsPage'
import { withMobileViewport } from '@/test/viewport'
import type { AlertEvent } from '@/lib/alert-api'

vi.mock('@/lib/alert-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/alert-api')>('@/lib/alert-api')
  return { ...actual, listAlertEvents: vi.fn(), listAlerts: vi.fn() }
})
vi.mock('@/lib/portfolio-api', () => ({ listPortfolios: vi.fn() }))
// The download is a button that fetches a short-lived ticket first, so the URL is
// never in the DOM — asserting on what it asks to download is the real contract.
vi.mock('@/lib/auth-token', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/auth-token')>()),
  openDownload: vi.fn(),
}))
import { listAlertEvents, listAlerts } from '@/lib/alert-api'
import { listPortfolios } from '@/lib/portfolio-api'
import { openDownload } from '@/lib/auth-token'

const event: AlertEvent = {
  id: 'e1',
  rule_id: 'a1',
  portfolio_id: 'p1',
  fired_at: '2026-07-01T00:00:00Z',
  severity: 'warning',
  message: 'AAPL 跌破阈值',
  observed_value: 1,
  threshold: 2,
}

function renderPage(entry = '/alert-events') {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[entry]}><AlertEventsPage /></MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('AlertEventsPage', () => {
  beforeEach(() => {
    vi.mocked(listAlertEvents).mockResolvedValue([event])
    vi.mocked(listAlerts).mockResolvedValue([{ id: 'a1', name: '茅台跌破 1600' }] as never)
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: '核心组合' },
      { id: 'p2', name: '卫星组合' },
    ] as never)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('names the rule behind each event', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument())
    const row = screen.getByText('AAPL 跌破阈值').closest('tr') as HTMLElement
    expect(within(row).getByText('茅台跌破 1600')).toBeInTheDocument()
  })

  it('names the portfolio behind each event and links to it', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument())
    const row = screen.getByText('AAPL 跌破阈值').closest('tr') as HTMLElement
    expect(within(row).getByRole('link', { name: '核心组合' })).toHaveAttribute(
      'href',
      '/portfolios/p1?tab=overview',
    )
  })

  it('links the rule name to the rule it came from', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument())
    const row = screen.getByText('AAPL 跌破阈值').closest('tr') as HTMLElement
    expect(within(row).getByRole('link', { name: '茅台跌破 1600' })).toHaveAttribute('href', '/alerts/a1/edit')
  })

  it('starts filtered by the portfolio named in the URL', async () => {
    renderPage('/alert-events?portfolio=p2')
    expect(await screen.findByLabelText('组合筛选')).toHaveValue('p2')
    expect(vi.mocked(listAlertEvents)).toHaveBeenLastCalledWith('p2', 50, undefined, undefined)
  })

  it('falls back to a dash for an event whose rule is gone and never had a name', async () => {
    vi.mocked(listAlerts).mockResolvedValue([])
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument())
    const row = screen.getByText('AAPL 跌破阈值').closest('tr') as HTMLElement
    expect(within(row).getByText('—')).toBeInTheDocument()
  })

  // A deleted rule keeps its events now, and the name it fired under is stored on
  // the event — so the history stays readable instead of decaying into a dash.
  it('names a deleted rule from the event itself, without a dead link', async () => {
    vi.mocked(listAlerts).mockResolvedValue([])
    vi.mocked(listAlertEvents).mockResolvedValue([{ ...event, rule_name: '茅台跌破 1600' }])
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument())
    const row = screen.getByText('AAPL 跌破阈值').closest('tr') as HTMLElement
    expect(within(row).getByText('茅台跌破 1600')).toBeInTheDocument()
    expect(within(row).queryByRole('link', { name: '茅台跌破 1600' })).toBeNull()
  })

  // Renaming a rule does not rewrite what its past firings were called.
  it('shows the name the event fired under, not the rule current name', async () => {
    vi.mocked(listAlerts).mockResolvedValue([{ id: 'a1', name: '新名字' }] as never)
    vi.mocked(listAlertEvents).mockResolvedValue([{ ...event, rule_name: '旧名字' }])
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument())
    const row = screen.getByText('AAPL 跌破阈值').closest('tr') as HTMLElement
    expect(within(row).getByRole('link', { name: '旧名字' })).toHaveAttribute('href', '/alerts/a1/edit')
  })

  // A rule card's 触发记录 link could only narrow to the whole portfolio, which for
  // a book with a dozen rules is barely a filter at all.
  it('filters to one rule from the URL', async () => {
    renderPage('/alert-events?rule=a1')
    await waitFor(() =>
      expect(vi.mocked(listAlertEvents)).toHaveBeenLastCalledWith(undefined, 50, undefined, 'a1'),
    )
  })

  // A filter that arrives by link and is not shown is a filter the reader will
  // misread the page through.
  it('says on screen that it is showing one rule only, and offers a way out', async () => {
    renderPage('/alert-events?rule=a1')
    expect(await screen.findByText(/只看规则 「茅台跌破 1600」 的触发记录/)).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: '看全部' }))
    await waitFor(() =>
      expect(vi.mocked(listAlertEvents)).toHaveBeenLastCalledWith(undefined, 50, undefined, undefined),
    )
  })

  // The rule may have been deleted; the events still name it.
  it('names a deleted rule in the filter banner from the events themselves', async () => {
    vi.mocked(listAlerts).mockResolvedValue([])
    vi.mocked(listAlertEvents).mockResolvedValue([{ ...event, rule_name: '已删掉的规则' }])
    renderPage('/alert-events?rule=a1')

    expect(await screen.findByText(/只看规则 「已删掉的规则」 的触发记录/)).toBeInTheDocument()
  })

  it('carries the rule filter into the download too', async () => {
    renderPage('/alert-events?rule=a1')
    await waitFor(() => expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: /导出 CSV/ }))
    expect(vi.mocked(openDownload).mock.calls.at(-1)?.[0]).toContain('rule_id=a1')
  })

  it('filters events by portfolio on the server', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('组合筛选'), { target: { value: 'p2' } })
    await waitFor(() => expect(vi.mocked(listAlertEvents)).toHaveBeenLastCalledWith('p2', 50, undefined, undefined))
  })

  it('shows the observed value and threshold per event', async () => {
    renderPage()
    await waitFor(() => screen.getByText('AAPL 跌破阈值'))
    expect(screen.getByText('观测值')).toBeInTheDocument()
    const row = screen.getByText('AAPL 跌破阈值').closest('tr') as HTMLElement
    expect(within(row).getByText('1')).toBeInTheDocument()
    expect(within(row).getByText('2')).toBeInTheDocument()
  })

  it('renders event rows', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument())
    expect(screen.getByRole('cell', { name: '警告' })).toBeInTheDocument()
  })

  it('shows empty state without the table when there are no events', async () => {
    vi.mocked(listAlertEvents).mockResolvedValue([])
    renderPage()
    await waitFor(() => expect(screen.getByText('还没有触发记录。')).toBeInTheDocument())
    expect(screen.queryByText('最近触发')).not.toBeInTheDocument()
  })

  it('shows error state with retry when loading fails', async () => {
    vi.mocked(listAlertEvents).mockRejectedValue(new Error('boom'))
    renderPage()
    await waitFor(() => expect(screen.getByText('加载失败')).toBeInTheDocument())
    expect(screen.getByRole('button', { name: '重试' })).toBeInTheDocument()
    expect(screen.queryByText('还没有触发记录。')).not.toBeInTheDocument()
  })

  it('filters events by severity on the server', async () => {
    const critical = { ...event, id: 'e2', severity: 'critical' as const, message: '组合回撤超限' }
    vi.mocked(listAlertEvents).mockImplementation((_pid?: string, _limit?: number, severity?: string) =>
      Promise.resolve(severity === 'critical' ? [critical] : [event, critical]),
    )
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('严重级别筛选'), { target: { value: 'critical' } })
    await waitFor(() => expect(screen.getByText('组合回撤超限')).toBeInTheDocument())
    expect(screen.queryByText('AAPL 跌破阈值')).not.toBeInTheDocument()
    expect(vi.mocked(listAlertEvents)).toHaveBeenLastCalledWith(undefined, 50, 'critical', undefined)
  })

  it('shows a no-match hint when the filter matches no events', async () => {
    vi.mocked(listAlertEvents).mockImplementation((_pid?: string, _limit?: number, severity?: string) =>
      Promise.resolve(severity === 'info' ? [] : [event]),
    )
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('严重级别筛选'), { target: { value: 'info' } })
    await waitFor(() => expect(screen.getByText('没有匹配的记录。')).toBeInTheDocument())
  })

  it('lets a wide table scroll on its own instead of stretching the page', async () => {
    renderPage()
    const table = await screen.findByRole('table')
    expect(table.closest('.overflow-x-auto')).not.toBeNull()
  })

  it('offers more once the page is full, and asks for a bigger slice', async () => {
    const full = Array.from({ length: 50 }, (_, i) => ({
      id: `e${i}`, rule_id: 'a1', portfolio_id: 'p1', severity: 'warning',
      message: `事件 ${i}`, observed_value: 1, threshold: 2, fired_at: '2026-07-27T00:00:00Z',
    }))
    vi.mocked(listAlertEvents).mockResolvedValue(full as never)
    renderPage()
    await waitFor(() => expect(screen.getByText('事件 0')).toBeInTheDocument())

    fireEvent.click(screen.getByRole('button', { name: '加载更多' }))
    await waitFor(() =>
      expect(vi.mocked(listAlertEvents).mock.calls.at(-1)?.[1]).toBe(100),
    )
  })

  // Every other data surface can leave the app as a file; this one is the record
  // of what the app actually told you and when.
  it('offers the history as a download', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: /导出 CSV/ }))
    expect(vi.mocked(openDownload).mock.calls.at(-1)?.[0]).toContain('/alert-events/export')
  })

  // A download reached from a filtered page that ignores the filters gives back
  // the whole history under a filtered heading.
  it('carries the current filters into the download', async () => {
    renderPage('/alert-events?portfolio=p2')
    await waitFor(() => expect(screen.getByLabelText('组合筛选')).toHaveValue('p2'))
    fireEvent.change(screen.getByLabelText('严重级别筛选'), { target: { value: 'warning' } })
    await waitFor(() => expect(screen.getByLabelText('严重级别筛选')).toHaveValue('warning'))
    fireEvent.click(screen.getByRole('button', { name: /导出 CSV/ }))
    const url = vi.mocked(openDownload).mock.calls.at(-1)?.[0] ?? ''
    expect(url).toContain('portfolio_id=p2')
    expect(url).toContain('severity=warning')
  })

  // 全部级别 is not a severity the API knows; sending it would 400 the download.
  it('leaves the severity out of the URL when no level is chosen', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: /导出 CSV/ }))
    expect(vi.mocked(openDownload).mock.calls.at(-1)?.[0]).not.toContain('severity')
  })

  // A cap nobody is told about turns "my alert history" into "some of it".
  it('states the export cap beside the button', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument())
    expect(screen.getByText(/最多 20,000 条/)).toBeInTheDocument()
  })

  it('hides 加载更多 once the last page comes back short', async () => {
    vi.mocked(listAlertEvents).mockResolvedValue([
      {
        id: 'e1', rule_id: 'a1', portfolio_id: 'p1', severity: 'warning',
        message: '只有一条', observed_value: 1, threshold: 2, fired_at: '2026-07-27T00:00:00Z',
      },
    ] as never)
    renderPage()
    await waitFor(() => expect(screen.getByText('只有一条')).toBeInTheDocument())
    expect(screen.queryByRole('button', { name: '加载更多' })).toBeNull()
  })

  /**
   * `observed_value` and `threshold` are `float64` on the wire and nothing
   * rounds them. The alert's own message prints the same figure at `%.2f`, so a
   * row that fired on a weighted average reads 「组合加权涨跌幅 -12.35%」 above
   * 「观测 -12.345678901234567」 — seventeen significant digits of a number the
   * sentence beside it already stated to two.
   */
  it('缩短没有除尽的观测值和阈值', async () => {
    vi.mocked(listAlertEvents).mockResolvedValue([
      { ...event, observed_value: -12.345678901234567, threshold: -10 },
    ] as never)
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument())
    expect(screen.getByText('-12.3457')).toBeInTheDocument()
    expect(screen.queryByText('-12.345678901234567')).toBeNull()
    // A threshold is typed by hand; -10 does not become -10.0000.
    expect(screen.getByText('-10')).toBeInTheDocument()
  })

  describe('在手机上', () => {
    // Seven columns at minWidth={760} on a 390px screen: this is the widest table
    // in the app, and it is the one a notification drops you onto.
    it('把七列换成三行，不再是要横滑的宽表', async () => {
      await withMobileViewport(async () => {
        renderPage()
        await waitFor(() => expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument())
        expect(screen.queryByRole('table')).toBeNull()
        // 级别、组合、规则、观测、阈值 all survive the shrink; only the columns did not.
        // Scoped to the row: 警告 is also an option in the severity filter.
        const row = screen.getByRole('link', { name: /AAPL 跌破阈值/ })
        expect(within(row).getByText('警告')).toBeInTheDocument()
        expect(within(row).getByText(/核心组合 · 茅台跌破 1600/)).toBeInTheDocument()
        expect(within(row).getByText(/观测 1 \/ 阈值 2/)).toBeInTheDocument()
      })
    })

    // Same numbers, and the phone is where it costs something: the two figures
    // share one line with the timestamp, and seventeen digits wrap that line.
    it('同样缩短观测值和阈值', async () => {
      vi.mocked(listAlertEvents).mockResolvedValue([
        { ...event, observed_value: -12.345678901234567, threshold: -10 },
      ] as never)
      await withMobileViewport(async () => {
        renderPage()
        await waitFor(() => expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument())
        const row = screen.getByRole('link', { name: /AAPL 跌破阈值/ })
        expect(within(row).getByText(/观测 -12\.3457 \/ 阈值 -10$/)).toBeInTheDocument()
      })
    })

    // You open an alert to see what happened to your money, not to edit the rule
    // that noticed — so the whole row goes to the book.
    it('让整行指向出事的那本账', async () => {
      await withMobileViewport(async () => {
        renderPage()
        await waitFor(() => expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument())
        expect(screen.getByRole('link', { name: /AAPL 跌破阈值/ }))
          .toHaveAttribute('href', '/portfolios/p1?tab=overview')
      })
    })

    // The message is the field the page is opened for. A ListRow would truncate
    // it to one line, which throws away the half that says how bad it is.
    it('让消息换行，而不是截断', async () => {
      vi.mocked(listAlertEvents).mockResolvedValue([
        { ...event, message: '组合回撤 -12.3%，超过阈值 -10%，主要来自 110022 与 005827 两个持仓' },
      ])
      await withMobileViewport(async () => {
        renderPage()
        const message = await screen.findByText(/组合回撤 -12\.3%/)
        expect(message.className).toContain('line-clamp-2')
        expect(message.className).not.toContain('truncate')
      })
    })

    // A deleted rule keeps its events. The name outlives the link target, so the
    // row still says which rule fired — and says the rule is gone.
    it('已删除的规则仍写出名字，并说明它没了', async () => {
      vi.mocked(listAlerts).mockResolvedValue([])
      vi.mocked(listAlertEvents).mockResolvedValue([{ ...event, rule_name: '旧的回撤规则' }])
      await withMobileViewport(async () => {
        renderPage()
        expect(await screen.findByText(/旧的回撤规则（规则已删除）/)).toBeInTheDocument()
      })
    })

    it('筛选、加载更多和导出都还在', async () => {
      vi.mocked(listAlertEvents).mockResolvedValue(
        Array.from({ length: 50 }, (_, i) => ({ ...event, id: `e${i}` })),
      )
      await withMobileViewport(async () => {
        renderPage()
        await waitFor(() => expect(screen.getAllByText('AAPL 跌破阈值')).not.toHaveLength(0))
        expect(screen.getByLabelText('组合筛选')).toBeInTheDocument()
        expect(screen.getByLabelText('严重级别筛选')).toBeInTheDocument()
        expect(screen.getByRole('button', { name: '加载更多' })).toBeInTheDocument()
        expect(screen.getByRole('button', { name: /导出 CSV/ })).toBeInTheDocument()
      })
    })
  })
})
