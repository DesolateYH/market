import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { ReportFormPage } from './ReportFormPage'

vi.mock('@/lib/portfolio-api', () => ({ listPortfolios: vi.fn() }))
vi.mock('@/lib/report-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/report-api')>('@/lib/report-api')
  return { ...actual, createTemplate: vi.fn(), updateTemplate: vi.fn(), getTemplate: vi.fn() }
})
import { listPortfolios } from '@/lib/portfolio-api'
import { createTemplate, updateTemplate, getTemplate } from '@/lib/report-api'

function renderAt(path: string) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path="/reports/new" element={<ReportFormPage />} />
          <Route path="/reports/:id/edit" element={<ReportFormPage />} />
          <Route path="/reports" element={<div>REPORTS LIST</div>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('ReportFormPage', () => {
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([
      { id: 'p1', name: '核心组合' },
      { id: 'p2', name: '卫星组合' },
    ] as never)
    vi.mocked(createTemplate).mockResolvedValue({ id: 't1' })
    vi.mocked(updateTemplate).mockResolvedValue()
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('creates a template with the picked sections, portfolios and recipients', async () => {
    renderAt('/reports/new')
    await waitFor(() => expect(screen.getByLabelText('核心组合')).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('名称'), { target: { value: '周报' } })
    fireEvent.change(screen.getByLabelText('输出格式'), { target: { value: 'html' } })
    fireEvent.click(screen.getByLabelText('核心组合'))
    fireEvent.click(screen.getByLabelText('AI 分析摘要'))
    fireEvent.change(screen.getByLabelText(/邮件收件人/), { target: { value: 'a@x.com, b@x.com' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))

    await waitFor(() =>
      expect(createTemplate).toHaveBeenCalledWith({
        name: '周报',
        output_format: 'html',
        // the two defaults plus the one just ticked
        sections: ['portfolio_overview', 'performance', 'ai_summary'],
        portfolio_ids: ['p1'],
        email_recipients: ['a@x.com', 'b@x.com'],
      }),
    )
    await waitFor(() => expect(screen.getByText('REPORTS LIST')).toBeInTheDocument())
  })

  it('refuses to save without a name or without a portfolio', async () => {
    renderAt('/reports/new')
    await waitFor(() => expect(screen.getByLabelText('核心组合')).toBeInTheDocument())

    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText('请填写名称')).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('名称'), { target: { value: '周报' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText('请至少选择一个组合')).toBeInTheDocument()
    expect(createTemplate).not.toHaveBeenCalled()
  })

  it('loads an existing template and updates it in place', async () => {
    vi.mocked(getTemplate).mockResolvedValue({
      id: 't9', name: '月报', output_format: 'xlsx',
      sections: ['portfolio_overview'], portfolio_ids: ['p2'],
      email_recipients: ['me@x.com'], created_at: '', updated_at: '',
    } as never)
    renderAt('/reports/t9/edit')

    await waitFor(() => expect(screen.getByLabelText('名称')).toHaveValue('月报'))
    await waitFor(() => expect(screen.getByLabelText('卫星组合')).toBeChecked())
    expect(screen.getByLabelText(/邮件收件人/)).toHaveValue('me@x.com')

    fireEvent.change(screen.getByLabelText('名称'), { target: { value: '月报 v2' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() =>
      expect(updateTemplate).toHaveBeenCalledWith('t9', expect.objectContaining({ name: '月报 v2', portfolio_ids: ['p2'] })),
    )
  })

  // Without this the failed fetch left a blank 「新建报表模板」 behind, and the
  // retyped template was created as a duplicate instead of updating the old one.
  it('refuses to degrade into a blank 新建报表模板 form when the template cannot be loaded', async () => {
    vi.mocked(getTemplate).mockRejectedValue(new Error('boom'))
    renderAt('/reports/t9/edit')

    expect(await screen.findByText('无法读取该模板')).toBeInTheDocument()
    expect(screen.queryByText('新建报表模板')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '保存' })).not.toBeInTheDocument()
    expect(createTemplate).not.toHaveBeenCalled()
  })

  it('loads the template on retry and then updates it in place', async () => {
    vi.mocked(getTemplate).mockRejectedValueOnce(new Error('boom')).mockResolvedValue({
      id: 't9', name: '月报', output_format: 'xlsx',
      sections: ['portfolio_overview'], portfolio_ids: ['p2'],
      email_recipients: [], created_at: '', updated_at: '',
    } as never)
    renderAt('/reports/t9/edit')

    fireEvent.click(await screen.findByRole('button', { name: '重试' }))
    expect(await screen.findByText('编辑报表模板')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(updateTemplate).toHaveBeenCalledWith('t9', expect.objectContaining({ name: '月报' })))
    expect(createTemplate).not.toHaveBeenCalled()
  })

  it('shows the server\'s own message when a save is rejected', async () => {
    // The backend answers 400 with a Chinese explanation
    // ("报表模板无效：请至少选择一个区块"); err.message on an AxiosError is
    // "Request failed with status code 400", which tells the user nothing.
    const axiosError = Object.assign(new Error('Request failed with status code 400'), {
      isAxiosError: true,
      response: { status: 400, data: { code: 'VALIDATION_ERROR', message: '报表模板无效：请至少选择一个区块' } },
    })
    vi.mocked(createTemplate).mockRejectedValue(axiosError)

    renderAt('/reports/new')
    await waitFor(() => expect(screen.getByLabelText('核心组合')).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('名称'), { target: { value: '周报' } })
    fireEvent.click(screen.getByLabelText('核心组合'))
    fireEvent.click(screen.getByLabelText('AI 分析摘要'))
    fireEvent.click(screen.getByRole('button', { name: '保存' }))

    expect(await screen.findByText(/请至少选择一个区块/)).toBeInTheDocument()
    expect(screen.queryByText(/Request failed/)).toBeNull()
  })
})

describe('ReportFormPage 行业分布区块', () => {
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([{ id: 'p1', name: '主组合' }] as never)
    vi.mocked(createTemplate).mockResolvedValue({ id: 't1' })
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // Where the money sits by industry is the one fact a report reader cannot
  // re-derive from the holdings table the report already carries.
  it('可以勾选行业分布并提交', async () => {
    renderAt('/reports/new')
    await waitFor(() => expect(screen.getByLabelText('主组合')).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('名称'), { target: { value: '月报' } })
    fireEvent.click(screen.getByLabelText('主组合'))
    fireEvent.click(screen.getByLabelText('持仓行业分布'))
    fireEvent.click(screen.getByRole('button', { name: '保存' }))

    await waitFor(() => expect(createTemplate).toHaveBeenCalled())
    expect(vi.mocked(createTemplate).mock.calls[0][0].sections).toContain('industry_mix')
  })

  // Classifying a book costs a look-through plus one upstream call per distinct
  // code, so a new template does not start out paying for it.
  it('默认不勾选行业分布', async () => {
    renderAt('/reports/new')
    expect(await screen.findByLabelText('持仓行业分布')).not.toBeChecked()
  })
})

describe('ReportFormPage 持仓变动区块', () => {
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([{ id: 'p1', name: '主组合' }] as never)
    vi.mocked(createTemplate).mockResolvedValue({ id: 't1' })
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // A monthly report that cannot say what changed during the month is a snapshot.
  it('可以勾选持仓变动并提交', async () => {
    renderAt('/reports/new')
    await waitFor(() => expect(screen.getByLabelText('主组合')).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('名称'), { target: { value: '月报' } })
    fireEvent.click(screen.getByLabelText('主组合'))
    fireEvent.click(screen.getByLabelText('持仓变动（近 30 天）'))
    fireEvent.click(screen.getByRole('button', { name: '保存' }))

    await waitFor(() => expect(createTemplate).toHaveBeenCalled())
    expect(vi.mocked(createTemplate).mock.calls[0][0].sections).toContain('position_changes')
  })
})
