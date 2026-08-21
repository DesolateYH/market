import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { acceptConfirm, confirmText, rejectConfirm } from '@/test/confirm'

vi.mock('@/lib/assistant-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/assistant-api')>('@/lib/assistant-api')
  return { ...actual, assistantApply: vi.fn() }
})
vi.mock('@/lib/portfolio-api', () => ({ listPortfolios: vi.fn(), getPortfolio: vi.fn() }))

import { ProposalCard } from './ProposalCard'
import { assistantApply, type Proposal } from '@/lib/assistant-api'
import { getPortfolio, listPortfolios } from '@/lib/portfolio-api'

const mockedApply = vi.mocked(assistantApply)
const mockedList = vi.mocked(listPortfolios)
const mockedGet = vi.mocked(getPortfolio)

function tradeProposal(overrides: Partial<Proposal> = {}): Proposal {
  return {
    kind: 'add_trade',
    summary: '我理解成：记一笔流水',
    portfolio_id: 'p1',
    trade: { code: '110022', side: 'buy', trade_date: '2026-08-19', amount: 10050 },
    ...overrides,
  }
}

function renderCard(proposal: Proposal, onApplied?: (m: string) => void) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const invalidate = vi.spyOn(qc, 'invalidateQueries')
  render(
    <QueryClientProvider client={qc}>
      <MemoryRouter>
        <ProposalCard proposal={proposal} onApplied={onApplied} />
      </MemoryRouter>
    </QueryClientProvider>,
  )
  return { invalidate }
}

describe('ProposalCard', () => {
  afterEach(() => {
    cleanup()
    mockedApply.mockReset()
    mockedList.mockReset()
    mockedGet.mockReset()
  })

  // 分错意图的代价全靠这一行吃掉：读歪了，卡片自己写着读歪成了什么。
  it('always says what the app understood', () => {
    renderCard(tradeProposal())
    expect(screen.getByText('我理解成：记一笔流水')).toBeTruthy()
  })

  // 模型把 10500 认成 10050，用户直接在卡片里改，不用退回填表单。
  it('sends the edited figure, not the proposed one', async () => {
    mockedApply.mockResolvedValueOnce({ applied: '已记一笔流水' })
    renderCard(tradeProposal())

    const amount = screen.getByLabelText('金额')
    await userEvent.clear(amount)
    await userEvent.type(amount, '10500')
    await userEvent.click(screen.getByRole('button', { name: '确认' }))

    await waitFor(() => expect(mockedApply).toHaveBeenCalledTimes(1))
    expect(mockedApply.mock.calls[0][0].trade?.amount).toBe(10500)
  })

  // problems 用 domain 原话，且在改对之前按钮是死的。
  it('shows the domain wording and refuses to confirm until it is fixed', async () => {
    renderCard(tradeProposal({ problems: ['金额必须大于 0'], trade: { code: '110022', side: 'buy', trade_date: '2026-08-19', amount: 0 } }))

    expect(screen.getByText('金额必须大于 0')).toBeTruthy()
    expect(screen.getByRole('button', { name: '确认' })).toBeDisabled()

    // 一改就说明这条 problem 描述的是旧值；apply 会重新校验，所以这里不用自己判。
    await userEvent.type(screen.getByLabelText('金额'), '1000')
    expect(screen.getByRole('button', { name: '确认' })).toBeEnabled()
    expect(screen.queryByText('金额必须大于 0')).toBeNull()
  })

  // 服务端 200 带 problems：什么都没写，不能显示成写成功了。
  it('treats problems from apply as not applied', async () => {
    mockedApply.mockResolvedValueOnce({ problems: ['这个组合里没有 110022 这一行'] })
    const onApplied = vi.fn()
    renderCard(tradeProposal(), onApplied)

    await userEvent.click(screen.getByRole('button', { name: '确认' }))

    expect(await screen.findByText('这个组合里没有 110022 这一行')).toBeTruthy()
    expect(onApplied).not.toHaveBeenCalled()
  })

  it('reports what it did and refreshes the pages that show it', async () => {
    mockedApply.mockResolvedValueOnce({ applied: '已记一笔流水' })
    const onApplied = vi.fn()
    const { invalidate } = renderCard(tradeProposal(), onApplied)

    await userEvent.click(screen.getByRole('button', { name: '确认' }))

    await waitFor(() => expect(onApplied).toHaveBeenCalledWith('已记一笔流水'))
    const keys = invalidate.mock.calls.map((call) => JSON.stringify(call[0]?.queryKey))
    expect(keys).toContain(JSON.stringify(['trades']))
    expect(keys).toContain(JSON.stringify(['portfolios']))
  })

  // 模型猜错组合会把钱记到别人身上；选择器不会。
  it('asks which book instead of guessing, and will not confirm until told', async () => {
    mockedList.mockResolvedValueOnce([
      { id: 'p1', name: '主组合', description: '', cash_amount: 0, risk_profile: 'balanced', holdings_count: 1, invested_amount: 1, holdings: [], created_at: 1, updated_at: 1 },
      { id: 'p2', name: '已退休的', description: '', cash_amount: 0, risk_profile: 'balanced', holdings_count: 0, invested_amount: 0, holdings: [], archived_at: '2026-01-01', created_at: 1, updated_at: 1 },
    ])
    mockedApply.mockResolvedValueOnce({ applied: '已记一笔流水' })
    renderCard(tradeProposal({ portfolio_id: '' }))

    expect(screen.getByRole('button', { name: '确认' })).toBeDisabled()
    // 等的是「出现了」，不是「不存在」：对 null 的断言会立刻通过，等于没等。
    expect(await screen.findByRole('option', { name: '主组合' })).toBeTruthy()
    // 归档的组合不进选项：往退休的组合里记钱正是首页那条警告在说的事。
    expect(screen.queryByRole('option', { name: '已退休的' })).toBeNull()

    await userEvent.selectOptions(screen.getByLabelText('加进哪个组合'), 'p1')
    await userEvent.click(screen.getByRole('button', { name: '确认' }))

    await waitFor(() => expect(mockedApply).toHaveBeenCalledTimes(1))
    expect(mockedApply.mock.calls[0][0].portfolio_id).toBe('p1')
  })

  // 「现在多少」现读当前组合；读不到就是读不到，不能拿 0 顶上。
  it('shows what a holdings change is changing from, and a dash when the book is unread', async () => {
    mockedGet.mockRejectedValueOnce(new Error('offline'))
    renderCard({
      kind: 'patch_holdings',
      summary: '我理解成：改持仓里的数',
      portfolio_id: 'p1',
      holdings: { patches: [{ code: '110022', amount: 8000 }] },
    })
    expect(await screen.findByText('现在 —')).toBeTruthy()

    cleanup()
    mockedGet.mockResolvedValueOnce({
      id: 'p1', name: '主组合', description: '', cash_amount: 0, risk_profile: 'balanced',
      holdings: [{ code: '110022', amount: 6000 }], created_at: '', updated_at: '',
    })
    renderCard({
      kind: 'patch_holdings',
      summary: '我理解成：改持仓里的数',
      portfolio_id: 'p1',
      holdings: { patches: [{ code: '110022', amount: 8000 }] },
    })
    expect(await screen.findByText('现在 6000.00')).toBeTruthy()
  })

  // 新增一行没有「之前」可显示，而「不在这个组合里」读起来像抱怨，而不是这一行的本意。
  it('shows an added row as an addition, not as a code the book is missing', async () => {
    mockedGet.mockResolvedValueOnce({
      id: 'p1', name: '主组合', description: '', cash_amount: 0, risk_profile: 'balanced',
      holdings: [{ code: '110022', amount: 6000 }], created_at: '', updated_at: '',
    })
    renderCard({
      kind: 'patch_holdings',
      summary: '我理解成：改持仓里的数',
      portfolio_id: 'p1',
      holdings: { patches: [{ code: '161725', add: true, amount: 4000, name: '招商中证白酒' }] },
    })
    expect(await screen.findByText('新增一行：招商中证白酒')).toBeTruthy()
    expect(screen.queryByText('现在 不在这个组合里')).toBeNull()
    // 新增的行金额是必填的，占位文字要说出来。
    expect(screen.getByLabelText('161725 金额').getAttribute('placeholder')).toBe('必填')
  })

  // 重复提醒不是拒绝：同一天同一金额买两笔是合法的，挡住它会挡住真实操作。
  it('shows a duplicate warning without disabling the confirm', async () => {
    renderCard({
      kind: 'add_trade',
      summary: '我理解成：记一笔流水',
      portfolio_id: 'p1',
      trade: { code: '110022', side: 'buy', trade_date: '2026-08-19', amount: 1000 },
      warnings: ['这本账里已经有一笔一模一样的记录（同一天、同一只、同金额同份额）。'],
    })
    expect(await screen.findByText(/已经有一笔一模一样的记录/)).toBeTruthy()
    expect(screen.getByRole('button', { name: '确认' }).hasAttribute('disabled')).toBe(false)
  })

  // 改一条已有的告警要看得见 before → after，那是这个 app 每一处写入的样子。
  it('shows an alert patch as before → after and applies it', async () => {
    renderCard({
      kind: 'patch_alert',
      summary: '我理解成：改一条已有的告警',
      alert_patch: {
        rule_id: 'r1', rule_name: '回撤提醒',
        enabled: false, before_enabled: true,
        threshold: 3, before_threshold: 5,
      },
    })
    expect(await screen.findByText('回撤提醒')).toBeTruthy()
    expect(screen.getByText(/开启 →/)).toBeTruthy()
    expect(screen.getByText(/阈值：5 →/)).toBeTruthy()

    await userEvent.click(screen.getByRole('button', { name: '确认' }))
    await waitFor(() => expect(mockedApply).toHaveBeenCalledTimes(1))
    expect(mockedApply.mock.calls[0][0].alert_patch?.rule_id).toBe('r1')
  })

  // 读不到规则当前状态时给一个破折号。写「关闭」或 0 是在替这条规则说话。
  it('shows a dash rather than a state it does not know', async () => {
    renderCard({
      kind: 'patch_alert',
      summary: '我理解成：改一条已有的告警',
      alert_patch: { rule_id: 'r1', rule_name: '回撤提醒', enabled: false },
    })
    expect(await screen.findByText(/— →/)).toBeTruthy()
  })

  // 名称→代码的匹配有候选、有置信度、能手填，气泡里重做一遍只会更差。
  it('hands a screenshot import off to the preview instead of confirming inline', () => {
    renderCard({
      kind: 'import_holdings',
      summary: '我理解成：持仓截图',
      import: { import_id: 'imp1', recognized: 12, warnings: ['第 3、7 段没认出来'] },
    })

    expect(screen.getByText('认出 12 个持仓')).toBeTruthy()
    // 分段报告用导入预览自己的原话，不在这里另算一个数。
    expect(screen.getByText('第 3、7 段没认出来')).toBeTruthy()
    expect(screen.getByRole('link', { name: '去导入预览确认' })).toHaveAttribute(
      'href',
      '/portfolios/new?import=imp1',
    )
    // 深链就是确认面；这里再放一个「确认」按钮等于两条写入路径。
    expect(screen.queryByRole('button', { name: '确认' })).toBeNull()
  })

  // 删一行没有 undo，所以卡片上的确认之上再叠一层——和流水表格里删一条一样。
  it('asks again before removing a row, and honours a cancel', async () => {
    mockedGet.mockResolvedValue({
      id: 'p1', name: '主组合', description: '', cash_amount: 0, risk_profile: 'balanced',
      holdings: [{ code: '110022', amount: 6000 }], created_at: '', updated_at: '',
    })
    mockedApply.mockResolvedValue({ applied: '已改持仓' })
    renderCard({
      kind: 'patch_holdings',
      summary: '我理解成：改持仓里的数',
      portfolio_id: 'p1',
      holdings: { patches: [{ code: '110022', remove: true }] },
    })

    await userEvent.click(screen.getByRole('button', { name: '确认' }))
    expect(confirmText()).toContain('110022')
    rejectConfirm()
    await waitFor(() => expect(mockedApply).not.toHaveBeenCalled())

    await userEvent.click(screen.getByRole('button', { name: '确认' }))
    acceptConfirm()
    await waitFor(() => expect(mockedApply).toHaveBeenCalledTimes(1))
  })

  // 只改个数不该多问一遍：每次都问等于没问。
  it('does not ask twice for a change that only edits a figure', async () => {
    mockedGet.mockResolvedValue({
      id: 'p1', name: '主组合', description: '', cash_amount: 0, risk_profile: 'balanced',
      holdings: [{ code: '110022', amount: 6000 }], created_at: '', updated_at: '',
    })
    mockedApply.mockResolvedValueOnce({ applied: '已改持仓' })
    renderCard({
      kind: 'patch_holdings',
      summary: '我理解成：改持仓里的数',
      portfolio_id: 'p1',
      holdings: { patches: [{ code: '110022', amount: 8000 }] },
    })

    await userEvent.click(screen.getByRole('button', { name: '确认' }))
    await waitFor(() => expect(mockedApply).toHaveBeenCalledTimes(1))
    expect(screen.queryByRole('dialog')).toBeNull()
  })
})
