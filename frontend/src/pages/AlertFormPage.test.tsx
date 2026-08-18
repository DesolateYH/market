import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent, within } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { AlertFormPage } from './AlertFormPage'

vi.mock('@/lib/portfolio-api', () => ({ listPortfolios: vi.fn() }))
vi.mock('@/lib/alert-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/alert-api')>('@/lib/alert-api')
  return { ...actual, createAlert: vi.fn(), updateAlert: vi.fn(), getAlert: vi.fn() }
})
import { listPortfolios } from '@/lib/portfolio-api'
import { createAlert, getAlert, updateAlert } from '@/lib/alert-api'

function renderAt(path: string) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path="/alerts/new" element={<AlertFormPage />} />
          <Route path="/alerts/:id/edit" element={<AlertFormPage />} />
          <Route path="/alerts" element={<div>ALERTS LIST</div>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

function renderNew(search = '') {
  return renderAt(`/alerts/new${search}`)
}

const existingRule = {
  id: 'a9', portfolio_id: 'p1', name: '茅台止损', metric: 'holding_gain_pct',
  comparator: 'lt', threshold: -15, code: '600519', severity: 'warning',
  channels: ['inapp'], cooldown_minutes: 60, enabled: true,
  created_at: '', updated_at: '',
}

describe('AlertFormPage', () => {
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([{ id: 'p1', name: '核心组合' }] as never)
    vi.mocked(createAlert).mockResolvedValue({ id: 'a1' })
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // The form named the metric and nothing else: nobody could tell what 涨跌幅
  // was measured against, or that a 跌超 3% rule needs 低于 -3 rather than 3.
  it('explains what the selected metric measures and how to sign the threshold', async () => {
    renderNew()
    await waitFor(() => expect(screen.getByLabelText('指标')).toBeInTheDocument())
    expect(screen.getByText(/阈值为价格本身/)).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('指标'), { target: { value: 'holding_price_pct' } })
    const hint = screen.getByText(/今日涨跌幅/)
    expect(hint).toBeInTheDocument()
    expect(hint.textContent).toMatch(/-3/)

    fireEvent.change(screen.getByLabelText('指标'), { target: { value: 'portfolio_drawdown_pct' } })
    expect(screen.getByText(/回撤为正数/)).toBeInTheDocument()
  })

  it('creates a price-threshold rule and returns to the list', async () => {
    renderNew()
    await waitFor(() => expect(screen.getByRole('option', { name: '核心组合' })).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('组合'), { target: { value: 'p1' } })
    fireEvent.change(screen.getByLabelText('名称'), { target: { value: '茅台跌破' } })
    fireEvent.change(screen.getByLabelText('标的代码'), { target: { value: '600519' } })
    fireEvent.change(screen.getByLabelText(/阈值/), { target: { value: '1600' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))

    await waitFor(() =>
      expect(createAlert).toHaveBeenCalledWith(
        expect.objectContaining({
          portfolio_id: 'p1',
          name: '茅台跌破',
          metric: 'holding_price_abs',
          comparator: 'lt',
          threshold: 1600,
          code: '600519',
          channels: ['inapp'],
          cooldown_minutes: 60,
          enabled: true,
        }),
      ),
    )
    await waitFor(() => expect(screen.getByText('ALERTS LIST')).toBeInTheDocument())
  })

  it('requires a portfolio, a name, a numeric threshold and a code', async () => {
    renderNew()
    await waitFor(() => expect(screen.getByRole('option', { name: '核心组合' })).toBeInTheDocument())

    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText('请选择组合')).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('组合'), { target: { value: 'p1' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText('请填写名称')).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('名称'), { target: { value: 'x' } })
    fireEvent.change(screen.getByLabelText(/阈值/), { target: { value: '不是数字' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText('阈值必须是数字')).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText(/阈值/), { target: { value: '10' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText('该指标需要填写标的代码')).toBeInTheDocument()
    expect(createAlert).not.toHaveBeenCalled()
  })

  it('hides the code field for portfolio-wide metrics and sends an empty code', async () => {
    renderNew()
    await waitFor(() => expect(screen.getByRole('option', { name: '核心组合' })).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('指标'), { target: { value: 'portfolio_drawdown_pct' } })
    expect(screen.queryByLabelText('标的代码')).not.toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('组合'), { target: { value: 'p1' } })
    fireEvent.change(screen.getByLabelText('名称'), { target: { value: '回撤告警' } })
    fireEvent.change(screen.getByLabelText(/阈值/), { target: { value: '15' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))

    await waitFor(() =>
      expect(createAlert).toHaveBeenCalledWith(
        expect.objectContaining({ metric: 'portfolio_drawdown_pct', code: '' }),
      ),
    )
  })

  it('prefills the rule from the link that opened it', async () => {
    renderNew('?portfolio_id=p1&code=600519&name=%E8%B4%B5%E5%B7%9E%E8%8C%85%E5%8F%B0')
    await waitFor(() => expect((screen.getByLabelText('组合') as HTMLSelectElement).value).toBe('p1'))
    expect((screen.getByLabelText('标的代码') as HTMLInputElement).value).toBe('600519')
    expect((screen.getByLabelText('名称') as HTMLInputElement).value).toBe('贵州茅台 价格提醒')
  })

  it('ignores the prefill when editing an existing rule', async () => {
    renderNew('?code=AAPL')
    await waitFor(() => expect(screen.getByLabelText('标的代码')).toBeInTheDocument())
    expect((screen.getByLabelText('标的代码') as HTMLInputElement).value).toBe('AAPL')
  })

  it('omits the quiet window when the user did not ask for one', async () => {
    renderNew('?portfolio_id=p1')
    await waitFor(() => expect(screen.getByLabelText('组合')).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('指标'), { target: { value: 'portfolio_price_pct' } })
    fireEvent.change(screen.getByLabelText('名称'), { target: { value: '无静音' } })
    fireEvent.change(screen.getByLabelText('阈值（%）'), { target: { value: '-3' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(createAlert).toHaveBeenCalled())
    expect(vi.mocked(createAlert).mock.calls[0][0]).toMatchObject({ quiet_from: '', quiet_to: '' })
  })

  it('sends the quiet window the user set', async () => {
    renderNew('?portfolio_id=p1')
    await waitFor(() => expect(screen.getByLabelText('组合')).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('指标'), { target: { value: 'portfolio_price_pct' } })
    fireEvent.change(screen.getByLabelText('名称'), { target: { value: '夜间静音' } })
    fireEvent.change(screen.getByLabelText('阈值（%）'), { target: { value: '-3' } })
    fireEvent.click(screen.getByLabelText('免打扰时段'))
    fireEvent.change(screen.getByLabelText('免打扰开始'), { target: { value: '22:00' } })
    fireEvent.change(screen.getByLabelText('免打扰结束'), { target: { value: '08:00' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(createAlert).toHaveBeenCalled())
    expect(vi.mocked(createAlert).mock.calls[0][0]).toMatchObject({ quiet_from: '22:00', quiet_to: '08:00' })
  })

  it('rejects a half-filled quiet window before it reaches the server', async () => {
    renderNew('?portfolio_id=p1')
    await waitFor(() => expect(screen.getByLabelText('组合')).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('名称'), { target: { value: '半个窗口' } })
    fireEvent.change(screen.getByLabelText('阈值'), { target: { value: '100' } })
    fireEvent.change(screen.getByLabelText('标的代码'), { target: { value: 'AAPL' } })
    fireEvent.click(screen.getByLabelText('免打扰时段'))
    fireEvent.change(screen.getByLabelText('免打扰开始'), { target: { value: '' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText(/请填写完整的免打扰时段/)).toBeInTheDocument()
    expect(createAlert).not.toHaveBeenCalled()
  })

  it('seeds a stop-loss rule from a holdings row so the numbers are not retyped', async () => {
    renderNew('?portfolio_id=p1&code=110011&name=' + encodeURIComponent('易方达优质精选混合') +
      '&metric=holding_gain_pct&comparator=lt&threshold=-15')
    await waitFor(() => expect(screen.getByLabelText('组合')).toBeInTheDocument())
    expect(screen.getByLabelText('指标')).toHaveValue('holding_gain_pct')
    expect(screen.getByLabelText('条件')).toHaveValue('lt')
    expect(screen.getByLabelText('阈值（%）')).toHaveValue('-15')
    expect(screen.getByLabelText('标的代码')).toHaveValue('110011')
    // The name reflects what the rule does, not a generic 价格提醒.
    expect(screen.getByLabelText('名称')).toHaveValue('易方达优质精选混合 止损 -15%')

    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(createAlert).toHaveBeenCalled())
    expect(vi.mocked(createAlert).mock.calls[0][0]).toMatchObject({
      metric: 'holding_gain_pct', comparator: 'lt', threshold: -15, code: '110011',
    })
  })

  // Six independent controls left the direction to guesswork: 「跌超 3%」 reads
  // like 高于 3 but has to be 低于 -3. One sentence makes the mistake visible.
  it('previews the whole rule as one sentence', async () => {
    renderNew('?portfolio_id=p1')
    await waitFor(() => expect(screen.getByRole('option', { name: '核心组合' })).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('指标'), { target: { value: 'holding_price_pct' } })
    fireEvent.change(screen.getByLabelText('标的代码'), { target: { value: '600519' } })
    fireEvent.change(screen.getByLabelText('阈值（%）'), { target: { value: '-3' } })
    expect(
      screen.getByText('当「核心组合」的 600519 持仓涨跌幅 跌破 -3% 时提醒我（冷却 60 分钟）'),
    ).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('条件'), { target: { value: 'gt' } })
    expect(screen.getByText(/涨过 -3% 时提醒我/)).toBeInTheDocument()
  })

  it('names the comparator by direction for percentage metrics', async () => {
    renderNew()
    await waitFor(() => expect(screen.getByLabelText('条件')).toBeInTheDocument())
    expect(within(screen.getByLabelText('条件')).getByRole('option', { name: '低于' })).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('指标'), { target: { value: 'holding_gain_pct' } })
    const comparator = screen.getByLabelText('条件')
    expect(within(comparator).getByRole('option', { name: '跌破（低于）' })).toBeInTheDocument()
    expect(within(comparator).getByRole('option', { name: '涨过（高于）' })).toBeInTheDocument()
  })

  // `Number(cooldown) || 60` swallowed 0, so 「每次命中都提醒」 was unreachable.
  it('keeps a zero cooldown instead of quietly restoring 60', async () => {
    renderNew('?portfolio_id=p1&code=AAPL')
    await waitFor(() => expect(screen.getByRole('option', { name: '核心组合' })).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('名称'), { target: { value: '每次都提醒' } })
    fireEvent.change(screen.getByLabelText('阈值'), { target: { value: '150' } })
    fireEvent.change(screen.getByLabelText(/冷却时间/), { target: { value: '0' } })
    expect(screen.getByText(/每次命中都提醒）/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: '保存' }))

    await waitFor(() => expect(createAlert).toHaveBeenCalled())
    expect(vi.mocked(createAlert).mock.calls[0][0]).toMatchObject({ cooldown_minutes: 0 })
  })

  it('rejects a cooldown that is not a whole number of minutes', async () => {
    renderNew('?portfolio_id=p1&code=AAPL')
    await waitFor(() => expect(screen.getByRole('option', { name: '核心组合' })).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('名称'), { target: { value: '坏冷却' } })
    fireEvent.change(screen.getByLabelText('阈值'), { target: { value: '150' } })

    fireEvent.change(screen.getByLabelText(/冷却时间/), { target: { value: '' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText('冷却时间必须是不小于 0 的整数分钟')).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText(/冷却时间/), { target: { value: '1.5' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText('冷却时间必须是不小于 0 的整数分钟')).toBeInTheDocument()
    expect(createAlert).not.toHaveBeenCalled()
  })

  // severity was hardcoded to warning, so the events page's 三级筛选 was dead UI.
  it('sends the severity the user picked', async () => {
    renderNew('?portfolio_id=p1&code=AAPL')
    await waitFor(() => expect(screen.getByRole('option', { name: '核心组合' })).toBeInTheDocument())
    expect(screen.getByLabelText('严重级别')).toHaveValue('warning')
    fireEvent.change(screen.getByLabelText('严重级别'), { target: { value: 'critical' } })
    fireEvent.change(screen.getByLabelText('名称'), { target: { value: '重要告警' } })
    fireEvent.change(screen.getByLabelText('阈值'), { target: { value: '150' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))

    await waitFor(() => expect(createAlert).toHaveBeenCalled())
    expect(vi.mocked(createAlert).mock.calls[0][0]).toMatchObject({ severity: 'critical' })
  })

  // A failed detail fetch used to leave a blank 「新建告警」 form behind: the user
  // retyped the rule, hit 保存, and got a second identical rule firing alongside
  // the one that was never gone.
  it('refuses to degrade into a blank 新建告警 form when the rule cannot be loaded', async () => {
    vi.mocked(getAlert).mockRejectedValue(new Error('boom'))
    renderAt('/alerts/a9/edit')

    expect(await screen.findByText('无法读取该规则')).toBeInTheDocument()
    expect(screen.queryByText('新建告警')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '保存' })).not.toBeInTheDocument()
    expect(createAlert).not.toHaveBeenCalled()
  })

  it('loads the rule on retry and then updates it in place', async () => {
    vi.mocked(getAlert).mockRejectedValueOnce(new Error('boom')).mockResolvedValue(existingRule as never)
    vi.mocked(updateAlert).mockResolvedValue(undefined as never)
    renderAt('/alerts/a9/edit')

    fireEvent.click(await screen.findByRole('button', { name: '重试' }))
    // The title is the page's h1 now rather than the card's own header: this form
    // was the one page in the app a screen reader found no heading on.
    expect(await screen.findByRole('heading', { level: 1, name: '编辑告警' })).toBeInTheDocument()
    expect(screen.getByLabelText('名称')).toHaveValue('茅台止损')

    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(updateAlert).toHaveBeenCalledWith('a9', expect.objectContaining({ name: '茅台止损' })))
    expect(createAlert).not.toHaveBeenCalled()
  })

  it('ignores a metric the app does not know instead of sending it', async () => {
    renderNew('?portfolio_id=p1&code=AAPL&metric=drop_tables&comparator=sideways&threshold=abc')
    await waitFor(() => expect(screen.getByLabelText('组合')).toBeInTheDocument())
    expect(screen.getByLabelText('指标')).toHaveValue('holding_price_abs')
    expect(screen.getByLabelText('条件')).toHaveValue('lt')
    expect(screen.getByLabelText('阈值')).toHaveValue('')
  })
})

describe('AlertFormPage 行业集中度', () => {
  beforeEach(() => {
    vi.mocked(listPortfolios).mockResolvedValue([{ id: 'p1', name: '主组合' }] as never)
    vi.mocked(createAlert).mockResolvedValue({ id: 'a1' })
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // A book of five funds that all drifted into the same sector is the one risk the
  // holdings table cannot show, and nothing was watching it.
  it('可以对最大行业占比设置告警', async () => {
    renderAt('/alerts/new')
    const metric = await screen.findByLabelText('指标')
    fireEvent.change(metric, { target: { value: 'industry_top_weight_pct' } })

    expect(screen.getAllByText(/最大行业/).length).toBeGreaterThan(0)
    // It is about the whole book, so no code field appears.
    expect(screen.queryByLabelText('标的代码')).toBeNull()
  })

  // The hint has to state the denominator: the weight is over the whole holdings
  // total, so a book that is mostly unclassified shows a small top industry.
  it('提示里写清分母与归类不足的影响', async () => {
    renderAt('/alerts/new')
    fireEvent.change(await screen.findByLabelText('指标'), { target: { value: 'industry_top_weight_pct' } })

    expect(screen.getByText(/分母是全部持仓/)).toBeInTheDocument()
  })
})
