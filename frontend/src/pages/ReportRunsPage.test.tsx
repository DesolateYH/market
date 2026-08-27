import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { ReportRunsPage } from './ReportRunsPage'
import { withMobileViewport } from '@/test/viewport'
import type { ReportRun } from '@/lib/report-api'

vi.mock('@/lib/report-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/report-api')>('@/lib/report-api')
  return {
    ...actual,
    listRuns: vi.fn(),
    listTemplates: vi.fn(),
    deleteReportRun: vi.fn().mockResolvedValue(undefined),
    renderTemplate: vi.fn().mockResolvedValue({ run_id: 'r2' }),
  }
})
import { deleteReportRun, listRuns, listTemplates, renderTemplate } from '@/lib/report-api'
import { acceptConfirm, rejectConfirm } from '@/test/confirm'

const run: ReportRun = {
  id: 'r1',
  template_id: 't1',
  triggered_by: 'manual',
  status: 'completed',
  generated_at: '2026-07-01T00:00:00Z',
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
    await waitFor(() => expect(screen.getByRole('cell', { name: '已完成' })).toBeInTheDocument())
    expect(screen.getByText('最近生成')).toBeInTheDocument()
    expect(screen.getByText('下载')).toBeInTheDocument()
  })

  it('shows the template name for each run', async () => {
    vi.mocked(listTemplates).mockResolvedValue([
      { id: 't1', name: '周报', output_format: 'markdown', sections: [], portfolio_ids: [], email_recipients: [], created_at: '', updated_at: '' },
    ])
    renderPage()
    await waitFor(() => expect(screen.getByRole('cell', { name: '已完成' })).toBeInTheDocument())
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
    await waitFor(() => expect(screen.getByRole('cell', { name: '已完成' })).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('状态筛选'), { target: { value: 'failed' } })
    expect(screen.queryByRole('cell', { name: '已完成' })).not.toBeInTheDocument()
    expect(screen.getByRole('cell', { name: /失败/ })).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('状态筛选'), { target: { value: 'all' } })
    expect(screen.getByRole('cell', { name: '已完成' })).toBeInTheDocument()
  })

  it('shows a no-match hint when the filter excludes every run', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByRole('cell', { name: '已完成' })).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('状态筛选'), { target: { value: 'running' } })
    expect(screen.getByText('没有匹配的记录。')).toBeInTheDocument()
  })

  it('deletes a run after confirming, so old files can be cleared', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText(/周报|markdown|MARKDOWN/i)).toBeInTheDocument())

    fireEvent.click(screen.getByRole('button', { name: /删除本次报表/ }))
    await screen.findByRole('dialog')
    acceptConfirm()
    await waitFor(() => expect(deleteReportRun).toHaveBeenCalledWith('r1'))
  })

  it('keeps the run when the confirm is dismissed', async () => {
    vi.mocked(deleteReportRun).mockClear()
    renderPage()
    fireEvent.click(await screen.findByRole('button', { name: /删除本次报表/ }))
    await screen.findByRole('dialog')
    rejectConfirm()
    expect(deleteReportRun).not.toHaveBeenCalled()
  })

  it('shows a completed run\'s delivery problem, not just 已完成', async () => {
    // The file rendered, so the run is completed and downloadable — but the
    // email never went out, and "已完成" alone would read as "delivered".
    vi.mocked(listRuns).mockResolvedValue([
      { ...run, error_message: '报表已生成，但邮件发送失败，请检查邮件（SMTP）设置' },
    ])
    vi.mocked(listTemplates).mockResolvedValue([])
    renderPage()
    expect(await screen.findByText(/邮件发送失败/)).toBeInTheDocument()
  })
})

describe('ReportRunsPage 失败后重新生成', () => {
  const failed: ReportRun = {
    id: 'r9', template_id: 't1', triggered_by: 'scheduled', status: 'failed',
    generated_at: '2026-07-01T00:00:00Z', output_format: 'markdown',
    error_message: '任务未能正常结束（服务已重启）',
  }
  beforeEach(() => {
    vi.mocked(listRuns).mockResolvedValue([failed])
    vi.mocked(listTemplates).mockResolvedValue([{ id: 't1', name: '月报' }] as never)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // A failed row offered only 删除: getting the report meant leaving this page,
  // finding the template and clicking 立即生成 there.
  it('失败的一行可以直接重新生成', async () => {
    renderPage()

    fireEvent.click(await screen.findByRole('button', { name: /重新生成/ }))
    await waitFor(() => expect(vi.mocked(renderTemplate)).toHaveBeenCalledWith('t1'))
  })

  it('完成的一行不提供重新生成', async () => {
    vi.mocked(listRuns).mockResolvedValue([{ ...failed, status: 'completed', error_message: '' }])
    renderPage()

    await waitFor(() => expect(screen.getByText('月报')).toBeInTheDocument())
    expect(screen.queryByRole('button', { name: /重新生成/ })).toBeNull()
  })

  // Nothing to re-run against, so the button would only produce an error.
  it('模板已删除时不提供重新生成', async () => {
    vi.mocked(listTemplates).mockResolvedValue([])
    renderPage()

    await waitFor(() => expect(screen.getByText(/服务已重启/)).toBeInTheDocument())
    expect(screen.queryByRole('button', { name: /重新生成/ })).toBeNull()
  })

  it('模板名链接到模板本身', async () => {
    renderPage()

    expect(await screen.findByRole('link', { name: '月报' })).toHaveAttribute('href', '/reports/t1/edit')
  })

  describe('在手机上', () => {
    // The sixth column of six is the actions, so at minWidth={640} this was a
    // list whose only purpose is getting at a file, with no way to get at it.
    it('换成列表行，下载和删除都在屏幕里', async () => {
      // This describe's own fixture is a failed run; 下载 only exists on a
      // completed one.
      vi.mocked(listRuns).mockResolvedValue([run])
      vi.mocked(listTemplates).mockResolvedValue([
        { id: 't1', name: '周报', output_format: 'markdown', sections: [], portfolio_ids: [], email_recipients: [], created_at: '', updated_at: '' },
      ])
      await withMobileViewport(async () => {
        renderPage()
        await screen.findByRole('link', { name: '周报' })
        expect(screen.queryByRole('table')).toBeNull()
        expect(screen.getByRole('button', { name: /下载/ })).toBeInTheDocument()
        expect(screen.getByRole('button', { name: /删除本次报表/ })).toBeInTheDocument()
        expect(screen.getByText(/MARKDOWN · 手动/)).toBeInTheDocument()
      })
    })

    // The reason a run failed is the only thing that makes the row actionable.
    it('失败的行写出原因，并给出重新生成', async () => {
      vi.mocked(listRuns).mockResolvedValue([
        { ...run, status: 'failed', error_message: 'AI 超时' },
      ])
      vi.mocked(listTemplates).mockResolvedValue([
        { id: 't1', name: '周报', output_format: 'markdown', sections: [], portfolio_ids: [], email_recipients: [], created_at: '', updated_at: '' },
      ])
      await withMobileViewport(async () => {
        renderPage()
        expect(await screen.findByText('AI 超时')).toBeInTheDocument()
        expect(screen.getByRole('button', { name: /重新生成/ })).toBeInTheDocument()
      })
    })
  })
})
