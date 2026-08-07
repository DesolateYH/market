import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { SchedulesPage } from './SchedulesPage'

vi.mock('@/lib/schedule-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/schedule-api')>('@/lib/schedule-api')
  return {
    ...actual,
    listSchedules: vi.fn(),
    enableSchedule: vi.fn(),
    disableSchedule: vi.fn(),
    deleteSchedule: vi.fn(),
    runScheduleNow: vi.fn(),
  }
})
vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }))
import { listSchedules, deleteSchedule, runScheduleNow } from '@/lib/schedule-api'
import { toast } from 'sonner'
import { acceptConfirm, rejectConfirm } from '@/test/confirm'

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter>
        <SchedulesPage />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('SchedulesPage', () => {
  beforeEach(() => {
    vi.mocked(listSchedules).mockResolvedValue([
      {
        id: 's1', name: 'daily', kind: 'run_portfolio_analysis', cron_expr: '0 16 * * *',
        payload: { portfolio_id: 'p1' }, enabled: true, created_at: '', updated_at: '',
      },
    ])
  })
  afterEach(() => cleanup())

  it('renders the schedule cadence in Chinese, keeping the raw cron in the tooltip', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('daily')).toBeInTheDocument())
    expect(screen.getByText('每天 16:00')).toBeInTheDocument()
    expect(screen.getByTitle('0 16 * * *')).toBeInTheDocument()
  })

  it('falls back to the raw cron when it cannot be read', async () => {
    vi.mocked(listSchedules).mockResolvedValue([
      {
        id: 's1', name: 'daily', kind: 'run_portfolio_analysis', cron_expr: '0 16 * * 1#2',
        payload: { portfolio_id: 'p1' }, enabled: true, created_at: '', updated_at: '',
      },
    ])
    renderPage()
    await waitFor(() => expect(screen.getByText('daily')).toBeInTheDocument())
    expect(screen.getByText('0 16 * * 1#2')).toBeInTheDocument()
  })

  it('shows the enabled toggle label', async () => {
    renderPage()
    await waitFor(() => screen.getByText('daily'))
    expect(screen.getByText(/已启用/)).toBeInTheDocument()
  })

  it('shows the job-kind label on the card', async () => {
    renderPage()
    await waitFor(() => screen.getByText('daily'))
    expect(screen.getByText('组合分析')).toBeInTheDocument()
  })

  it('shows the next run time for an enabled schedule', async () => {
    vi.mocked(listSchedules).mockResolvedValue([
      {
        id: 's1', name: 'daily', kind: 'run_portfolio_analysis', cron_expr: '0 16 * * *',
        payload: { portfolio_id: 'p1' }, enabled: true, created_at: '', updated_at: '',
        next_run_at: '2026-07-25T08:00:00Z',
      },
    ])
    renderPage()
    await waitFor(() => screen.getByText('daily'))
    expect(screen.getByText(/下次运行/)).toBeInTheDocument()
  })

  it('runs a schedule immediately and reports it was queued', async () => {
    vi.mocked(runScheduleNow).mockResolvedValue()
    renderPage()
    await waitFor(() => screen.getByText('daily'))
    fireEvent.click(screen.getByRole('button', { name: '立即执行' }))
    await waitFor(() => expect(vi.mocked(runScheduleNow)).toHaveBeenCalledWith('s1'))
    await waitFor(() => expect(vi.mocked(toast.success)).toHaveBeenCalled())
  })

  it('surfaces a failure to trigger a run', async () => {
    vi.mocked(runScheduleNow).mockRejectedValue(new Error('boom'))
    renderPage()
    await waitFor(() => screen.getByText('daily'))
    fireEvent.click(screen.getByRole('button', { name: '立即执行' }))
    await waitFor(() => expect(vi.mocked(toast.error)).toHaveBeenCalled())
  })

  it('confirms before deleting and skips the call when cancelled', async () => {
    renderPage()
    await waitFor(() => screen.getByText('daily'))
    fireEvent.click(screen.getByRole('button', { name: '删除' }))
    await screen.findByRole('dialog')
    rejectConfirm()
    expect(vi.mocked(deleteSchedule)).not.toHaveBeenCalled()

    fireEvent.click(screen.getByRole('button', { name: '删除' }))
    await screen.findByRole('dialog')
    acceptConfirm()
    await waitFor(() => expect(vi.mocked(deleteSchedule)).toHaveBeenCalledWith('s1'))
  })
})
