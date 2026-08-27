import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { ScheduleDetailPage } from './ScheduleDetailPage'
import { withMobileViewport } from '@/test/viewport'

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
import { acceptConfirm, rejectConfirm } from '@/test/confirm'

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={['/schedules/s1']}>
        <Routes>
          <Route path="/schedules/:id" element={<ScheduleDetailPage />} />
          <Route path="/schedules" element={<div>SCHEDULES LIST</div>} />
          <Route path="/portfolios/:id/runs/:runId" element={<div>RUN DETAIL</div>} />
          <Route path="/report-runs" element={<div>REPORT RUNS</div>} />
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

  it('labels the run table columns', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('夜间分析')).toBeInTheDocument())
    expect(screen.getAllByRole('columnheader').map((th) => th.textContent)).toEqual(['时间', '状态', '日志'])
  })

  it('uses the shared status wording so the task centre and this page agree', async () => {
    vi.mocked(listJobRuns).mockResolvedValue([
      { id: 'jr1', job_id: 's1', started_at: '2026-07-25T18:00:00Z', status: 'completed', log: '完成' },
    ])
    renderPage()
    await waitFor(() => expect(screen.getByText('夜间分析')).toBeInTheDocument())
    expect(screen.getByRole('cell', { name: '已完成' })).toBeInTheDocument()
  })

  it('links the logged run id to that analysis', async () => {
    vi.mocked(listJobRuns).mockResolvedValue([
      {
        id: 'jr1', job_id: 's1', started_at: '2026-07-25T18:00:00Z', status: 'completed',
        log: '分析完成，运行 0f8b5c2e-4a1d-4f3b-9c7e-2b6d8a1f0c34',
      },
    ])
    renderPage()
    await waitFor(() => expect(screen.getByText('夜间分析')).toBeInTheDocument())
    expect(screen.getByRole('link', { name: /查看分析/ })).toHaveAttribute(
      'href',
      '/portfolios/p1/runs/0f8b5c2e-4a1d-4f3b-9c7e-2b6d8a1f0c34',
    )
  })

  it('points a report run at the report run list', async () => {
    vi.mocked(getSchedule).mockResolvedValue({
      id: 's1', name: '周报', kind: 'generate_report', cron_expr: '0 9 * * 1',
      payload: { template_id: 't1' }, enabled: true, created_at: '', updated_at: '',
    })
    vi.mocked(listJobRuns).mockResolvedValue([
      {
        id: 'jr1', job_id: 's1', started_at: '2026-07-25T18:00:00Z', status: 'completed',
        log: '已生成报表，运行 0f8b5c2e-4a1d-4f3b-9c7e-2b6d8a1f0c34',
      },
    ])
    renderPage()
    await waitFor(() => expect(screen.getByText('周报')).toBeInTheDocument())
    expect(screen.getByRole('link', { name: /查看报表/ })).toHaveAttribute('href', '/report-runs')
  })

  it('leaves a log without a run id as plain text', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('夜间分析')).toBeInTheDocument())
    expect(screen.getByRole('cell', { name: 'AI 超时' })).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: /查看/ })).not.toBeInTheDocument()
  })

  it('hides the next run time once the schedule is disabled', async () => {
    vi.mocked(getSchedule).mockResolvedValue({
      id: 's1', name: '夜间分析', kind: 'run_portfolio_analysis', cron_expr: '0 2 * * *',
      payload: { portfolio_id: 'p1' }, enabled: false,
      next_run_at: '2026-07-26T18:00:00Z', created_at: '', updated_at: '',
    })
    renderPage()
    await waitFor(() => expect(screen.getByText('状态：已停用')).toBeInTheDocument())
    expect(screen.getByText('下次运行：—')).toBeInTheDocument()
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
    renderPage()
    await waitFor(() => expect(screen.getByText('夜间分析')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '删除' }))
    await screen.findByRole('dialog')
    rejectConfirm()
    expect(deleteSchedule).not.toHaveBeenCalled()

    fireEvent.click(screen.getByRole('button', { name: '删除' }))
    await screen.findByRole('dialog')
    acceptConfirm()
    await waitFor(() => expect(deleteSchedule).toHaveBeenCalledWith('s1'))
  })

  describe('在手机上', () => {
    // The log line is what the list is read for, and it was the third column of
    // three at minWidth={480}.
    it('换成列表行，日志整句可见', async () => {
      await withMobileViewport(async () => {
        renderPage()
        await screen.findByText('AI 超时')
        expect(screen.queryByRole('table')).toBeNull()
        expect(screen.getByText('失败')).toBeInTheDocument()
      })
    })
  })
})
