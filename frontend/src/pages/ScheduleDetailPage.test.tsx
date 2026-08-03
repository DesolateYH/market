import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { ScheduleDetailPage } from './ScheduleDetailPage'

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }))
vi.mock('@/lib/schedule-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/schedule-api')>('@/lib/schedule-api')
  return {
    ...actual,
    getSchedule: vi.fn(),
    listJobRuns: vi.fn(),
    deleteSchedule: vi.fn(),
    runScheduleNow: vi.fn(),
  }
})
import { toast } from 'sonner'
import { getSchedule, listJobRuns, deleteSchedule, runScheduleNow } from '@/lib/schedule-api'

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={['/schedules/s1']}>
        <Routes>
          <Route path="/schedules/:id" element={<ScheduleDetailPage />} />
          <Route path="/schedules" element={<div>SCHEDULES LIST</div>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('ScheduleDetailPage', () => {
  beforeEach(() => {
    vi.mocked(getSchedule).mockResolvedValue({
      id: 's1', name: '夜间分析', kind: 'run_portfolio_analysis', cron_expr: '0 2 * * *',
      payload: { portfolio_id: 'p1' }, enabled: true,
      last_run_at: '2026-07-25T18:00:00Z', next_run_at: '2026-07-26T18:00:00Z',
      created_at: '', updated_at: '',
    })
    vi.mocked(listJobRuns).mockResolvedValue([
      { id: 'jr1', job_id: 's1', started_at: '2026-07-25T18:00:00Z', completed_at: '2026-07-25T18:01:00Z', status: 'failed', log: 'AI 超时' },
    ])
    vi.mocked(runScheduleNow).mockResolvedValue()
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('shows the configuration and the run history with its log', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('夜间分析')).toBeInTheDocument())
    expect(screen.getByText(/类型：组合分析/)).toBeInTheDocument()
    expect(screen.getByText('每天 02:00')).toBeInTheDocument()
    expect(screen.getByTitle('0 2 * * *')).toBeInTheDocument()
    expect(screen.getByText('失败')).toBeInTheDocument()
    expect(screen.getByText('AI 超时')).toBeInTheDocument()
  })

  it('runs the job on demand from the detail page', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('夜间分析')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: /立即执行/ }))
    await waitFor(() => expect(runScheduleNow).toHaveBeenCalledWith('s1'))
    await waitFor(() => expect(vi.mocked(toast.success)).toHaveBeenCalled())
  })

  it('reports a failed trigger', async () => {
    vi.mocked(runScheduleNow).mockRejectedValue(new Error('boom'))
    renderPage()
    await waitFor(() => expect(screen.getByText('夜间分析')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: /立即执行/ }))
    await waitFor(() => expect(vi.mocked(toast.error)).toHaveBeenCalled())
  })

  it('confirms before deleting', async () => {
    const confirmSpy = vi.spyOn(window, 'confirm').mockReturnValue(false)
    renderPage()
    await waitFor(() => expect(screen.getByText('夜间分析')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '删除' }))
    expect(deleteSchedule).not.toHaveBeenCalled()

    confirmSpy.mockReturnValue(true)
    fireEvent.click(screen.getByRole('button', { name: '删除' }))
    await waitFor(() => expect(deleteSchedule).toHaveBeenCalledWith('s1'))
    confirmSpy.mockRestore()
  })
})
