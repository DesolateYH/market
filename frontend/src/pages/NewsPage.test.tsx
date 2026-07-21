import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { NewsPage } from './NewsPage'

vi.mock('@/lib/news-api', async (importOriginal) => ({
  ...(await importOriginal() as object),
  listNews: vi.fn(),
  listNewsFilters: vi.fn(),
  refreshNews: vi.fn(),
}))
const mockUseAuth = vi.fn()
vi.mock('@/components/auth-context', () => ({ useAuth: () => mockUseAuth() }))

import { listNews, listNewsFilters, refreshNews } from '@/lib/news-api'

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <NewsPage />
    </QueryClientProvider>,
  )
}

describe('NewsPage', () => {
  beforeEach(() => {
    mockUseAuth.mockReturnValue({ user: { id: 'u1', username: 'admin', role: 'admin' }, status: 'authenticated' })
    vi.mocked(listNewsFilters).mockResolvedValue({ sources: [{ key: 'sina', label: '新浪财经' }], categories: ['宏观'] })
    vi.mocked(listNews).mockResolvedValue([
      { id: 'n1', title: '央行宣布降准', url: 'https://x/1', source_key: 'sina', source_label: '新浪财经', category: '宏观', published_at: 0, fetched_at: 0 },
    ])
    vi.mocked(refreshNews).mockResolvedValue({ fetched: 3, warnings: [] })
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('renders news items', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('央行宣布降准')).toBeInTheDocument())
  })

  it('lets an admin trigger a manual refresh', async () => {
    renderPage()
    await waitFor(() => screen.getByText('央行宣布降准'))
    fireEvent.click(screen.getByRole('button', { name: /刷新/ }))
    await waitFor(() => expect(refreshNews).toHaveBeenCalled())
  })

  it('hides the refresh button for non-admin users', async () => {
    mockUseAuth.mockReturnValue({ user: { id: 'u2', username: 'user', role: 'member' }, status: 'authenticated' })
    renderPage()
    await waitFor(() => screen.getByText('央行宣布降准'))
    expect(screen.queryByRole('button', { name: /刷新/ })).not.toBeInTheDocument()
  })
})
