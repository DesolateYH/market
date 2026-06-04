import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { ReportsPage } from './ReportsPage'

vi.mock('@/lib/report-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/report-api')>('@/lib/report-api')
  return { ...actual, listTemplates: vi.fn(), renderTemplate: vi.fn(), deleteTemplate: vi.fn() }
})
import { listTemplates } from '@/lib/report-api'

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
})
