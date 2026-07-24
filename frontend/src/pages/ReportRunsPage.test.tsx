import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { ReportRunsPage } from './ReportRunsPage'
import type { ReportRun } from '@/lib/report-api'

vi.mock('@/lib/report-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/report-api')>('@/lib/report-api')
  return { ...actual, listRuns: vi.fn(), listTemplates: vi.fn() }
})
import { listRuns, listTemplates } from '@/lib/report-api'

const run: ReportRun = {
  id: 'r1',
  template_id: 't1',
  triggered_by: 'manual',
  status: 'completed',
  generated_at: '2026-07-01T00:00:00Z',
  file_path: '/tmp/r1.md',
  output_format: 'markdown',
  error_message: '',
}

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter><ReportRunsPage /></MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('ReportRunsPage', () => {
  beforeEach(() => {
    vi.mocked(listRuns).mockResolvedValue([run])
    vi.mocked(listTemplates).mockResolvedValue([])
  })
  afterEach(() => cleanup())

  it('renders run rows', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByRole('cell', { name: '完成' })).toBeInTheDocument())
    expect(screen.getByText('最近生成')).toBeInTheDocument()
    expect(screen.getByText('下载')).toBeInTheDocument()
  })

  it('shows the template name for each run', async () => {
    vi.mocked(listTemplates).mockResolvedValue([
      { id: 't1', name: '周报', output_format: 'markdown', sections: [], portfolio_ids: [], email_recipients: [], created_at: '', updated_at: '' },
    ])
    renderPage()
    await waitFor(() => expect(screen.getByRole('cell', { name: '完成' })).toBeInTheDocument())
    expect(screen.getByText('周报')).toBeInTheDocument()
  })

  it('shows empty state without the table when there are no runs', async () => {
    vi.mocked(listRuns).mockResolvedValue([])
    renderPage()
    await waitFor(() => expect(screen.getByText('还没有生成记录。')).toBeInTheDocument())
    expect(screen.queryByText('最近生成')).not.toBeInTheDocument()
  })

  it('shows error state with retry when loading fails', async () => {
    vi.mocked(listRuns).mockRejectedValue(new Error('boom'))
    renderPage()
    await waitFor(() => expect(screen.getByText('加载失败')).toBeInTheDocument())
    expect(screen.getByRole('button', { name: '重试' })).toBeInTheDocument()
    expect(screen.queryByText('还没有生成记录。')).not.toBeInTheDocument()
    expect(screen.queryByText('最近生成')).not.toBeInTheDocument()
  })

  it('filters runs by status', async () => {
    vi.mocked(listRuns).mockResolvedValue([
      run,
      { ...run, id: 'r2', status: 'failed', error_message: '超时' },
    ])
    renderPage()
    await waitFor(() => expect(screen.getByRole('cell', { name: '完成' })).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('状态筛选'), { target: { value: 'failed' } })
    expect(screen.queryByRole('cell', { name: '完成' })).not.toBeInTheDocument()
    expect(screen.getByRole('cell', { name: /失败/ })).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('状态筛选'), { target: { value: 'all' } })
    expect(screen.getByRole('cell', { name: '完成' })).toBeInTheDocument()
  })

  it('shows a no-match hint when the filter excludes every run', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByRole('cell', { name: '完成' })).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('状态筛选'), { target: { value: 'running' } })
    expect(screen.getByText('没有匹配的记录。')).toBeInTheDocument()
  })
})
