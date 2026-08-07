import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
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
