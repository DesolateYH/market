import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { MarkToMarketPanel } from './MarkToMarketPanel'
import type { MarkToMarketView } from '@/lib/trade-api'

vi.mock('sonner', () => ({ toast: Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() }) }))
vi.mock('@/lib/trade-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/trade-api')>('@/lib/trade-api')
  return { ...actual, previewMarkToMarket: vi.fn(), applyMarkToMarket: vi.fn() }
})
import { applyMarkToMarket, previewMarkToMarket } from '@/lib/trade-api'
import { toast } from 'sonner'
import { acceptConfirm } from '@/test/confirm'
import { withMobileViewport } from '@/test/viewport'

const view: MarkToMarketView = {
  suggestions: [{
    code: '110022', name: '易方达消费', current_amount: 10000, shares: 5000,
    basis: { price: 2.2, label: '净值', date: '2026-08-19' },
    amount: 11000, delta: 1000,
  }],
  skipped: [{ code: '005827', name: '易方达蓝筹', reason: '流水里没有这个标的，算不出持有份额' }],
  missing: [],
  as_of_note: '按2026-08-19的净值',
  changed: 1,
  dividend_caveats: 0,
  cost_gaps: 0,
  large_moves: 0,
}

function renderPanel(entry = '/portfolios/p1') {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[entry]}>
        <MarkToMarketPanel portfolioId="p1" />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

async function open() {
  renderPanel()
  fireEvent.click(screen.getByRole('button', { name: /按行情更新金额/ }))
}

describe('MarkToMarketPanel', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // Pricing a book costs upstream requests, and the page does not need it to render.
  it('折叠时不请求行情', () => {
    vi.mocked(previewMarkToMarket).mockResolvedValue(view)
    renderPanel()
    expect(previewMarkToMarket).not.toHaveBeenCalled()
  })

  it('展开后逐行给出现在记的和按行情算的', async () => {
    vi.mocked(previewMarkToMarket).mockResolvedValue(view)
    await open()

    await waitFor(() => expect(screen.getByText('易方达消费')).toBeInTheDocument())
    expect(screen.getByText('10,000')).toBeInTheDocument()
    expect(screen.getByText('11,000')).toBeInTheDocument()
  })

  // A fund's 净值 is yesterday's close. Someone agreeing to overwrite their own
  // figures is entitled to know which price this is.
  it('先说清楚用的是哪天的什么价', async () => {
    vi.mocked(previewMarkToMarket).mockResolvedValue(view)
    await open()

    expect(await screen.findByText('按2026-08-19的净值')).toBeInTheDocument()
    expect(screen.getByText('净值')).toBeInTheDocument()
  })

  // An estimate gets revised after the close, so a value built on it will move again
  // on its own.
  it('盘中估值标出来', async () => {
    vi.mocked(previewMarkToMarket).mockResolvedValue({
      ...view,
      suggestions: [{ ...view.suggestions[0], basis: { price: 2.1, label: '盘中估值', date: '2026-08-20', estimated: true } }],
      as_of_note: '按2026-08-20的盘中估值；其中 1 个用的是盘中估值，收盘后基金公司还会修正',
    })
    await open()

    expect(await screen.findByText(/收盘后基金公司还会修正/)).toBeInTheDocument()
    expect(screen.getByText(/盘中估值\(估\)/)).toBeInTheDocument()
  })

  // A list of only what the app can do leaves the reader thinking the rest was
  // already current.
  it('逐个说明哪些不会动、为什么', async () => {
    vi.mocked(previewMarkToMarket).mockResolvedValue(view)
    await open()

    expect(await screen.findByText(/这 1 个不会动/)).toBeInTheDocument()
    expect(screen.getByText(/算不出持有份额/)).toBeInTheDocument()
  })

  it('确认之后才写入，并说明覆盖了什么', async () => {
    vi.mocked(previewMarkToMarket).mockResolvedValue(view)
    vi.mocked(applyMarkToMarket).mockResolvedValue({
      applied: 1, changes: view.suggestions, added: [], skipped: [],
    })
    await open()

    fireEvent.click(await screen.findByRole('button', { name: /更新 1 个/ }))
    expect(await screen.findByText(/会覆盖你手填或截图导入的「金额」/)).toBeInTheDocument()
    await acceptConfirm()
    await waitFor(() => expect(applyMarkToMarket).toHaveBeenCalledWith('p1'))
  })

  // Nothing to change is its own answer, and the button would be a trap.
  it('没有需要改的时候不给按钮', async () => {
    vi.mocked(previewMarkToMarket).mockResolvedValue({
      suggestions: view.suggestions, skipped: [], missing: [], changed: 0,
      dividend_caveats: 0, cost_gaps: 0, large_moves: 0, note: '金额都已经是最新行情的价了，没有需要改的。',
    })
    await open()

    expect(await screen.findByText(/没有需要改的/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /更新 .* 个/ })).toBeNull()
  })

  // No ledger means no share count, which is a different thing from an empty book.
  it('一个都算不出来时说明要先记流水', async () => {
    vi.mocked(previewMarkToMarket).mockResolvedValue({
      suggestions: [], skipped: [{ code: '110022', reason: '流水里没有这个标的，算不出持有份额' }],
      missing: [], changed: 0, dividend_caveats: 0, cost_gaps: 0, large_moves: 0,
      note: '没有一个持仓能按行情估值——需要先在交易流水里记录买入份额。',
    })
    await open()

    expect(await screen.findByText(/需要先在交易流水里记录买入份额/)).toBeInTheDocument()
  })

  // The dashboard's staleness warning links straight here; dropping the reader on a
  // page with a folded section to hunt for would waste the one click that matters.
  it('从仪表盘的提醒点进来时自己展开', async () => {
    vi.mocked(previewMarkToMarket).mockResolvedValue(view)
    renderPanel('/portfolios/p1?mark=1')

    await waitFor(() => expect(previewMarkToMarket).toHaveBeenCalledWith('p1'))
    expect(await screen.findByText('易方达消费')).toBeInTheDocument()
  })

  it('取数失败时给重试而不是空白', async () => {
    vi.mocked(previewMarkToMarket).mockRejectedValue(new Error('boom'))
    await open()

    expect(await screen.findByText(/未能按行情估值/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '重试' })).toBeInTheDocument()
  })
})

describe('MarkToMarketPanel 流水里有、持仓表里没有', () => {
  const missingOnly: MarkToMarketView = {
    suggestions: [],
    skipped: [],
    missing: [{
      code: '110022', name: '易方达消费', current_amount: 0, shares: 5000,
      basis: { price: 2.2, label: '净值', date: '2026-08-19' },
      amount: 11000, delta: 11000,
    }],
    as_of_note: '按2026-08-19的净值',
    changed: 0,
    dividend_caveats: 0,
    cost_gaps: 0,
    large_moves: 0,
  }
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // Recording a buy does not touch the holdings, so this is a real position invisible
  // to the account total, the industry mix and every alert — and nothing else on any
  // page hints that it is there.
  it('点名漏记的持仓，并说明它现在不算进任何地方', async () => {
    vi.mocked(previewMarkToMarket).mockResolvedValue(missingOnly)
    renderPanel()
    fireEvent.click(screen.getByRole('button', { name: /按行情更新金额/ }))

    expect(await screen.findByText(/流水里有这 1 个标的，持仓表里没有/)).toBeInTheDocument()
    expect(screen.getByText(/不计入总资产、行业分布和告警/)).toBeInTheDocument()
    expect(screen.getByText(/5000 份 × 2.2 = ¥11,000/)).toBeInTheDocument()
  })

  it('只有漏记时按钮也可用，并说明会带上成本', async () => {
    vi.mocked(previewMarkToMarket).mockResolvedValue(missingOnly)
    vi.mocked(applyMarkToMarket).mockResolvedValue({
      applied: 0, changes: [], added: missingOnly.missing, skipped: [],
    })
    renderPanel()
    fireEvent.click(screen.getByRole('button', { name: /按行情更新金额/ }))

    fireEvent.click(await screen.findByRole('button', { name: /补上 1 个/ }))
    expect(await screen.findByText(/补上的持仓会带着流水算出的成本/)).toBeInTheDocument()
    await acceptConfirm()
    await waitFor(() => expect(applyMarkToMarket).toHaveBeenCalledWith('p1'))
  })
})

describe('MarkToMarketPanel 红利再投的坑', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // The share count is multiplied by a price to overwrite a real money figure, so a
  // count that may be low has to be said before the button — not discovered later
  // from a total that looks wrong.
  it('流水里有分红时，先说明份额可能少算', async () => {
    vi.mocked(previewMarkToMarket).mockResolvedValue({ ...view, dividend_caveats: 1 })
    renderPanel()
    fireEvent.click(screen.getByRole('button', { name: /按行情更新金额/ }))

    expect(await screen.findByText(/其中 1 个标的的流水里有分红记录/)).toBeInTheDocument()
    expect(screen.getByText(/份额填再投得到的份额/)).toBeInTheDocument()
  })

  // A warning on every row would be noise and would stop meaning anything.
  it('没有分红时不加这段警告', async () => {
    vi.mocked(previewMarkToMarket).mockResolvedValue(view)
    renderPanel()
    fireEvent.click(screen.getByRole('button', { name: /按行情更新金额/ }))

    await waitFor(() => expect(screen.getByText('易方达消费')).toBeInTheDocument())
    expect(screen.queryByText(/流水里有分红记录/)).toBeNull()
  })
})

describe('MarkToMarketPanel 成本还空着', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // Found by running the app: after an apply, a newly added row showed 持有收益 and an
  // existing one beside it showed nothing, with no reason given.
  it('指出哪些持仓的成本可以从流水补，并说明那是另一个动作', async () => {
    vi.mocked(previewMarkToMarket).mockResolvedValue({ ...view, cost_gaps: 2 })
    renderPanel()
    fireEvent.click(screen.getByRole('button', { name: /按行情更新金额/ }))

    expect(await screen.findByText(/另有 2 个持仓没记成本/)).toBeInTheDocument()
    expect(screen.getByText(/回填到持仓成本/)).toBeInTheDocument()
  })

  it('成本都齐了就不提', async () => {
    vi.mocked(previewMarkToMarket).mockResolvedValue(view)
    renderPanel()
    fireEvent.click(screen.getByRole('button', { name: /按行情更新金额/ }))

    await waitFor(() => expect(screen.getByText('易方达消费')).toBeInTheDocument())
    expect(screen.queryByText(/没记成本/)).toBeNull()
  })
})

describe('MarkToMarketPanel 差得太多的行', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // A fund split changes the share count with no trade to explain it, so the ledger
  // silently stops matching reality — and this would write that over a real number.
  it('差四成以上时先问一句，并点出份额拆分这个可能', async () => {
    vi.mocked(previewMarkToMarket).mockResolvedValue({
      ...view,
      large_moves: 1,
      suggestions: [{ ...view.suggestions[0], large_move: true }],
    })
    renderPanel()
    fireEvent.click(screen.getByRole('button', { name: /按行情更新金额/ }))

    expect(await screen.findByText(/差了四成以上/)).toBeInTheDocument()
    expect(screen.getByText(/份额拆分\/折算/)).toBeInTheDocument()
    expect(screen.getByTitle('和你记的差得比较多，先核对一下')).toBeInTheDocument()
  })

  // A warning on ordinary moves would stop meaning anything.
  it('普通涨跌不加这段', async () => {
    vi.mocked(previewMarkToMarket).mockResolvedValue(view)
    renderPanel()
    fireEvent.click(screen.getByRole('button', { name: /按行情更新金额/ }))

    await waitFor(() => expect(screen.getByText('易方达消费')).toBeInTheDocument())
    expect(screen.queryByText(/差了四成以上/)).toBeNull()
  })
})

describe('MarkToMarketPanel 写入之后报的是真实数字', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // The apply re-prices, so what lands in the book can differ from what the reader
  // agreed to. Reporting the previewed figure would be reporting a number their book
  // does not contain.
  it('报的是实际写入的合计，不是预览时的', async () => {
    vi.mocked(previewMarkToMarket).mockResolvedValue(view)
    vi.mocked(applyMarkToMarket).mockResolvedValue({
      applied: 1,
      changes: [{ ...view.suggestions[0], amount: 11050, delta: 1050 }],
      added: [], skipped: [],
    })
    renderPanel()
    fireEvent.click(screen.getByRole('button', { name: /按行情更新金额/ }))

    fireEvent.click(await screen.findByRole('button', { name: /更新 1 个/ }))
    await acceptConfirm()

    await waitFor(() => expect(vi.mocked(toast.success)).toHaveBeenCalled())
    expect(vi.mocked(toast.success).mock.calls.at(-1)?.[0]).toContain('¥1,050')
  })

  // A silent difference would leave the reader believing a figure their book does not
  // contain.
  it('价格动过就说清楚预览和实际的差别', async () => {
    vi.mocked(previewMarkToMarket).mockResolvedValue(view)
    vi.mocked(applyMarkToMarket).mockResolvedValue({
      applied: 1,
      changes: [{ ...view.suggestions[0], amount: 11050, delta: 1050 }],
      added: [], skipped: [],
    })
    renderPanel()
    fireEvent.click(screen.getByRole('button', { name: /按行情更新金额/ }))
    fireEvent.click(await screen.findByRole('button', { name: /更新 1 个/ }))
    await acceptConfirm()

    await waitFor(() => expect(vi.mocked(toast)).toHaveBeenCalled())
    expect(String(vi.mocked(toast).mock.calls.at(-1)?.[0])).toContain('价格在确认这段时间里动了')
  })

  it('预览和实际一致时不多说一句', async () => {
    vi.mocked(previewMarkToMarket).mockResolvedValue(view)
    vi.mocked(applyMarkToMarket).mockResolvedValue({
      applied: 1, changes: view.suggestions, added: [], skipped: [],
    })
    renderPanel()
    fireEvent.click(screen.getByRole('button', { name: /按行情更新金额/ }))
    fireEvent.click(await screen.findByRole('button', { name: /更新 1 个/ }))
    await acceptConfirm()

    await waitFor(() => expect(vi.mocked(toast.success)).toHaveBeenCalled())
    expect(vi.mocked(toast)).not.toHaveBeenCalled()
  })

  describe('在手机上', () => {
    // Six columns at minWidth={620} put 按行情 and 差额 off a 390px screen — and
    // those are the two figures the reader is being asked to accept over their own.
    it('换成列表行，价格来源和差额都写在行里', async () => {
      vi.mocked(previewMarkToMarket).mockResolvedValue(view)
      await withMobileViewport(async () => {
        await open()
        const row = (await screen.findByText('易方达消费')).closest('div.flex')!
        expect(screen.queryByRole('table')).toBeNull()
        expect(row).toHaveTextContent('110022 · 5000 份 · 2.2 净值')
        expect(row).toHaveTextContent('11,000')
        expect(row).toHaveTextContent('现记 10,000')
        expect(row).toHaveTextContent('+1,000')
      })
    })

    // The desktop marks a large rewrite with a `!` carrying a title attribute,
    // which is a tooltip no phone can open — on the screen where the reader is
    // about to overwrite their own figures.
    it('差得多的那行把提醒写出来，而不是一个带 tooltip 的感叹号', async () => {
      vi.mocked(previewMarkToMarket).mockResolvedValue({
        ...view,
        suggestions: [{ ...view.suggestions[0], large_move: true }],
        large_moves: 1,
      })
      await withMobileViewport(async () => {
        await open()
        expect(await screen.findByText('和你记的差得比较多，先核对一下')).toBeInTheDocument()
      })
    })

    // An intraday estimate gets revised; a published NAV does not. Someone
    // agreeing to overwrite their own figures is entitled to know which.
    it('估算价仍然标出「(估)」', async () => {
      vi.mocked(previewMarkToMarket).mockResolvedValue({
        ...view,
        suggestions: [{
          ...view.suggestions[0],
          basis: { price: 2.2, label: '估值', date: '2026-08-19', estimated: true },
        }],
      })
      await withMobileViewport(async () => {
        await open()
        expect(await screen.findByText(/2\.2 估值\(估\)/)).toBeInTheDocument()
      })
    })
  })
})
