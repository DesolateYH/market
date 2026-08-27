import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { TradesTab } from './TradesTab'
import { applyCostBasis, createTrade, deleteTrade, listTrades, updateTrade } from '@/lib/trade-api'
import type { TradeLedger } from '@/lib/trade-api'
import { acceptConfirm, confirmText, rejectConfirm } from '@/test/confirm'
import { resolveSecurityName } from '@/lib/security-name-api'
import { getPortfolio } from '@/lib/portfolio-api'
import { withMobileViewport } from '@/test/viewport'

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }))
vi.mock('@/lib/security-name-api', () => ({ resolveSecurityName: vi.fn() }))
vi.mock('@/lib/portfolio-api', () => ({ getPortfolio: vi.fn() }))

vi.mock('@/lib/trade-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/trade-api')>('@/lib/trade-api')
  return {
    ...actual,
    listTrades: vi.fn(),
    createTrade: vi.fn().mockResolvedValue({ id: 't9' }),
    deleteTrade: vi.fn().mockResolvedValue(undefined),
    applyCostBasis: vi.fn().mockResolvedValue({ applied: 1 }),
    updateTrade: vi.fn().mockResolvedValue(undefined),
  }
})

const emptyLedger: TradeLedger = { trades: [], basis: { by_code: [], net_invested: 0, realized_pnl: 0, fee_total: 0 } }

const ledger: TradeLedger = {
  trades: [
    {
      id: 't2', portfolio_id: 'p1', code: '005827', name: '易方达蓝筹', side: 'sell',
      trade_date: '2026-07-20', amount: 1800, shares: 1000, fee: 0.5, note: '减仓',
      created_at: '2026-07-20T02:00:00Z',
    },
    {
      id: 't1', portfolio_id: 'p1', code: '005827', name: '易方达蓝筹', side: 'buy',
      trade_date: '2026-01-05', amount: 1000, created_at: '2026-01-05T02:00:00Z',
    },
  ],
  basis: {
    by_code: [{
      code: '005827', name: '易方达蓝筹', buy_amount: 1000, sell_amount: 1800,
      dividend_amount: 0, fee_amount: 0.5, remaining_cost: 500, remaining_shares: 1000,
      realized_pnl: 299.5, closed: false, trade_count: 2,
    }],
    net_invested: -799.5,
    fee_total: 2.5,
    realized_pnl: 299.5,
  },
}

function renderTab() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <TradesTab portfolioId="p1" />
    </QueryClientProvider>,
  )
}

describe('TradesTab', () => {
  afterEach(() => {
    cleanup()
    vi.mocked(listTrades).mockReset()
    // mockClear, not mockReset: the recorded calls have to go (a later
    // not.toHaveBeenCalled() would otherwise see the previous test's submit) but
    // the resolved values set up at mock definition must survive.
    vi.mocked(createTrade).mockClear()
    vi.mocked(deleteTrade).mockClear()
    vi.mocked(applyCostBasis).mockClear()
    vi.mocked(updateTrade).mockClear()
    vi.mocked(getPortfolio).mockReset()
    vi.mocked(getPortfolio).mockResolvedValue({
      id: 'p1', name: '组合', holdings: [{ code: '005827', amount: 1000 }],
    } as never)
  })

  it('renders the ledger, the per-code roll-up and the totals', async () => {
    vi.mocked(listTrades).mockResolvedValue(ledger)
    renderTab()
    expect(await screen.findByText('流水（2）')).toBeTruthy()
    expect(screen.getByText('按标的（1）')).toBeTruthy()
    // 净投入 is negative here (more was taken out than put in), and it must render
    // as such rather than as an absolute value.
    expect(screen.getByText('¥-799.50')).toBeTruthy()
    // The same figure appears in the summary card and in the per-code row.
    expect(screen.getAllByText('+299.50').length).toBe(2)
  })

  it('shows a dash for a trade with no share count, not a zero', async () => {
    vi.mocked(listTrades).mockResolvedValue(ledger)
    renderTab()
    await screen.findByText('流水（2）')
    const cells = screen.getAllByRole('cell').map((c) => c.textContent)
    // The buy row recorded no shares; a 0 there would read as a real share count.
    expect(cells).toContain('—')
    expect(cells).not.toContain('0.00')
  })

  // The reason a cost could not be derived has to be visible in place of the
  // number. Three dashes would read as "zero cost, no shares, no gain".
  it('prints the reason instead of numbers when the basis is unknown', async () => {
    vi.mocked(listTrades).mockResolvedValue({
      trades: ledger.trades,
      basis: {
        by_code: [{
          code: '005827', buy_amount: 1000, sell_amount: 600, dividend_amount: 0,
          fee_amount: 0, closed: false, trade_count: 2,
          unknown: '有卖出记录但缺少份额，无法摊销成本',
        }],
        net_invested: 400,
        realized_pnl: 0,
        fee_total: 0,
        skipped_codes: ['005827'],
      },
    })
    renderTab()
    expect(await screen.findByText('有卖出记录但缺少份额，无法摊销成本')).toBeTruthy()
    // And the portfolio total must name what it left out.
    expect(screen.getByText('不含 1 个无法摊销成本的标的（005827）')).toBeTruthy()
  })

  // The account-wide 已实现 on the portfolio list reads the same ledger under
  // ['trades','realized']. Invalidating only this book's key left that list
  // showing the total from before the trade for the next 30 seconds.
  it('invalidates every ledger-derived query, not only this book', async () => {
    vi.mocked(listTrades).mockResolvedValue(emptyLedger)
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const spy = vi.spyOn(qc, 'invalidateQueries')
    render(
      <QueryClientProvider client={qc}>
        <TradesTab portfolioId="p1" />
      </QueryClientProvider>,
    )
    await screen.findByLabelText('代码')
    fireEvent.change(screen.getByLabelText('代码'), { target: { value: '005827' } })
    fireEvent.change(screen.getByLabelText('成交金额'), { target: { value: '1000' } })
    fireEvent.click(screen.getByRole('button', { name: '记一笔' }))

    await waitFor(() => expect(createTrade).toHaveBeenCalled())
    await waitFor(() =>
      expect(spy.mock.calls.some(([arg]) => JSON.stringify(arg?.queryKey) === '["trades"]')).toBe(true),
    )
  })

  it('sends an empty share box as null so the backend keeps it unrecorded', async () => {
    vi.mocked(listTrades).mockResolvedValue(emptyLedger)
    renderTab()
    await screen.findByLabelText('代码')
    fireEvent.change(screen.getByLabelText('代码'), { target: { value: '005827' } })
    fireEvent.change(screen.getByLabelText('成交金额'), { target: { value: '1000' } })
    fireEvent.click(screen.getByRole('button', { name: '记一笔' }))
    await waitFor(() => expect(createTrade).toHaveBeenCalled())
    expect(vi.mocked(createTrade).mock.calls[0][1]).toMatchObject({
      code: '005827', side: 'buy', amount: 1000, shares: null, fee: 0,
    })
  })

  // 服务端用 409 拦住账里已有的同一笔，客户端把它变成一个问题——同一天同一金额买
  // 两笔是合法的，所以答案是用户的，不是客户端的。
  it('asks before recording a row the ledger already has, then re-sends with the override', async () => {
    vi.mocked(listTrades).mockResolvedValue(emptyLedger)
    const conflict = Object.assign(new Error('conflict'), {
      isAxiosError: true,
      response: { status: 409, data: { message: '这本账里已经有一笔一模一样的流水' } },
    })
    vi.mocked(createTrade).mockRejectedValueOnce(conflict).mockResolvedValueOnce({ id: 't9' })
    renderTab()
    await screen.findByLabelText('代码')
    fireEvent.change(screen.getByLabelText('代码'), { target: { value: '005827' } })
    fireEvent.change(screen.getByLabelText('成交金额'), { target: { value: '1000' } })
    fireEvent.click(screen.getByRole('button', { name: '记一笔' }))

    expect(await screen.findByText('这本账里已经有一笔一模一样的流水')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: '还是要记' }))

    await waitFor(() => expect(createTrade).toHaveBeenCalledTimes(2))
    expect(vi.mocked(createTrade).mock.calls[0][1].allow_duplicate).toBeUndefined()
    expect(vi.mocked(createTrade).mock.calls[1][1].allow_duplicate).toBe(true)
  })

  // 用户说不记，就什么都不该写，也不该把那句 409 当成一个错误挂在表单上。
  it('writes nothing when the duplicate question is declined', async () => {
    vi.mocked(listTrades).mockResolvedValue(emptyLedger)
    const conflict = Object.assign(new Error('conflict'), {
      isAxiosError: true,
      response: { status: 409, data: { message: '这本账里已经有一笔一模一样的流水' } },
    })
    vi.mocked(createTrade).mockRejectedValueOnce(conflict)
    renderTab()
    await screen.findByLabelText('代码')
    fireEvent.change(screen.getByLabelText('代码'), { target: { value: '005827' } })
    fireEvent.change(screen.getByLabelText('成交金额'), { target: { value: '1000' } })
    fireEvent.click(screen.getByRole('button', { name: '记一笔' }))

    const dialog = await screen.findByText('这本账里已经有一笔一模一样的流水')
    expect(dialog).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: '取消' }))

    await waitFor(() => expect(screen.queryByRole('button', { name: '还是要记' })).toBeNull())
    expect(createTrade).toHaveBeenCalledTimes(1)
  })

  it('refuses to submit an amount of zero, in place rather than via the server', async () => {
    vi.mocked(listTrades).mockResolvedValue(emptyLedger)
    renderTab()
    await screen.findByLabelText('代码')
    fireEvent.change(screen.getByLabelText('代码'), { target: { value: '005827' } })
    fireEvent.change(screen.getByLabelText('成交金额'), { target: { value: '0' } })
    fireEvent.click(screen.getByRole('button', { name: '记一笔' }))
    expect(await screen.findByText('金额必须大于 0（买还是卖由类型决定）')).toBeTruthy()
    expect(createTrade).not.toHaveBeenCalled()
  })

  // A dividend is cash landing in the account; there is nothing to divide into
  // shares, and offering the box invites a number that would be silently rejected.
  it('hides the share box for a dividend', async () => {
    vi.mocked(listTrades).mockResolvedValue(emptyLedger)
    renderTab()
    await screen.findByLabelText('代码')
    expect(screen.getByLabelText('份额（选填）')).toBeTruthy()
    fireEvent.change(screen.getByLabelText('类型'), { target: { value: 'dividend' } })
    expect(screen.queryByLabelText('份额（选填）')).toBeNull()
    expect(screen.getByLabelText('到账金额')).toBeTruthy()
  })

  it('deletes a row after confirmation and says the totals will be recomputed', async () => {
    vi.mocked(listTrades).mockResolvedValue(ledger)
    renderTab()
    await screen.findByText('流水（2）')
    fireEvent.click(screen.getByRole('button', { name: '删除 2026-07-20 卖出 005827' }))
    await screen.findByRole('dialog')
    expect(confirmText()).toContain('重算')
    acceptConfirm()
    await waitFor(() => expect(deleteTrade).toHaveBeenCalledWith('t2'))
  })

  // The button overwrites hand-entered data, so the confirmation has to say that
  // rather than asking a vague "确认？".
  it('spells out what the cost write-back overwrites before doing it', async () => {
    vi.mocked(listTrades).mockResolvedValue(ledger)
    renderTab()
    await screen.findByText('流水（2）')
    fireEvent.click(screen.getByRole('button', { name: '回填到持仓成本' }))
    await screen.findByRole('dialog')
    const prompt = confirmText()
    expect(prompt).toContain('覆盖')
    expect(prompt).toContain('不可撤销')
    acceptConfirm()
    await waitFor(() => expect(applyCostBasis).toHaveBeenCalledWith('p1'))
  })

  it('does nothing if the write-back is not confirmed', async () => {
    vi.mocked(listTrades).mockResolvedValue(ledger)
    renderTab()
    await screen.findByText('流水（2）')
    fireEvent.click(screen.getByRole('button', { name: '回填到持仓成本' }))
    await screen.findByRole('dialog')
    rejectConfirm()
    expect(applyCostBasis).not.toHaveBeenCalled()
  })

  it('explains what the ledger buys you when it is empty', async () => {
    vi.mocked(listTrades).mockResolvedValue(emptyLedger)
    renderTab()
    expect(await screen.findByText('还没有流水')).toBeTruthy()
  })

  // Correcting a row by deleting and re-entering it is not equivalent: the new
  // row lands at the end of the insertion order, and that order is the tie-break
  // for amortizing a same-day sale against the buy that funded it.
  it('edits a row in place rather than making it a delete-and-retype', async () => {
    vi.mocked(listTrades).mockResolvedValue(ledger)
    renderTab()
    await screen.findByText('流水（2）')

    fireEvent.click(screen.getByRole('button', { name: '编辑 2026-07-20 卖出 005827' }))
    expect(screen.getByText('编辑流水')).toBeTruthy()
    expect((screen.getByLabelText('成交金额') as HTMLInputElement).value).toBe('1800')
    expect((screen.getByLabelText('份额（选填）') as HTMLInputElement).value).toBe('1000')
    expect((screen.getByLabelText('备注（选填）') as HTMLInputElement).value).toBe('减仓')

    fireEvent.change(screen.getByLabelText('成交金额'), { target: { value: '1750' } })
    fireEvent.click(screen.getByRole('button', { name: '保存修改' }))

    await waitFor(() => expect(updateTrade).toHaveBeenCalled())
    expect(vi.mocked(updateTrade).mock.calls[0][0]).toBe('t2')
    expect(vi.mocked(updateTrade).mock.calls[0][1]).toMatchObject({ amount: 1750, side: 'sell', code: '005827' })
    expect(createTrade).not.toHaveBeenCalled()
  })

  // A share count cleared during an edit has to reach the server as null. Sent as
  // 0 it becomes a real share count; omitted, the stored one survives the edit.
  it('sends a cleared share count as null, not as 0 or nothing', async () => {
    vi.mocked(listTrades).mockResolvedValue(ledger)
    renderTab()
    await screen.findByText('流水（2）')

    fireEvent.click(screen.getByRole('button', { name: '编辑 2026-07-20 卖出 005827' }))
    fireEvent.change(screen.getByLabelText('份额（选填）'), { target: { value: '' } })
    fireEvent.click(screen.getByRole('button', { name: '保存修改' }))

    await waitFor(() => expect(updateTrade).toHaveBeenCalled())
    expect(vi.mocked(updateTrade).mock.calls[0][1].shares).toBeNull()
  })

  it('leaves the row alone when the edit is cancelled', async () => {
    vi.mocked(listTrades).mockResolvedValue(ledger)
    renderTab()
    await screen.findByText('流水（2）')

    fireEvent.click(screen.getByRole('button', { name: '编辑 2026-01-05 买入 005827' }))
    fireEvent.change(screen.getByLabelText('成交金额'), { target: { value: '999' } })
    fireEvent.click(screen.getByRole('button', { name: '取消编辑' }))

    expect(updateTrade).not.toHaveBeenCalled()
    expect(screen.getByRole('button', { name: '记一笔' })).toBeTruthy()
    expect(screen.queryByRole('button', { name: '保存修改' })).toBeNull()
    expect((screen.getByLabelText('成交金额') as HTMLInputElement).value).toBe('')
  })

  // The cap is 5000 rows a portfolio and the table used to render every one of
  // them, so every keystroke in the form above re-rendered the lot.
  it('renders the first page of a long ledger and loads more on demand', async () => {
    const many = Array.from({ length: 120 }, (_, i) => ({
      id: `t${i}`, portfolio_id: 'p1', code: '005827', name: '易方达蓝筹', side: 'buy' as const,
      trade_date: '2026-07-01', amount: 100 + i, created_at: '2026-07-01T02:00:00Z',
    }))
    vi.mocked(listTrades).mockResolvedValue({ ...ledger, trades: many })
    renderTab()
    await screen.findByText('流水（120）')

    expect(screen.getAllByRole('button', { name: /^编辑 / })).toHaveLength(50)
    fireEvent.click(screen.getByRole('button', { name: /加载更多（还有 70 条）/ }))
    expect(screen.getAllByRole('button', { name: /^编辑 / })).toHaveLength(100)
  })

  // Filtering must not move the totals: a 已实现盈亏 that changed when you picked
  // a code would be a different number wearing the same label.
  it('filters the listing without touching the derived totals', async () => {
    vi.mocked(listTrades).mockResolvedValue(ledger)
    renderTab()
    await screen.findByText('流水（2）')

    fireEvent.change(screen.getByLabelText('按类型筛选'), { target: { value: 'sell' } })
    expect(screen.getByText('流水（1 / 2）')).toBeTruthy()
    expect(screen.getAllByRole('button', { name: /^编辑 / })).toHaveLength(1)
    // 已实现盈亏 is still over the whole ledger, in both places it appears: the
    // headline card and the per-code roll-up. Filtering the basis would drop one.
    expect(screen.getAllByText('+299.50')).toHaveLength(2)
    expect(screen.getByText('按标的（1）')).toBeTruthy()
  })

  it('says the totals are unfiltered when a filter matches nothing', async () => {
    vi.mocked(listTrades).mockResolvedValue(ledger)
    renderTab()
    await screen.findByText('流水（2）')

    fireEvent.change(screen.getByLabelText('按类型筛选'), { target: { value: 'dividend' } })
    expect(screen.getByText(/上面的合计仍是全部流水的结果/)).toBeTruthy()
  })


  // A row saved without a name shows a bare 005827 in every table it lands in,
  // and the per-code roll-up loses its only human-readable label.
  it('fills the name from the code, but never over one the user typed', async () => {
    vi.useFakeTimers()
    vi.mocked(listTrades).mockResolvedValue(emptyLedger)
    vi.mocked(resolveSecurityName).mockResolvedValue('易方达蓝筹')
    renderTab()
    await vi.waitFor(() => screen.getByLabelText('代码'))

    fireEvent.change(screen.getByLabelText('代码'), { target: { value: '005827' } })
    await vi.advanceTimersByTimeAsync(600)
    await vi.waitFor(() =>
      expect((screen.getByLabelText(/名称/) as HTMLInputElement).value).toBe('易方达蓝筹'),
    )

    // A name already in the box is the user's, and a resolver that overwrote it
    // would fight whoever is typing.
    fireEvent.change(screen.getByLabelText(/名称/), { target: { value: '我的叫法' } })
    fireEvent.change(screen.getByLabelText('代码'), { target: { value: '110022' } })
    vi.mocked(resolveSecurityName).mockResolvedValue('易方达增强回报')
    await vi.advanceTimersByTimeAsync(600)
    expect((screen.getByLabelText(/名称/) as HTMLInputElement).value).toBe('我的叫法')
    vi.useRealTimers()
  })

  // Forgetting to record a trade is silent otherwise: every derived number stays
  // internally consistent and simply describes a book you no longer have.
  it('flags a ledger position the portfolio does not hold', async () => {
    vi.mocked(getPortfolio).mockResolvedValue({
      id: 'p1', name: '组合', holdings: [{ code: '110022', amount: 500 }],
    } as never)
    vi.mocked(listTrades).mockResolvedValue(ledger)
    renderTab()
    await screen.findByText('流水（2）')

    expect(await screen.findByText('流水和持仓对不上')).toBeTruthy()
    expect(screen.getByText(/流水显示还持有 005827/)).toBeTruthy()
    expect(screen.getByText(/110022 有持仓但没有任何流水/)).toBeTruthy()
  })

  // A sold-out position legitimately has trades and no holding; calling that a
  // discrepancy would leave the warning permanently lit for anyone who sells.
  it('does not flag a position the ledger reports as closed', async () => {
    vi.mocked(getPortfolio).mockResolvedValue({ id: 'p1', name: '组合', holdings: [] } as never)
    vi.mocked(listTrades).mockResolvedValue({
      ...ledger,
      basis: { ...ledger.basis, by_code: [{ ...ledger.basis.by_code[0], closed: true }] },
    })
    renderTab()
    await screen.findByText('流水（2）')
    expect(screen.queryByText('流水和持仓对不上')).toBeNull()
  })

  it('stays quiet when the two agree', async () => {
    vi.mocked(listTrades).mockResolvedValue(ledger)
    renderTab()
    await screen.findByText('流水（2）')
    expect(screen.queryByText('流水和持仓对不上')).toBeNull()
  })
})

describe('TradesTab 按年份', () => {
  afterEach(() => {
    cleanup()
    vi.mocked(listTrades).mockReset()
    vi.mocked(getPortfolio).mockReset()
    vi.mocked(getPortfolio).mockResolvedValue({ id: 'p1', name: '组合', holdings: [] } as never)
  })

  // "今年到底赚没赚" is not answerable from one lifetime total, and it is the
  // question people actually ask of a ledger.
  it('breaks the banked total down by year, newest first', async () => {
    vi.mocked(listTrades).mockResolvedValue({
      ...ledger,
      basis: {
        ...ledger.basis,
        by_year: [
          { year: '2026', realized_pnl: 299.5, realizing_count: 1 },
          { year: '2025', realized_pnl: -120, realizing_count: 2 },
        ],
      },
    })
    renderTab()

    const heading = await screen.findByText(/按年份/)
    expect(heading).toBeInTheDocument()
    const rows = screen.getAllByRole('row')
    const years = rows.map((row) => row.textContent ?? '')
    const first = years.findIndex((text) => text.includes('2026'))
    const second = years.findIndex((text) => text.includes('2025'))
    expect(first).toBeGreaterThan(-1)
    expect(second).toBeGreaterThan(first)
  })

  // A year whose figure leaves a code out has to say so, exactly as the total does.
  it('names the codes a year could not amortize', async () => {
    vi.mocked(listTrades).mockResolvedValue({
      ...ledger,
      basis: {
        ...ledger.basis,
        by_year: [{ year: '2026', realized_pnl: 100, realizing_count: 1, skipped_codes: ['005827'] }],
      },
    })
    renderTab()

    expect(await screen.findByText(/不含 005827/)).toBeInTheDocument()
  })

  // Nothing sold yet means no year section at all, rather than an empty table.
  it('shows no year section before anything has been sold', async () => {
    vi.mocked(listTrades).mockResolvedValue(ledger)
    renderTab()

    await waitFor(() => expect(listTrades).toHaveBeenCalled())
    expect(screen.queryByText(/按年份/)).toBeNull()
  })
})

describe('TradesTab 年份筛选', () => {
  afterEach(() => {
    cleanup()
    vi.mocked(listTrades).mockReset()
    vi.clearAllMocks()
  })

  // The banked P&L is already broken down by year, so "show me 2025" is the
  // obvious next question and a multi-year ledger had no way to ask it.
  it('可以只看某一年的流水', async () => {
    vi.mocked(getPortfolio).mockResolvedValue({ id: 'p1', holdings: [] } as never)
    vi.mocked(listTrades).mockResolvedValue({
      trades: [
        { id: 't2', portfolio_id: 'p1', code: '005827', side: 'sell', trade_date: '2026-02-01', amount: 1200, created_at: '' },
        { id: 't1', portfolio_id: 'p1', code: '005827', side: 'buy', trade_date: '2025-03-01', amount: 1000, created_at: '' },
      ],
      basis: { by_code: [], net_invested: 0, realized_pnl: 0, fee_total: 0 },
    })
    renderTab()

    const picker = await screen.findByLabelText('按年份筛选')
    fireEvent.change(picker, { target: { value: '2025' } })

    expect(screen.getByText('2025-03-01')).toBeInTheDocument()
    expect(screen.queryByText('2026-02-01')).toBeNull()
    // The header counts what is shown against the whole ledger.
    expect(screen.getByText(/流水（1 \/ 2）/)).toBeInTheDocument()
  })

  // A single-year ledger would get a picker with one option, crowding out the two
  // filters that can actually narrow anything.
  it('只有一年时不显示年份选择器', async () => {
    vi.mocked(getPortfolio).mockResolvedValue({ id: 'p1', holdings: [] } as never)
    vi.mocked(listTrades).mockResolvedValue(ledger)
    renderTab()

    await waitFor(() => expect(screen.getByText('2026-07-20')).toBeInTheDocument())
    expect(screen.queryByLabelText('按年份筛选')).toBeNull()
  })
})

describe('TradesTab 分红的记账口径', () => {
  // The form only renders once the ledger and the book have resolved, so this block
  // needs the same fixtures as the others rather than inheriting them.
  const setUp = () => {
    vi.mocked(listTrades).mockResolvedValue(ledger)
    vi.mocked(getPortfolio).mockResolvedValue({
      id: 'p1', name: '组合', holdings: [{ code: '005827', amount: 1000 }],
    } as never)
  }
  afterEach(() => {
    cleanup()
    vi.mocked(listTrades).mockReset()
    vi.mocked(getPortfolio).mockReset()
  })

  // A dividend adds no shares here, so recording a reinvested one understates the
  // share count — which now flows into 按行情更新金额 as a low amount. The form has to
  // say what to do instead, at the moment the choice is made.
  it('选了分红就说明这是现金分红、红利再投该怎么记', async () => {
    setUp()
    renderTab()
    fireEvent.change(await screen.findByLabelText('类型'), { target: { value: 'dividend' } })

    expect(await screen.findByText(/请改选「买入」/)).toBeInTheDocument()
    expect(screen.getByText(/不增加份额/)).toBeInTheDocument()
  })

  it('买入时不出现这段说明', async () => {
    setUp()
    renderTab()
    await screen.findByLabelText('类型')

    expect(screen.queryByText(/请改选「买入」/)).toBeNull()
  })
})

describe('TradesTab 累计费用', () => {
  const setUp = () => {
    vi.mocked(listTrades).mockResolvedValue(ledger)
    vi.mocked(getPortfolio).mockResolvedValue({
      id: 'p1', name: '组合', holdings: [{ code: '005827', amount: 1000 }],
    } as never)
  }
  afterEach(() => {
    cleanup()
    vi.mocked(listTrades).mockReset()
    vi.mocked(getPortfolio).mockReset()
  })

  // Fees only ever appeared one row at a time, and the total is the answer to "am I
  // trading too much".
  it('给出累计费用，并说明它已经算在上面的数里了', async () => {
    setUp()
    renderTab()

    expect(await screen.findByText(/其中累计费用/)).toBeInTheDocument()
    expect(screen.getByText('¥2.50')).toBeInTheDocument()
    // Without this the number reads as something to subtract again.
    expect(screen.getByText(/已经算进上面的净投入和已实现盈亏里了/)).toBeInTheDocument()
  })

  it('没有费用时不显示这一行', async () => {
    vi.mocked(listTrades).mockResolvedValue({ ...ledger, basis: { ...ledger.basis, fee_total: 0 } })
    vi.mocked(getPortfolio).mockResolvedValue({
      id: 'p1', name: '组合', holdings: [{ code: '005827', amount: 1000 }],
    } as never)
    renderTab()

    await waitFor(() => expect(screen.getByText('净投入')).toBeInTheDocument())
    expect(screen.queryByText(/其中累计费用/)).toBeNull()
  })

  describe('在手机上', () => {
    // 「手机上主要是看，顺手录一笔交易」 is the use case the mobile work was
    // scoped around, and the ledger it reads back was eight columns at
    // minWidth={720}: 金额, 份额 and 费用 — the three an entry exists to record —
    // were all off the right edge of a 390px screen.
    it('把流水换成两行一条，不再是要横滑的宽表', async () => {
      vi.mocked(listTrades).mockResolvedValue(ledger)
      vi.mocked(getPortfolio).mockResolvedValue({ id: 'p1', name: '组合', holdings: [] } as never)
      await withMobileViewport(async () => {
        renderTab()
        await waitFor(() => expect(screen.getByText('净投入')).toBeInTheDocument())
        // 按标的 is still a table; the ledger below it is not.
        expect(screen.queryByRole('button', { name: /编辑 2026-07-20 卖出 005827/ })).not.toBeNull()
        const row = screen.getByRole('button', { name: /编辑 2026-07-20 卖出 005827/ })
        expect(row).toHaveTextContent('¥1,800.00')
        expect(row).toHaveTextContent('1,000.00 份')
        expect(row).toHaveTextContent('费 ¥0.50')
        expect(row).toHaveTextContent('减仓')
      })
    })

    // Tapping the entry is how a phone edits a row, but delete has to stay a
    // separate control: it is the one action here that cannot be undone.
    it('点整条进编辑，删除仍是单独的按钮', async () => {
      vi.mocked(listTrades).mockResolvedValue(ledger)
      vi.mocked(getPortfolio).mockResolvedValue({ id: 'p1', name: '组合', holdings: [] } as never)
      await withMobileViewport(async () => {
        renderTab()
        await waitFor(() => expect(screen.getByText('净投入')).toBeInTheDocument())
        fireEvent.click(screen.getByRole('button', { name: /编辑 2026-07-20 卖出 005827/ }))
        expect(await screen.findByText('编辑流水')).toBeInTheDocument()
        expect(screen.getByLabelText('成交金额')).toHaveValue('1800')

        fireEvent.click(screen.getByRole('button', { name: /删除 2026-07-20 卖出 005827/ }))
        expect(await confirmText()).toContain('成本和已实现盈亏会随之重算')
        await acceptConfirm()
        await waitFor(() => expect(deleteTrade).toHaveBeenCalledWith('t2'))
      })
    })

    // The form is at the top of the tab and the ledger runs below it: on a phone
    // the entry you tapped can be several screens down, and a tap whose only
    // effect is off-screen reads as a tap that did nothing.
    it('点进编辑时把表单滚回视野里', async () => {
      vi.mocked(listTrades).mockResolvedValue(ledger)
      vi.mocked(getPortfolio).mockResolvedValue({ id: 'p1', name: '组合', holdings: [] } as never)
      const scrollIntoView = vi.spyOn(Element.prototype, 'scrollIntoView')
      await withMobileViewport(async () => {
        renderTab()
        await waitFor(() => expect(screen.getByText('净投入')).toBeInTheDocument())
        fireEvent.click(screen.getByRole('button', { name: /编辑 2026-01-05 买入 005827/ }))
        expect(scrollIntoView).toHaveBeenCalled()
      })
    })

    // Seven columns at minWidth={720}: 剩余成本, 剩余份额 and 已实现 were all off
    // the right edge, and 已实现 is the reason the table exists.
    it('把「按标的」换成列表行，已实现在右边', async () => {
      vi.mocked(listTrades).mockResolvedValue(ledger)
      vi.mocked(getPortfolio).mockResolvedValue({ id: 'p1', name: '组合', holdings: [] } as never)
      await withMobileViewport(async () => {
        renderTab()
        await waitFor(() => expect(screen.getByText('净投入')).toBeInTheDocument())
        // Scoped: the fund's name is also on the ledger rows and in the filter,
        // and 「按标的筛选」 is a label carrying the same words as the heading.
        const section = screen.getByRole('heading', { name: /按标的/ }).closest('section')!
        expect(section).toHaveTextContent('005827 · 买 ¥1,000.00 / 卖 ¥1,800.00')
        expect(section).toHaveTextContent('+299.50')
        expect(section).toHaveTextContent('剩 ¥500.00 · 1,000.00 份')
      })
    })

    // A dash in each of the three derived columns would read as "zero cost, zero
    // shares, no gain", which is a different claim from "cannot say".
    it('摊销不出成本的标的给破折号，理由单独一行', async () => {
      vi.mocked(listTrades).mockResolvedValue({
        ...ledger,
        basis: {
          ...ledger.basis,
          by_code: [{
            code: '005827', name: '易方达蓝筹', buy_amount: 1000, sell_amount: 1800,
            dividend_amount: 0, fee_amount: 0, closed: false, trade_count: 2,
            unknown: '卖出时没记份额，成本摊销不出来',
          }],
        },
      })
      vi.mocked(getPortfolio).mockResolvedValue({ id: 'p1', name: '组合', holdings: [] } as never)
      await withMobileViewport(async () => {
        renderTab()
        expect(await screen.findByText('卖出时没记份额，成本摊销不出来')).toBeInTheDocument()
      })
    })

    it('把「按年份」也换成列表行，跳过的标的留在那一年下面', async () => {
      vi.mocked(listTrades).mockResolvedValue({
        ...ledger,
        basis: {
          ...ledger.basis,
          by_year: [{ year: '2026', realized_pnl: 299.5, realizing_count: 1, skipped_codes: ['110022'] }],
        },
      })
      vi.mocked(getPortfolio).mockResolvedValue({ id: 'p1', name: '组合', holdings: [] } as never)
      await withMobileViewport(async () => {
        renderTab()
        const row = (await screen.findByText('2026 年')).closest('div.flex')!
        expect(row).toHaveTextContent('1 笔卖出/分红')
        expect(row).toHaveTextContent('+299.50')
        expect(screen.getByText('不含 110022（无法摊销成本）')).toBeInTheDocument()
      })
    })

    // Nothing in this tab is a table on a phone any more.
    it('这个标签页在手机上不再有表格', async () => {
      vi.mocked(listTrades).mockResolvedValue({
        ...ledger,
        basis: { ...ledger.basis, by_year: [{ year: '2026', realized_pnl: 299.5, realizing_count: 1 }] },
      })
      vi.mocked(getPortfolio).mockResolvedValue({ id: 'p1', name: '组合', holdings: [] } as never)
      await withMobileViewport(async () => {
        renderTab()
        await waitFor(() => expect(screen.getByText('净投入')).toBeInTheDocument())
        expect(screen.queryByRole('table')).toBeNull()
      })
    })

    it('筛选和加载更多都还在', async () => {
      vi.mocked(listTrades).mockResolvedValue(ledger)
      vi.mocked(getPortfolio).mockResolvedValue({ id: 'p1', name: '组合', holdings: [] } as never)
      await withMobileViewport(async () => {
        renderTab()
        await waitFor(() => expect(screen.getByText('净投入')).toBeInTheDocument())
        expect(screen.getByLabelText('按标的筛选')).toBeInTheDocument()
        expect(screen.getByLabelText('按类型筛选')).toBeInTheDocument()
      })
    })
  })
})
