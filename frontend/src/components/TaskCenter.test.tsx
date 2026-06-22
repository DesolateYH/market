import { afterEach, describe, expect, it, vi } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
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
