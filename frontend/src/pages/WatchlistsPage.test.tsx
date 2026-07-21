import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Routes, Route, useSearchParams } from 'react-router-dom'

vi.mock('@/lib/watchlist-api', () => ({
  listWatchlists: vi.fn(),
  createWatchlist: vi.fn(),
  updateWatchlist: vi.fn(),
  deleteWatchlist: vi.fn(),
}))
vi.mock('@/lib/quote-api', () => ({ getQuote: vi.fn() }))

import { listWatchlists, updateWatchlist } from '@/lib/watchlist-api'
import { getQuote } from '@/lib/quote-api'
import { WatchlistsPage } from './WatchlistsPage'

function AnalyzeStub() {
  const [sp] = useSearchParams()
  return <div>ANALYZE:{sp.get('code')}</div>
}

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={['/watchlists']}>
        <Routes>
          <Route path="/watchlists" element={<WatchlistsPage />} />
          <Route path="/quick-analyze" element={<AnalyzeStub />} />
          <Route path="/settings" element={<div>SETTINGS</div>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('WatchlistsPage', () => {
  beforeEach(() => {
    vi.mocked(listWatchlists).mockResolvedValue([
      { id: 'w1', name: '科技股', items: [{ code: '600519', note: '' }, { code: 'NVDA', note: '' }], created_at: '', updated_at: '' },
    ])
    vi.mocked(getQuote).mockImplementation((code: string) =>
      code === 'NVDA'
        ? Promise.resolve({ code: 'NVDA', name: 'NVIDIA', price: 120.5, close: 121, currency: 'USD' })
        : Promise.reject(new Error('token required')),
    )
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('renders a quote row with value', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('NVIDIA')).toBeInTheDocument())
    expect(screen.getByText('$120.50')).toBeInTheDocument()
  })

  it('shows the absolute day change next to the percent change', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('NVIDIA')).toBeInTheDocument())
    expect(screen.getByText('-0.50')).toBeInTheDocument()
  })

  it('shows a token hint for A-share rows when no token', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText(/需配置 token/)).toBeInTheDocument())
  })

  it('navigates to quick-analyze with the code when a row is clicked', async () => {
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    fireEvent.click(screen.getByText('NVIDIA'))
    await waitFor(() => expect(screen.getByText('ANALYZE:NVDA')).toBeInTheDocument())
  })

  it('removes a single code without navigating away', async () => {
    vi.mocked(updateWatchlist).mockResolvedValue()
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    fireEvent.click(screen.getByRole('button', { name: '移除 NVDA' }))
    await waitFor(() =>
      expect(updateWatchlist).toHaveBeenCalledWith('w1', {
        name: '科技股',
        items: [{ code: '600519', note: '' }],
      }),
    )
    expect(screen.queryByText(/ANALYZE:/)).not.toBeInTheDocument()
  })

  it('appends a code to an existing watchlist', async () => {
    vi.mocked(updateWatchlist).mockResolvedValue()
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    fireEvent.change(screen.getByPlaceholderText('添加代码'), { target: { value: 'TSM' } })
    fireEvent.click(screen.getByRole('button', { name: '添加' }))
    await waitFor(() =>
      expect(updateWatchlist).toHaveBeenCalledWith('w1', {
        name: '科技股',
        items: [
          { code: '600519', note: '' },
          { code: 'NVDA', note: '' },
          { code: 'TSM', note: '' },
        ],
      }),
    )
  })

  it('ignores adding a code that is already in the list', async () => {
    vi.mocked(updateWatchlist).mockResolvedValue()
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    fireEvent.change(screen.getByPlaceholderText('添加代码'), { target: { value: 'NVDA' } })
    fireEvent.click(screen.getByRole('button', { name: '添加' }))
    await waitFor(() => expect(screen.getByPlaceholderText('添加代码')).toHaveValue(''))
    expect(updateWatchlist).not.toHaveBeenCalled()
  })
})
