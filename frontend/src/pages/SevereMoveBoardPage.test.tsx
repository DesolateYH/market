import { describe, it, expect, vi, afterEach, beforeEach } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { SevereMoveBoardPage } from './SevereMoveBoardPage'
import { withMobileViewport } from '@/test/viewport'
import * as api from '@/lib/severe-move-api'

vi.mock('@/lib/severe-move-api')

function renderPage() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter>
        <SevereMoveBoardPage />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

const board: api.SevereMoveBoard = {
  as_of: '2026-11-30',
  index_name: '深证A指',
  index_close: 2196.997,
  index_change_pct: 3.45,
  rows: [
    {
      code: '002771', name: '真视通', change_pct: 3.51, date: '2026-11-30', close: 21.84,
      deviation_pct: 99.91, window_days: 10, critical_price: 21.85, headroom_pct: 0.05,
      triggered: false, next_critical_flat: 24.145, next_headroom_pct: 10.56,
    },
    {
      code: '002148', name: '北纬科技', change_pct: 3.07, date: '2026-11-24', close: 11.41,
      deviation_pct: 100.09, window_days: 10, critical_price: 11.404, headroom_pct: -0.05,
      triggered: true, reset_after: '2026-11-13', next_critical_flat: 22.82, next_headroom_pct: 100,
    },
  ],
  failed: ['没取到的票'],
  suspended: [],
}

describe('SevereMoveBoardPage', () => {
  afterEach(() => cleanup())
  beforeEach(() => {
    vi.mocked(api.getSevereMoveBoard).mockResolvedValue(board)
  })

  it('shows the critical price and how far the price is from it', async () => {
    renderPage()
    expect(await screen.findByText('真视通')).toBeInTheDocument()
    expect(screen.getByText('21.850')).toBeInTheDocument()
    expect(screen.getByText('+0.05%')).toBeInTheDocument()
    expect(screen.getByText(/2026-11-30 · 深证A指 2197\.00/)).toBeInTheDocument()
  })

  it('says 已触发 instead of a negative headroom', async () => {
    renderPage()
    expect(await screen.findByText('已触发')).toBeInTheDocument()
    expect(screen.queryByText('-0.05%')).not.toBeInTheDocument()
    expect(screen.getByText('2026-11-13 触发后重新起算')).toBeInTheDocument()
  })

  it('names the stocks it could not price', async () => {
    renderPage()
    expect(await screen.findByText('日线没取到、没有算的：没取到的票')).toBeInTheDocument()
  })

  it('shows the failure, not an empty board, when the request fails', async () => {
    vi.mocked(api.getSevereMoveBoard).mockRejectedValue(new Error('行情没取到'))
    renderPage()
    expect(await screen.findByText('卡异动看板没算出来')).toBeInTheDocument()
    expect(screen.queryByText('暂无数据')).not.toBeInTheDocument()
  })

  it('is a list, not a seven-column table, on a phone', async () => {
    await withMobileViewport(async () => {
      renderPage()
      expect(await screen.findByText('真视通')).toBeInTheDocument()
      expect(screen.queryByRole('table')).not.toBeInTheDocument()
      expect(screen.getByText(/临界价 21\.850/)).toBeInTheDocument()
    })
  })
})
