import { afterEach, describe, expect, it, vi } from 'vitest'
import { render, screen, cleanup, fireEvent, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'
import { TaskCenterContext, type TaskCenterValue } from './task-center-context'
import { TaskCenter } from './TaskCenter'
import type { Task } from '@/types'

vi.mock('sonner', () => ({ toast: { error: vi.fn(), success: vi.fn() } }))
import { toast } from 'sonner'

function renderWith(tasks: Task[], overrides: Partial<TaskCenterValue> = {}) {
  const value: TaskCenterValue = {
    tasks,
    enqueuePortfolioAnalysis: vi.fn(),
    enqueueRecommendation: vi.fn(),
    enqueueQuickAnalysis: vi.fn(),
    getTask: () => undefined,
    cancel: vi.fn(),
    retry: vi.fn(),
    clear: vi.fn(),
    clearFinished: vi.fn(),
    ...overrides,
  } as unknown as TaskCenterValue
  return render(
    <MemoryRouter>
      <TaskCenterContext.Provider value={value}>
        <TaskCenter />
      </TaskCenterContext.Provider>
    </MemoryRouter>,
  )
}

afterEach(() => cleanup())

describe('TaskCenter', () => {
  /**
   * The open panel is a layer over the page, and on Android the back gesture
   * closes the topmost layer before it navigates — by dispatching Escape and
   * finding the layer in the DOM. This one had neither a marker nor an Escape
   * listener, so a back swipe took the page away while 取消 / 重试 stayed on
   * screen over the new one.
   */
  it('打开的面板让安卓返回键找得到，并被 Escape 关掉', async () => {
    renderWith([
      { id: 'a', type: 'portfolio_analysis', label: '组合分析', status: 'running', created_at: 1, can_retry: false },
    ])
    fireEvent.click(screen.getByRole('button', { name: /任务/ }))
    expect(screen.getByText('组合分析')).toBeInTheDocument()
    expect(document.querySelector('[data-back-dismissable]')).not.toBeNull()

    // The same event useAndroidBack dispatches.
    fireEvent.keyDown(document, { key: 'Escape' })

    await waitFor(() => expect(screen.queryByText('组合分析')).toBeNull())
    expect(document.querySelector('[data-back-dismissable]')).toBeNull()
  })

  /**
   * `100vh` on a phone is the *large* viewport — the height with the address bar
   * collapsed — so a `60vh` panel is taller than 60% of what is on screen while
   * the bar is still up, which is the state you open it in. `dialog.tsx` argues
   * the same case for its own max-height.
   *
   * And this panel is not a Radix modal: nothing locks the body, so flicking the
   * task list past its end handed the rest of the swipe to the page underneath
   * and scrolled that away — with 取消 / 重试 still floating over it.
   */
  it('面板按可见视口限高，滚到底不带动背后的页面', () => {
    renderWith([
      { id: 'a', type: 'portfolio_analysis', label: '组合分析', status: 'running', created_at: 1, can_retry: false },
    ])
    fireEvent.click(screen.getByRole('button', { name: /任务/ }))
    const panel = document.querySelector('[data-back-dismissable]')
    expect(panel).not.toBeNull()
    // Token-wise, or `not.toContain('max-h-[60vh]')` passes on the substring of
    // `max-h-[60dvh]`… which is the very class it is meant to rule out.
    const classes = panel!.className.split(/\s+/)
    expect(classes).toContain('max-h-[60dvh]')
    expect(classes).not.toContain('max-h-[60vh]')
    expect(classes).toContain('overscroll-contain')
  })

  /**
   * Cancelling a running analysis is the one thing this panel exists for, and
   * these were bare `text-xs` labels about 20px tall, sitting 12px from the next
   * one. `button-variants.ts` explains why a phone gets 44px.
   */
  it('手机上任务操作是 44px 的触控目标', () => {
    renderWith([
      { id: 'a', type: 'portfolio_analysis', label: '组合分析', status: 'running', created_at: 1, can_retry: true },
      { id: 'b', type: 'quick_analysis', label: '快速分析', status: 'failed', created_at: 2, can_retry: false },
    ])
    fireEvent.click(screen.getByRole('button', { name: /任务/ }))
    for (const name of ['清除已完成', '取消', '重试', '清除']) {
      const classes = screen.getByRole('button', { name }).className.split(/\s+/)
      // `min-h-11` unprefixed would be the desktop too; the token has to carry
      // the `max-md:`.
      expect(classes, name).toContain('max-md:min-h-11')
    }
  })

  it('shows active count when there are running tasks', () => {
    renderWith([
      { id: 'a', type: 'portfolio_analysis', label: '组合分析', status: 'running', created_at: 1, can_retry: false },
    ])
    expect(screen.getByText('1')).toBeInTheDocument()
  })

  it('keeps the launcher and explains the emptiness when there are no tasks', () => {
    renderWith([])
    // The pill is the only entry point to the task list; hiding it strands the user.
    fireEvent.click(screen.getByRole('button', { name: /任务/ }))
    expect(screen.getByText(/暂无进行中的任务/)).toBeInTheDocument()
  })

  it('reports a failed cancel instead of swallowing it', async () => {
    const cancel = vi.fn().mockRejectedValue(new Error('任务已结束'))
    renderWith(
      [{ id: 'a', type: 'portfolio_analysis', label: '组合分析', status: 'running', created_at: 1, can_retry: false }],
      { cancel },
    )
    fireEvent.click(screen.getByRole('button', { name: /任务/ }))
    fireEvent.click(screen.getByRole('button', { name: '取消' }))
    await waitFor(() => expect(toast.error).toHaveBeenCalledWith('任务已结束'))
  })

  it('disables a retry while it is in flight', async () => {
    let resolve: (id: string) => void = () => {}
    const retry = vi.fn().mockReturnValue(new Promise<string>((r) => { resolve = r }))
    renderWith(
      [{ id: 'a', type: 'quick_analysis', label: '快速分析', status: 'failed', created_at: 1, can_retry: true }],
      { retry },
    )
    fireEvent.click(screen.getByRole('button', { name: /任务/ }))
    const button = screen.getByRole('button', { name: '重试' })
    fireEvent.click(button)
    await waitFor(() => expect(button).toBeDisabled())
    resolve('b')
    await waitFor(() => expect(button).not.toBeDisabled())
    expect(retry).toHaveBeenCalledTimes(1)
  })
})

function Where() {
  const { pathname, search } = useLocation()
  return <div>AT {pathname}{search}</div>
}

describe('TaskCenter result links', () => {
  afterEach(cleanup)

  function renderWithRoutes(tasks: Task[]) {
    const value: TaskCenterValue = {
      tasks,
      enqueuePortfolioAnalysis: vi.fn(), enqueueRecommendation: vi.fn(), enqueueQuickAnalysis: vi.fn(),
      getTask: () => undefined, cancel: vi.fn(), retry: vi.fn(), clear: vi.fn(), clearFinished: vi.fn(),
    } as unknown as TaskCenterValue
    return render(
      <MemoryRouter initialEntries={['/']}>
        <TaskCenterContext.Provider value={value}>
          <TaskCenter />
          <Routes>
            <Route path="/" element={<div>HOME</div>} />
            <Route path="/fund-discovery" element={<div>FUND PAGE</div>} />
            <Route path="/runs/:runId" element={<div>ANALYSIS RUN PAGE</div>} />
            <Route path="/portfolios/:id" element={<Where />} />
          </Routes>
        </TaskCenterContext.Provider>
      </MemoryRouter>,
    )
  }

  it('sends a finished 基金发现 task to the fund page, not an analysis run', async () => {
    // The id is an industry_recommendation_run id; /runs/:id resolves against
    // analysis_run and 404s, so the user used to land on 加载失败.
    renderWithRoutes([
      {
        id: 't1', type: 'industry_recommendation', label: '基金发现', status: 'succeeded',
        result_run_id: 'ind-1', created_at: 1,
      } as unknown as Task,
    ])
    fireEvent.click(screen.getByRole('button', { name: /任务/ }))
    fireEvent.click(await screen.findByRole('button', { name: '基金发现' }))
    expect(screen.getByText('FUND PAGE')).toBeInTheDocument()
  })

  it('opens the recommendations tab for a finished 调仓建议 task', async () => {
    renderWithRoutes([
      {
        id: 't2', type: 'recommendation', label: '调仓建议', status: 'succeeded',
        portfolio_id: 'p1', created_at: 1,
      } as unknown as Task,
    ])
    fireEvent.click(screen.getByRole('button', { name: /任务/ }))
    fireEvent.click(await screen.findByRole('button', { name: '调仓建议' }))
    expect(screen.getByText('AT /portfolios/p1?tab=recommendations')).toBeInTheDocument()
  })
})
