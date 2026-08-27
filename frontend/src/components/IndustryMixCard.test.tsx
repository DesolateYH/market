import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'

vi.mock('@/lib/look-through-api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/look-through-api')>()),
  fetchIndustryMix: vi.fn(),
  fetchAccountIndustryMix: vi.fn(),
}))

import { IndustryMixCard } from './IndustryMixCard'
import { fetchAccountIndustryMix, fetchIndustryMix, type IndustryMix } from '@/lib/look-through-api'
import { withMobileViewport } from '@/test/viewport'

const mixed: IndustryMix = {
  total_amount: 15000,
  classified_amount: 7000,
  slices: [
    { industry: '白酒Ⅱ', amount: 5800, weight_pct: 38.67, via_codes: ['600519', '000858'] },
    { industry: '电池', amount: 1200, weight_pct: 8, via_codes: ['300750'] },
  ],
  uncategorized: [
    { code: '005827', name: '基金未披露部分', amount: 7000, reason: '基金只披露十大重仓，其余仓位无从归类' },
    { code: '510300', name: '沪深300ETF', amount: 1000, reason: '该代码没有所属行业板块：510300' },
  ],
  findings: [
    {
      rule: 'industry_concentration',
      severity: 'warning',
      title: '单一行业占比 38.7%：白酒Ⅱ',
      detail: '由 600519、000858 两个代码叠出来，超过 25% 阈值。',
      codes: ['600519', '000858'],
    },
  ],
  caveats: ['占比的分母是全部持仓金额（不含现金），所以各行业与「无法归类」加起来是 100%。'],
}

function renderCard() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter>
        <IndustryMixCard portfolioId="p1" />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('IndustryMixCard', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('lists the industries biggest first, with the codes behind each one', async () => {
    vi.mocked(fetchIndustryMix).mockResolvedValue(mixed)
    renderCard()

    const rows = await screen.findAllByRole('row')
    // Header + two slices + the uncategorised total.
    expect(rows.length).toBeGreaterThanOrEqual(3)
    expect(rows[1]).toHaveTextContent('白酒Ⅱ')
    expect(rows[1]).toHaveTextContent('38.7%')
    expect(rows[1]).toHaveTextContent('600519')
  })

  // The money with no industry is most of this portfolio. A chart of the slices
  // alone would be read as the whole book.
  it('shows the money that could not be classified, and why', async () => {
    vi.mocked(fetchIndustryMix).mockResolvedValue(mixed)
    renderCard()

    expect((await screen.findAllByText(/无法归类/)).length).toBeGreaterThan(0)
    expect(screen.getByText(/基金只披露十大重仓/)).toBeInTheDocument()
    expect(screen.getByText(/该代码没有所属行业板块/)).toBeInTheDocument()
  })

  // The denominator is what makes 38.7% mean anything.
  it('states the denominator next to the numbers', async () => {
    vi.mocked(fetchIndustryMix).mockResolvedValue(mixed)
    renderCard()

    expect(await screen.findByText(/分母是全部持仓金额/)).toBeInTheDocument()
  })

  // Nothing classified is not "0% in everything".
  it('says there is nothing to show rather than drawing an empty chart', async () => {
    vi.mocked(fetchIndustryMix).mockResolvedValue({
      total_amount: 0,
      classified_amount: 0,
      slices: [],
      uncategorized: [],
      findings: [],
      caveats: [],
    })
    renderCard()

    await waitFor(() => expect(fetchIndustryMix).toHaveBeenCalled())
    expect(await screen.findByText(/还没有可以归类的持仓/)).toBeInTheDocument()
    expect(screen.queryByRole('table')).toBeNull()
  })

  // A concentration nobody chose is the reason to compute a mix rather than
  // just list it, so it leads rather than sitting under the table.
  it('leads with the concentration it found', async () => {
    vi.mocked(fetchIndustryMix).mockResolvedValue(mixed)
    renderCard()

    expect(await screen.findByText(/单一行业占比 38.7%：白酒Ⅱ/)).toBeInTheDocument()
    expect(screen.getByText(/超过 25% 阈值/)).toBeInTheDocument()
  })

  it('offers a retry when the classification could not be fetched', async () => {
    vi.mocked(fetchIndustryMix).mockRejectedValue(new Error('boom'))
    renderCard()

    expect(await screen.findByRole('button', { name: /重试/ })).toBeInTheDocument()
  })
})

describe('IndustryMixCard 全账号', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // Without a portfolio it asks the account-wide route. Summing the per-book
  // mixes on the client would count a fund held twice, twice.
  it('asks for the whole account when given no portfolio', async () => {
    vi.mocked(fetchAccountIndustryMix).mockResolvedValue(mixed)
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <MemoryRouter>
          <IndustryMixCard />
        </MemoryRouter>
      </QueryClientProvider>,
    )

    expect(await screen.findByText(/行业分布（全部组合）/)).toBeInTheDocument()
    expect(fetchAccountIndustryMix).toHaveBeenCalled()
    expect(fetchIndustryMix).not.toHaveBeenCalled()
  })
})

describe('IndustryMixCard 代码可点', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // "白酒 47%" invites exactly one follow-up question — which holdings — and the
  // codes that answer it already have a page each.
  it('links the contributing codes to their asset pages', async () => {
    vi.mocked(fetchIndustryMix).mockResolvedValue(mixed)
    renderCard()

    const link = await screen.findByRole('link', { name: '600519' })
    expect(link).toHaveAttribute('href', '/assets/600519')
  })

  // Including the ones that could not be classified: those are the codes a user
  // is most likely to want to look at.
  it('links the uncategorised codes too', async () => {
    vi.mocked(fetchIndustryMix).mockResolvedValue(mixed)
    renderCard()

    expect(await screen.findByRole('link', { name: /沪深300ETF/ })).toHaveAttribute('href', '/assets/510300')
  })

  describe('在手机上', () => {
    // Four columns at minWidth={480} put 金额 and 主要来自 off a 390px screen,
    // and the bar — the thing that makes a share legible — was squeezed into a
    // third of the row.
    it('换成列表行，占比条拉到整行宽', async () => {
      vi.mocked(fetchIndustryMix).mockResolvedValue(mixed)
      await withMobileViewport(async () => {
        const { container } = renderCard()
        const label = await screen.findByText('白酒Ⅱ')
        expect(screen.queryByRole('table')).toBeNull()
        const row = label.closest('div.px-4')!
        expect(row).toHaveTextContent('38.7%')
        expect(row).toHaveTextContent('¥5,800')
        // The bar is a full-width track with a proportional fill.
        expect(container.querySelector('[style*="width: 38.67%"]')).not.toBeNull()
      })
    })

    // 「白酒 47%」 invites exactly one follow-up — which holdings — so each code
    // stays its own link, which is why the row itself is not one.
    it('「主要来自」的每个代码都还是链接', async () => {
      vi.mocked(fetchIndustryMix).mockResolvedValue(mixed)
      await withMobileViewport(async () => {
        renderCard()
        expect(await screen.findByRole('link', { name: '600519' })).toHaveAttribute('href', '/assets/600519')
        expect(screen.getByRole('link', { name: '000858' })).toHaveAttribute('href', '/assets/000858')
      })
    })

    // For most books this is the biggest row, so it is a row and not a footnote.
    it('「无法归类」仍然和其他行同一个分母、同一张列表', async () => {
      vi.mocked(fetchIndustryMix).mockResolvedValue(mixed)
      await withMobileViewport(async () => {
        renderCard()
        const row = (await screen.findByText('无法归类')).closest('div.flex')!
        // 8,000 of 15,000.
        expect(row).toHaveTextContent('53.3%')
        expect(row).toHaveTextContent('¥8,000')
      })
    })
  })
})
