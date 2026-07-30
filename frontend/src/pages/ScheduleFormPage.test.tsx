import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { ScheduleFormPage } from './ScheduleFormPage'

vi.mock('@/lib/portfolio-api', () => ({
  listPortfolios: vi.fn().mockResolvedValue([{
    id: 'p1',
    name: '核心组合',
    description: '',
    cash_amount: 0,
    risk_profile: 'balanced',
    holdings_count: 1,
    created_at: 0,
    updated_at: 0,
  }]),
}))
vi.mock('@/lib/report-api', () => ({ listTemplates: vi.fn().mockResolvedValue([]) }))
vi.mock('@/lib/schedule-api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/schedule-api')>()
  return {
    ...actual,
    createSchedule: vi.fn().mockResolvedValue({ id: 's1' }),
    getSchedule: vi.fn(),
    updateSchedule: vi.fn(),
  }
})

import { createSchedule } from '@/lib/schedule-api'

function renderForm() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={['/schedules/new']}>
        <Routes>
          <Route path="/schedules/new" element={<ScheduleFormPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('ScheduleFormPage', () => {
  afterEach(() => cleanup())

  it('creates generate_recommendation schedules with portfolio payload', async () => {
    const user = userEvent.setup()
    renderForm()
    await user.type(screen.getByLabelText('名称'), '每日调仓')
    await user.selectOptions(screen.getByLabelText('任务类型'), 'generate_recommendation')
    await waitFor(() => expect(screen.getByText('核心组合')).toBeInTheDocument())
    await user.selectOptions(screen.getByLabelText('目标组合'), 'p1')
    await user.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(createSchedule).toHaveBeenCalledWith(expect.objectContaining({
      name: '每日调仓',
      kind: 'generate_recommendation',
      payload: { portfolio_id: 'p1' },
    })))
  })

  it('explains each job kind, including that the alert check is now optional', async () => {
    const user = userEvent.setup()
    renderForm()
    await waitFor(() => expect(screen.getByLabelText('任务类型')).toBeInTheDocument())
    await user.selectOptions(screen.getByLabelText('任务类型'), 'evaluate_alerts')
    // Alerts run on their own now; this schedule kind used to be the only way to
    // get one to fire, and the form should not still imply that.
    expect(await screen.findByText(/已经每 15 分钟自动检查一次/)).toBeInTheDocument()
  })
})
