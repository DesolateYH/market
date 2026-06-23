import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Routes, Route, useSearchParams } from 'react-router-dom'

vi.mock('@/lib/watchlist-api', () => ({
  listWatchlists: vi.fn(),
  createWatchlist: vi.fn(),
  deleteWatchlist: vi.fn(),
}))
vi.mock('@/lib/quote-api', () => ({ getQuote: vi.fn() }))
vi.mock('@/lib/settings-api', () => ({ fetchSettings: vi.fn() }))

import { listWatchlists } from '@/lib/watchlist-api'
import { getQuote } from '@/lib/quote-api'
import { fetchSettings } from '@/lib/settings-api'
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
    vi.mocked(fetchSettings).mockResolvedValue({
      ai_config: { provider: 'openai_compatible', base_url: '', api_key: '', model_name: '', tushare_token: '' },
      source_config: { market_quotes_enabled: true, information_sources: [] },
    } as never)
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

  it('shows a token hint linking to /settings for A-share rows when no token', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByRole('link', { name: /需配置 token/ })).toBeInTheDocument())
    expect(screen.getByRole('link', { name: /需配置 token/ })).toHaveAttribute('href', '/settings')
  })

  it('navigates to quick-analyze with the code when a row is clicked', async () => {
    renderPage()
    await waitFor(() => screen.getByText('NVIDIA'))
    fireEvent.click(screen.getByText('NVIDIA'))
    await waitFor(() => expect(screen.getByText('ANALYZE:NVDA')).toBeInTheDocument())
  })
})
