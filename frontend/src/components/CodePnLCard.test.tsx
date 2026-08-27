import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { CodePnLCard } from './CodePnLCard'
import { withMobileViewport } from '@/test/viewport'
import { listRealizedByCode, type CodeRealized } from '@/lib/trade-api'

vi.mock('@/lib/trade-api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/trade-api')>()),
  listRealizedByCode: vi.fn(),
}))

function row(code: string, realized: number, extra: Partial<CodeRealized> = {}): CodeRealized {
  return {
    code, realized_pnl: realized, buy_amount: 1000, sell_amount: 500,
    dividend_amount: 0, trade_count: 2, book_count: 1, ...extra,
  }
}

function renderCard(rows: CodeRealized[]) {
  vi.mocked(listRealizedByCode).mockResolvedValue(rows)
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter><CodePnLCard /></MemoryRouter>
    </QueryClientProvider>,
  )
}

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('CodePnLCard', () => {
  // "Which fund actually made me money" was answerable one book at a time inside
  // a tab, and never for a code held in several books.
  it('按落袋盈亏排出每个标的', async () => {
    renderCard([row('005827', 1500, { name: '易方达蓝筹' }), row('110022', -600)])

    expect(await screen.findByText('易方达蓝筹')).toBeInTheDocument()
    expect(screen.getByText('+1,500')).toBeInTheDocument()
    expect(screen.getByText('-600')).toBeInTheDocument()
  })

  // The same code in three books is a different fact from one position, and the
  // total only covers the books whose cost could be amortized.
  it('标出跨几本账，以及总数没覆盖几本账', async () => {
    renderCard([row('005827', 100, { book_count: 3, unamortized_books: 1 })])

    expect(await screen.findByText('3 本账')).toBeInTheDocument()
    expect(screen.getByText(/不含 1 本账/)).toBeInTheDocument()
  })

  // The middle of a fifty-row ranking is the part nobody reads, and a card that
  // pushes the dashboard off screen gets collapsed and never reopened.
  it('长列表只显示两端，并说明省略了多少', async () => {
    const rows = Array.from({ length: 14 }, (_, i) => row(`00${i}`, 100 - i))
    renderCard(rows)

    expect(await screen.findByText(/省略中间 4 个标的/)).toBeInTheDocument()
    expect(screen.getByText('000')).toBeInTheDocument()
    expect(screen.getByText('0013')).toBeInTheDocument()
    // A row from the omitted middle is genuinely absent.
    expect(screen.queryByText('0007')).toBeNull()
  })

  // No ledger is not "you banked 0 on everything".
  it('没有流水时说去哪里录，而不是显示空表', async () => {
    renderCard([])

    expect(await screen.findByText(/还没有交易流水/)).toBeInTheDocument()
  })

  it('取数失败时给可重试的错误态', async () => {
    vi.mocked(listRealizedByCode).mockRejectedValue(new Error('boom'))
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter><CodePnLCard /></MemoryRouter>
      </QueryClientProvider>,
    )

    await waitFor(() => expect(screen.getByText('未能取到各标的的已实现盈亏')).toBeInTheDocument())
  })

  describe('在手机上', () => {
    // Five columns at minWidth={480}: 已实现, the figure the ranking is sorted
    // on, was off a 390px screen.
    it('换成列表行，已实现在右边，买卖和笔数在名字下面', async () => {
      await withMobileViewport(async () => {
        renderCard([row('110022', 1200, { name: '易方达消费', trade_count: 4, book_count: 2 })])
        const link = await screen.findByRole('link', { name: /易方达消费/ })
        expect(screen.queryByRole('table')).toBeNull()
        expect(link).toHaveAttribute('href', '/assets/110022')
        expect(link).toHaveTextContent('+1,200')
        expect(link).toHaveTextContent('买 ¥1,000 / 卖 ¥500 · 4 笔 · 2 本账')
      })
    })

    // The desktop leaves this in a title attribute, and it is the difference
    // between a number that covers this code and one that covers part of it.
    it('把「不含 N 本账」写出来，而不是留成 tooltip', async () => {
      await withMobileViewport(async () => {
        renderCard([row('110022', 1200, { name: '易方达消费', unamortized_books: 1 })])
        expect(await screen.findByText('不含 1 本账')).toBeInTheDocument()
      })
    })

    // The middle of a fifty-row ranking is the part nobody reads, and a card
    // that pushes the rest of the dashboard off screen gets collapsed forever.
    it('长榜单照样只给首尾五行，并说省了多少', async () => {
      await withMobileViewport(async () => {
        renderCard(Array.from({ length: 14 }, (_, i) => row(`c${i}`, 100 - i)))
        expect(await screen.findByText('省略中间 4 个标的')).toBeInTheDocument()
        expect(screen.getAllByRole('link')).toHaveLength(10)
      })
    })
  })
})
