import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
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
import { withMobileViewport } from '@/test/viewport'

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

describe('SchedulesPage 上次运行的结果', () => {
  const base = {
    id: 'j1', name: '每日分析', kind: 'run_portfolio_analysis', cron_expr: '0 9 * * *',
    payload: {}, enabled: true, created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z',
    last_run_at: '2026-08-18T01:00:00Z',
  }
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // The timestamp alone made a job that fails every night read exactly like one
  // that works.
  it('失败的任务在列表里就看得出来，并说明连续了多少次', async () => {
    vi.mocked(listSchedules).mockResolvedValue([
      { ...base, last_run_status: 'failed', last_run_streak: 12 },
    ] as never)
    renderPage()

    expect(await screen.findByText('失败')).toBeInTheDocument()
    expect(screen.getByText(/已连续 12 次/)).toBeInTheDocument()
  })

  // Skipped is not broken: the target is archived. Calling it a failure would send
  // someone hunting for a bug that is not there.
  it('跳过和失败分得开', async () => {
    vi.mocked(listSchedules).mockResolvedValue([
      { ...base, last_run_status: 'skipped', last_run_streak: 30 },
    ] as never)
    renderPage()

    expect(await screen.findByText('已跳过')).toBeInTheDocument()
    expect(screen.queryByText('失败')).toBeNull()
  })

  // The server stops counting at 30, so a precise number past it would be invented.
  it('到了上限就说「以上」', async () => {
    vi.mocked(listSchedules).mockResolvedValue([
      { ...base, last_run_status: 'failed', last_run_streak: 30 },
    ] as never)
    renderPage()

    expect(await screen.findByText(/已连续 30 次以上/)).toBeInTheDocument()
  })

  // One success needs no streak, and a run of them is not news.
  it('成功的任务不显示连续次数', async () => {
    vi.mocked(listSchedules).mockResolvedValue([
      { ...base, last_run_status: 'completed', last_run_streak: 40 },
    ] as never)
    renderPage()

    expect(await screen.findByText('已完成')).toBeInTheDocument()
    expect(screen.queryByText(/已连续/)).toBeNull()
  })

  // Never run is not the same as having failed.
  it('没跑过的任务不显示状态', async () => {
    vi.mocked(listSchedules).mockResolvedValue([
      { ...base, last_run_at: undefined },
    ] as never)
    renderPage()

    expect(await screen.findByText('尚未运行')).toBeInTheDocument()
    expect(screen.queryByText('失败')).toBeNull()
    expect(screen.queryByText('已完成')).toBeNull()
  })
})

describe('SchedulesPage 手机端', () => {
  beforeEach(() => {
    vi.mocked(listSchedules).mockResolvedValue([
      {
        id: 's1', name: 'daily', kind: 'run_portfolio_analysis', cron_expr: '0 16 * * *',
        payload: { portfolio_id: 'p1' }, enabled: true, created_at: '', updated_at: '',
        last_run_at: '2026-08-30T08:00:00Z', last_run_status: 'failed', last_run_streak: 4,
      },
    ] as never)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // The card grid collapses to one column on a phone, so five tasks filled the
  // screen twice over before the one failing every night came into view.
  it('任务是列表行，开关留在行里，立即执行与删除进菜单', async () => {
    await withMobileViewport(async () => {
      renderPage()
      expect(await screen.findByRole('link', { name: 'daily' })).toBeInTheDocument()
      expect(screen.getByRole('button', { name: '已启用 · 点击停用' })).toBeInTheDocument()
      expect(screen.queryByRole('button', { name: /立即执行/ })).toBeNull()
      expect(screen.getByRole('button', { name: 'daily 的操作' })).toBeInTheDocument()
    })
  })

  // A timestamp on its own made a job that fails every night read exactly like
  // one that works; the phone row must not be where that reading comes back.
  it('上次运行的结果和连续失败次数照常写出来', async () => {
    await withMobileViewport(async () => {
      renderPage()
      await screen.findByRole('link', { name: 'daily' })
      expect(screen.getByText(/失败/)).toBeInTheDocument()
      expect(screen.getByText(/已连续 4 次/)).toBeInTheDocument()
    })
  })

  it('菜单里的删除写明删的是任务', async () => {
    const user = userEvent.setup()
    await withMobileViewport(async () => {
      renderPage()
      // Radix opens on pointerdown, which fireEvent.click does not produce.
      await user.click(await screen.findByRole('button', { name: 'daily 的操作' }))
      expect(await screen.findByRole('menuitem', { name: /立即执行/ })).toBeInTheDocument()
      expect(screen.getByRole('menuitem', { name: /删除任务/ })).toBeInTheDocument()
    })
  })

  it('加载态就是行的形状，不是一块灰板', async () => {
    let resolve: (v: unknown) => void = () => {}
    vi.mocked(listSchedules).mockReturnValue(new Promise((r) => { resolve = r as never }) as never)
    await withMobileViewport(async () => {
      renderPage()
      // role=status is a live region, not name-from-content, so the label is
      // asserted as text — the same way ListSkeleton's own test does.
      expect(await screen.findByText('正在加载调度任务')).toBeInTheDocument()
      resolve([])
    })
  })
})
