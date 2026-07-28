import { afterEach, describe, expect, it, vi } from 'vitest'
import { render, screen, cleanup, fireEvent } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { TaskCenterContext, type TaskCenterValue } from './task-center-context'
import { TaskCenter } from './TaskCenter'
import type { Task } from '@/types'

function renderWith(tasks: Task[]) {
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
  it('shows active count when there are running tasks', () => {
    renderWith([
      { id: 'a', type: 'portfolio_analysis', label: '组合分析', status: 'running', created_at: 1, can_retry: false },
    ])
    expect(screen.getByText('1')).toBeInTheDocument()
  })

  it('renders nothing visible when there are no tasks', () => {
    const { container } = renderWith([])
    expect(container.textContent).not.toContain('组合分析')
  })
})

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
})
