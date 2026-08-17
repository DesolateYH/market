import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { AssetDetailPage } from './AssetDetailPage'
import { fetchAssetDetail, type AssetDetail } from '@/lib/ask-api'

vi.mock('@/lib/ask-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/ask-api')>('@/lib/ask-api')
  return { ...actual, fetchAssetDetail: vi.fn() }
})

const detail: AssetDetail = {
  code: '110022',
  name: '易方达消费行业股票',
  quote: {
    code: '110022',
    name: '易方达消费行业股票',
    net_value: '3.9210',
    accumulated_net_value: '5.1230',
    date: '2026-08-11',
    today_change_pct: 1.24,
  },
  held_in: [
    { portfolio_id: 'p1', portfolio_name: '核心组合', amount: 6000, weight_pct: 60 },
    { portfolio_id: 'p2', portfolio_name: '卫星组合', amount: 1000, weight_pct: 10 },
  ],
  total_amount: 7000,
  disclosure: {
    fund_code: '110022',
    report_date: '2026-06-30',
    holdings: [{ stock_code: '600519', stock_name: '贵州茅台', weight_pct: 9.77 }],
  },
  verdicts: [],
  news: [],
}

function renderPage(data: AssetDetail = detail) {
  vi.mocked(fetchAssetDetail).mockResolvedValue(data)
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={['/assets/110022']}>
        <Routes>
          <Route path="/assets/:code" element={<AssetDetailPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('AssetDetailPage', () => {
  it('汇总行情、持仓、重仓披露', async () => {
    renderPage()

    expect(await screen.findByRole('heading', { name: '易方达消费行业股票' })).toBeInTheDocument()
    expect(screen.getByText('3.9210')).toBeInTheDocument()
    expect(screen.getByText('5.1230')).toBeInTheDocument()
    expect(screen.getByText('核心组合')).toBeInTheDocument()
    expect(screen.getByText('贵州茅台')).toBeInTheDocument()
  })

  // The same ¥1,000 is a rounding error in one book and a tenth of another, so
  // the weight is stated per portfolio and the page says why.
  it('各组合内的占比分别给出，并说明为什么这样算', async () => {
    renderPage()

    expect(await screen.findByText('60.0%')).toBeInTheDocument()
    expect(screen.getByText('10.0%')).toBeInTheDocument()
    expect(screen.getByText(/同样一笔钱在小组合里是重仓/)).toBeInTheDocument()
  })

  it('披露区块带上报告期与覆盖率', async () => {
    renderPage()

    expect(await screen.findByText(/截至 2026-06-30 的十大重仓/)).toBeInTheDocument()
    expect(screen.getByText(/基金按季度披露，这之后的调仓看不到/)).toBeInTheDocument()
  })

  // One upstream being down leaves a gap, not a blank page.
  it('行情取不到时其他区块照常显示', async () => {
    renderPage({ ...detail, quote: undefined, quote_error: '上游超时' })

    expect(await screen.findByText(/这次没能取到行情：上游超时/)).toBeInTheDocument()
    expect(screen.getByText('核心组合')).toBeInTheDocument()
    expect(screen.getByText('贵州茅台')).toBeInTheDocument()
  })

  // Reachable from the watchlist and from a recommendation, neither of which
  // implies a position — "你没持有" is the answer, not an error.
  it('未持有时给出下一步，而不是报错', async () => {
    renderPage({ ...detail, held_in: [], total_amount: 0 })

    expect(await screen.findByText(/任何组合里都没有这只标的/)).toBeInTheDocument()
  })

  it('没有披露时说明可能的原因', async () => {
    renderPage({ ...detail, disclosure: undefined })

    expect(await screen.findByText(/可能是场内标的、也可能上游暂时不可用/)).toBeInTheDocument()
  })

  it('取数失败时给可重试的错误态', async () => {
    vi.mocked(fetchAssetDetail).mockRejectedValue(new Error('boom'))
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={client}>
        <MemoryRouter initialEntries={['/assets/110022']}>
          <Routes>
            <Route path="/assets/:code" element={<AssetDetailPage />} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    )

    expect(await screen.findByText('未能取到该标的的信息')).toBeInTheDocument()
  })
})

describe('AssetDetailPage 行业', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // "什么行业的" is the first question about a share, and every other thing the
  // app knows about the code is already gathered on this page.
  it('names the industry a share trades under', async () => {
    renderPage({ ...detail, industry: '白酒Ⅱ' })
    expect(await screen.findByText(/白酒Ⅱ/)).toBeInTheDocument()
  })

  // A fund has no industry board; an empty label would read as a lookup that failed.
  it('shows no industry line for a code that has none', async () => {
    renderPage({ ...detail, industry: undefined })
    await waitFor(() => expect(fetchAssetDetail).toHaveBeenCalled())
    expect(screen.queryByText(/所属行业/)).toBeNull()
  })
})
