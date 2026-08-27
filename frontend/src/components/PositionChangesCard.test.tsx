import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { PositionChangesCard } from './PositionChangesCard'
import { withMobileViewport } from '@/test/viewport'
import { getPositionChanges, type PositionChanges } from '@/lib/portfolio-api'

vi.mock('@/lib/portfolio-api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/portfolio-api')>()),
  getPositionChanges: vi.fn(),
}))

function changes(partial: Partial<PositionChanges> = {}): PositionChanges {
  return {
    from_date: '2026-07-01', to_date: '2026-08-01',
    changes: [], unchanged: 0, unattributed: 0, snapshot_count: 2, ...partial,
  }
}

function renderCard(data: PositionChanges) {
  vi.mocked(getPositionChanges).mockResolvedValue(data)
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter><PositionChangesCard portfolioId="p1" /></MemoryRouter>
    </QueryClientProvider>,
  )
}

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('PositionChangesCard', () => {
  it('列出加减仓与新增清空', async () => {
    renderCard(changes({
      unchanged: 4,
      changes: [
        { code: '110022', name: '易方达消费', kind: 'reduced', before_amount: 10000, after_amount: 6000, shares_delta: -2000, attributed: true },
        { code: '159915', kind: 'added', before_amount: 0, after_amount: 3000, attributed: true },
      ],
    }))

    expect(await screen.findByText('易方达消费')).toBeInTheDocument()
    expect(screen.getByText('减仓')).toBeInTheDocument()
    expect(screen.getByText('新增')).toBeInTheDocument()
    expect(screen.getByText('-2000')).toBeInTheDocument()
  })

  // The whole point of the feature: an amount-based holding's value moves with the
  // market daily, so an amount increase with no share count behind it is not a
  // trade and must not be labelled one.
  it('取不到价格时不说「加仓」，只说金额变多', async () => {
    renderCard(changes({
      unattributed: 1,
      changes: [{ code: '005827', kind: 'increased', before_amount: 4000, after_amount: 6000, attributed: false }],
    }))

    expect(await screen.findByText('金额变多')).toBeInTheDocument()
    expect(screen.queryByText('加仓')).toBeNull()
    expect(screen.getByText(/1 行当时取不到价格/)).toBeInTheDocument()
  })

  // Three changes out of four positions is a rearranged book; three out of forty
  // is a nudge. The denominator has to be on screen.
  it('给出没有变动的持仓数作为分母', async () => {
    renderCard(changes({
      unchanged: 12,
      changes: [{ code: '110022', kind: 'increased', before_amount: 1000, after_amount: 2000, shares_delta: 500, attributed: true }],
    }))

    expect(await screen.findByText(/另有 12 个持仓没有变动/)).toBeInTheDocument()
  })

  // "Nothing moved" and "not enough history" are the same empty list and opposite
  // meanings, so the server's note wins over the generic empty state.
  it('快照不足时显示服务端给的原因，而不是「没有变动」', async () => {
    renderCard(changes({ note: '这段时间内只有不到两天的市值记录，无法比较。', snapshot_count: 1 }))

    expect(await screen.findByText(/只有不到两天的市值记录/)).toBeInTheDocument()
    expect(screen.queryByText(/都没有动过/)).toBeNull()
  })

  it('真的没有变动时说明比较了哪两天', async () => {
    renderCard(changes({ unchanged: 5 }))

    expect(await screen.findByText(/2026-07-01 到 2026-08-01 之间，5 个持仓都没有动过/)).toBeInTheDocument()
  })

  it('切换区间会重新取数', async () => {
    renderCard(changes())
    await waitFor(() => expect(getPositionChanges).toHaveBeenCalledWith('p1', '30d'))

    fireEvent.click(screen.getByRole('button', { name: '近 7 天' }))
    await waitFor(() => expect(getPositionChanges).toHaveBeenCalledWith('p1', '7d'))
  })

  describe('在手机上', () => {
    // The desktop prints `before → after` in one cell — two money figures side by
    // side, and the widest thing on the row. On a phone the new amount is the
    // value and the old one is context under it.
    it('换成列表行，新金额在前，原金额在后', async () => {
      await withMobileViewport(async () => {
        renderCard(changes({
          changes: [{
            code: '110022', name: '易方达消费', kind: 'increased',
            before_amount: 6000, after_amount: 9000, shares_delta: 500, attributed: true,
          }],
          unchanged: 2,
        }))
        const row = await screen.findByRole('link', { name: /易方达消费/ })
        expect(screen.queryByRole('table')).toBeNull()
        expect(row).toHaveAttribute('href', '/assets/110022')
        expect(row).toHaveTextContent('加仓 · 份额 +500')
        expect(row).toHaveTextContent('¥9,000')
        expect(row).toHaveTextContent('原 ¥6,000')
      })
    })

    // The desktop hid this in a title attribute, and 「份额 —」 on its own reads
    // as zero shares rather than as an unknown.
    it('取不到价格时写出理由，而不是留一个破折号', async () => {
      await withMobileViewport(async () => {
        renderCard(changes({
          changes: [{
            code: '005827', kind: 'increased',
            before_amount: 1000, after_amount: 1200, attributed: false,
          }],
          unattributed: 1,
        }))
        const row = await screen.findByRole('link', { name: /005827/ })
        // And an unattributed move is not called 加仓.
        expect(row).toHaveTextContent('金额变多 · 当时没有价格，无法从份额判断')
      })
    })
  })
})
