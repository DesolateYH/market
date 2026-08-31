import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { ReportsPage } from './ReportsPage'

vi.mock('sonner', () => ({ toast: Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() }) }))
vi.mock('@/lib/report-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/report-api')>('@/lib/report-api')
  return { ...actual, listTemplates: vi.fn(), renderTemplate: vi.fn(), deleteTemplate: vi.fn(), createTemplate: vi.fn() }
})
import { toast } from 'sonner'
import { listTemplates, deleteTemplate, renderTemplate, createTemplate } from '@/lib/report-api'
import { acceptConfirm, rejectConfirm } from '@/test/confirm'
import { withMobileViewport } from '@/test/viewport'

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter><ReportsPage /></MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('ReportsPage', () => {
  beforeEach(() => {
    vi.mocked(listTemplates).mockResolvedValue([
      { id: 't1', name: '周报', output_format: 'xlsx', sections: ['performance'], portfolio_ids: ['p1'], email_recipients: [], created_at: '', updated_at: '' },
    ])
  })
  afterEach(() => cleanup())

  it('renders template cards', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('周报')).toBeInTheDocument())
    expect(screen.getByText(/Excel/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '立即生成' })).toBeInTheDocument()
  })

  it('confirms before deleting and skips the call when cancelled', async () => {
    renderPage()
    await waitFor(() => screen.getByText('周报'))
    fireEvent.click(screen.getByRole('button', { name: '删除' }))
    await screen.findByRole('dialog')
    rejectConfirm()
    expect(vi.mocked(deleteTemplate)).not.toHaveBeenCalled()

    fireEvent.click(screen.getByRole('button', { name: '删除' }))
    await screen.findByRole('dialog')
    acceptConfirm()
    await waitFor(() => expect(vi.mocked(deleteTemplate)).toHaveBeenCalledWith('t1'))
  })

  it('duplicates a template with a copied name and the same config', async () => {
    vi.mocked(createTemplate).mockResolvedValue({ id: 't2' })
    renderPage()
    await waitFor(() => screen.getByText('周报'))
    fireEvent.click(screen.getByRole('button', { name: '复制' }))
    await waitFor(() =>
      expect(createTemplate).toHaveBeenCalledWith({
        name: '周报 副本',
        output_format: 'xlsx',
        sections: ['performance'],
        portfolio_ids: ['p1'],
        email_recipients: [],
      }),
    )
  })

  it('toasts on render success instead of a blocking alert', async () => {
    vi.mocked(renderTemplate).mockResolvedValue({ id: 'r1' } as never)
    renderPage()
    await waitFor(() => screen.getByText('周报'))
    fireEvent.click(screen.getByRole('button', { name: '立即生成' }))
    await waitFor(() => expect(vi.mocked(toast.success)).toHaveBeenCalled())
  })
})

describe('ReportsPage 手机端', () => {
  beforeEach(() => {
    vi.mocked(listTemplates).mockResolvedValue([
      {
        id: 't1', name: '周报', output_format: 'xlsx', sections: ['performance'],
        portfolio_ids: ['p1'], email_recipients: ['a@b.com'], created_at: '', updated_at: '',
      },
    ] as never)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('模板是列表行，立即生成留在行里，复制与删除进菜单', async () => {
    await withMobileViewport(async () => {
      renderPage()
      expect(await screen.findByRole('link', { name: '周报' })).toBeInTheDocument()
      expect(screen.getByRole('button', { name: '立即生成' })).toBeInTheDocument()
      expect(screen.queryByRole('button', { name: /复制/ })).toBeNull()
      expect(screen.getByRole('button', { name: '周报 的操作' })).toBeInTheDocument()
    })
  })

  // Who a scheduled report reaches is the field most worth checking before
  // pressing 立即生成.
  it('收件人不会在手机上被丢掉', async () => {
    await withMobileViewport(async () => {
      renderPage()
      await screen.findByRole('link', { name: '周报' })
      expect(screen.getByText(/邮件：a@b.com/)).toBeInTheDocument()
      expect(screen.getByText(/Excel/)).toBeInTheDocument()
    })
  })

  it('菜单里的删除写明删的是模板', async () => {
    const user = userEvent.setup()
    await withMobileViewport(async () => {
      renderPage()
      // Radix opens on pointerdown, which fireEvent.click does not produce.
      await user.click(await screen.findByRole('button', { name: '周报 的操作' }))
      expect(await screen.findByRole('menuitem', { name: /复制模板/ })).toBeInTheDocument()
      expect(screen.getByRole('menuitem', { name: /删除模板/ })).toBeInTheDocument()
    })
  })

  it('加载态就是行的形状，不是一块灰板', async () => {
    let resolve: (v: unknown) => void = () => {}
    vi.mocked(listTemplates).mockReturnValue(new Promise((r) => { resolve = r as never }) as never)
    await withMobileViewport(async () => {
      renderPage()
      // role=status is a live region, not name-from-content, so the label is
      // asserted as text — the same way ListSkeleton's own test does.
      expect(await screen.findByText('正在加载报表模板')).toBeInTheDocument()
      resolve([])
    })
  })
})
