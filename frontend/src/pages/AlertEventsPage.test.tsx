import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { AlertEventsPage } from './AlertEventsPage'
import type { AlertEvent } from '@/lib/alert-api'

vi.mock('@/lib/alert-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/alert-api')>('@/lib/alert-api')
  return { ...actual, listAlertEvents: vi.fn() }
})
import { listAlertEvents } from '@/lib/alert-api'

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

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter><AlertEventsPage /></MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('AlertEventsPage', () => {
  beforeEach(() => {
    vi.mocked(listAlertEvents).mockResolvedValue([event])
  })
  afterEach(() => cleanup())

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

  it('filters events by severity', async () => {
    vi.mocked(listAlertEvents).mockResolvedValue([
      event,
      { ...event, id: 'e2', severity: 'critical', message: '组合回撤超限' },
    ])
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('严重级别筛选'), { target: { value: 'critical' } })
    expect(screen.queryByText('AAPL 跌破阈值')).not.toBeInTheDocument()
    expect(screen.getByText('组合回撤超限')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('严重级别筛选'), { target: { value: 'all' } })
    expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument()
  })

  it('shows a no-match hint when the filter excludes every event', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('AAPL 跌破阈值')).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('严重级别筛选'), { target: { value: 'info' } })
    expect(screen.getByText('没有匹配的记录。')).toBeInTheDocument()
  })
})
