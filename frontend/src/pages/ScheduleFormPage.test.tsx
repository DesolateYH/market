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

  it('offers a market-close preset and no longer offers the every-minute one', async () => {
    renderForm()
    await waitFor(() => expect(screen.getByLabelText('任务类型')).toBeInTheDocument())
    expect(screen.getByRole('button', { name: '每工作日 15:30（收盘后）' })).toBeInTheDocument()
    // One stray click used to configure an AI analysis every 60 seconds.
    expect(screen.queryByRole('button', { name: '每分钟' })).not.toBeInTheDocument()
  })

  it('spells out the schedule under the cron input, and flags one it cannot read', async () => {
    const user = userEvent.setup()
    renderForm()
    await waitFor(() => expect(screen.getByLabelText('任务类型')).toBeInTheDocument())
    expect(screen.getByText('每天 16:00')).toBeInTheDocument()
    expect(screen.getByText(/北京时间/)).toBeInTheDocument()

    const cron = screen.getByLabelText(/自定义 Cron 表达式/)
    await user.clear(cron)
    await user.type(cron, '0 16 * * 1~5')
    expect(await screen.findByText('无法识别这个表达式，请检查格式')).toBeInTheDocument()
  })

  it('fills the cron input from a preset', async () => {
    const user = userEvent.setup()
    renderForm()
    await waitFor(() => expect(screen.getByLabelText('任务类型')).toBeInTheDocument())
    await user.click(screen.getByRole('button', { name: '每工作日 15:30（收盘后）' }))
    expect(screen.getByLabelText(/自定义 Cron 表达式/)).toHaveValue('30 15 * * 1-5')
    expect(screen.getByText('每周一至周五 15:30')).toBeInTheDocument()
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
