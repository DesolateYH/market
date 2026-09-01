import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { Link, RouterProvider, createMemoryRouter } from 'react-router-dom'
import { PortfolioFormPage, PortfolioForm } from './PortfolioFormPage'

// The stub doubles as a trigger for the append path, which is otherwise only
// reachable through an upload to the real component.
vi.mock('@/components/PortfolioScreenshotImport', () => ({
  PortfolioScreenshotImport: ({ onApply }: { onApply: (h: HoldingInput[], mode: 'append' | 'replace') => void }) => (
    <button type="button" onClick={() => onApply([{ code: '110022', amount: 2000 }], 'append')}>
      模拟追加导入
    </button>
  ),
}))

vi.mock('@/lib/portfolio-api', () => ({
  createPortfolio: vi.fn().mockResolvedValue({ id: 'p1' }),
  getPortfolio: vi.fn(),
  updatePortfolio: vi.fn(),
}))

import { createPortfolio, getPortfolio, updatePortfolio } from '@/lib/portfolio-api'

type HoldingRow = {
  code: string
  name: string
  amount: string
  cost_amount: string
  yesterday_gain: string
  holding_gain: string
}
import type { HoldingInput } from '@/lib/portfolio-api'

// A data router, not <MemoryRouter>: the form uses useBlocker to catch a
// navigation away from unsaved edits, and that hook only exists on this side.
// The 去资讯 link stands in for the sidebar, which is where the loss happened.
function renderNewForm() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const router = createMemoryRouter(
    [
      {
        path: '/portfolios/new',
        element: <><PortfolioFormPage /><Link to="/news">去资讯</Link></>,
      },
      { path: '/news', element: <p>财经资讯页</p> },
      { path: '/portfolios/:id', element: <p>组合详情页</p> },
    ],
    { initialEntries: ['/portfolios/new'] },
  )
  return render(
    <QueryClientProvider client={qc}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
}

describe('PortfolioFormPage', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('submits cash, risk profile, and holding display fields', async () => {
    const user = userEvent.setup()
    renderNewForm()

    await user.type(screen.getByLabelText('名称'), '核心组合')
    await user.type(screen.getByLabelText('描述'), '长期')
    await user.clear(screen.getByLabelText('可用现金'))
    await user.type(screen.getByLabelText('可用现金'), '300')
    await user.selectOptions(screen.getByLabelText('风险档位'), 'aggressive')
    await user.type(screen.getByPlaceholderText('代码'), '510300')
    await user.type(screen.getByPlaceholderText('金额'), '1000')
    await user.type(screen.getByPlaceholderText('成本'), '900')
    await user.type(screen.getByPlaceholderText('昨日收益'), '12.5')
    await user.type(screen.getByPlaceholderText('持有收益'), '100')
    await user.click(screen.getByRole('button', { name: '保存' }))

    await waitFor(() => expect(createPortfolio).toHaveBeenCalledWith({
      name: '核心组合',
      description: '长期',
      cash_amount: 300,
      risk_profile: 'aggressive',
      holdings: [{
        code: '510300',
        amount: 1000,
        cost_amount: 900,
        yesterday_gain: 12.5,
        holding_gain: 100,
      }],
    }))
  })

  it('rejects a non-numeric cost instead of silently dropping it', async () => {
    const user = userEvent.setup()
    renderNewForm()
    await user.type(screen.getByLabelText('名称'), 'P')
    await user.type(screen.getByPlaceholderText('代码'), '510300')
    await user.type(screen.getByPlaceholderText('金额'), '1000')
    await user.type(screen.getByPlaceholderText('成本'), 'abc')
    await user.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(screen.getByText(/成本必须为数字/)).toBeInTheDocument())
    expect(createPortfolio).not.toHaveBeenCalled()
  })

  it('rejects the same code entered twice before hitting the API', async () => {
    const user = userEvent.setup()
    renderNewForm()
    await user.type(screen.getByLabelText('名称'), 'P')
    await user.click(screen.getByRole('button', { name: /添加持仓/ }))
    const codes = screen.getAllByPlaceholderText('代码')
    const amounts = screen.getAllByPlaceholderText('金额')
    await user.type(codes[0], '510300')
    await user.type(amounts[0], '1000')
    await user.type(codes[1], '510300')
    await user.type(amounts[1], '500')
    await user.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(screen.getByText(/510300 重复/)).toBeInTheDocument())
    expect(createPortfolio).not.toHaveBeenCalled()
  })

  // The row counted toward 持仓合计 but never reached the API, so the form
  // agreed the book was ¥1,500 and then saved ¥1,000 without saying so.
  it('refuses a row that has an amount but no code, instead of dropping it', async () => {
    const user = userEvent.setup()
    renderNewForm()
    await user.type(screen.getByLabelText('名称'), 'P')
    await user.click(screen.getByRole('button', { name: /添加持仓/ }))
    const codes = screen.getAllByPlaceholderText('代码')
    const amounts = screen.getAllByPlaceholderText('金额')
    await user.type(codes[0], '510300')
    await user.type(amounts[0], '1000')
    await user.type(amounts[1], '500')
    expect(screen.getByText(/持仓合计 ¥1,500/)).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(screen.getByText(/第 2 行/)).toBeInTheDocument())
    expect(createPortfolio).not.toHaveBeenCalled()
  })

  // An entirely blank trailing row is how the form starts and how "添加持仓"
  // leaves it — that one is not a mistake worth blocking a save over.
  it('still ignores a row where nothing was typed at all', async () => {
    const user = userEvent.setup()
    renderNewForm()
    await user.type(screen.getByLabelText('名称'), 'P')
    await user.click(screen.getByRole('button', { name: /添加持仓/ }))
    const codes = screen.getAllByPlaceholderText('代码')
    const amounts = screen.getAllByPlaceholderText('金额')
    await user.type(codes[0], '510300')
    await user.type(amounts[0], '1000')
    await user.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(createPortfolio).toHaveBeenCalled())
  })

  // Placeholders are the only thing naming these six columns, and they vanish
  // the moment a value is typed — after which 成本 / 昨日收益 / 持有收益 are
  // three identical boxes of digits.
  it('keeps the holding columns named after they are filled in', async () => {
    const user = userEvent.setup()
    renderNewForm()
    await user.type(screen.getByPlaceholderText('昨日收益'), '12.5')
    const header = screen.getByTestId('holding-columns')
    for (const col of ['代码', '中文名', '金额', '成本', '昨日收益', '持有收益']) {
      expect(within(header).getByText(col)).toBeInTheDocument()
    }
  })

  it('totals the holdings and cash as they are typed', async () => {
    const user = userEvent.setup()
    renderNewForm()
    await user.clear(screen.getByLabelText('可用现金'))
    await user.type(screen.getByLabelText('可用现金'), '500')
    await user.type(screen.getByPlaceholderText('代码'), '510300')
    await user.type(screen.getByPlaceholderText('金额'), '1000')
    expect(screen.getByText(/持仓合计 ¥1,000 · 含现金 ¥1,500/)).toBeInTheDocument()
  })

  it('names the row delete button for screen readers', async () => {
    renderNewForm()
    expect(await screen.findByRole('button', { name: /删除第 1 行持仓/ })).toBeInTheDocument()
  })
})

function renderNamedForm() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const router = createMemoryRouter([
    {
      path: '/',
      element: (
        <PortfolioForm
          portfolioId={undefined}
          isEdit={false}
          initial={{
            name: 'My P',
            description: '',
            cash_amount: '0',
            risk_profile: 'balanced',
            holdings: [{ code: '600519', name: '贵州茅台', amount: '1000', cost_amount: '', yesterday_gain: '', holding_gain: '' }],
          }}
        />
      ),
    },
    { path: '/portfolios/:id', element: <p>组合详情页</p> },
  ])
  return render(
    <QueryClientProvider client={qc}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
}

describe('PortfolioForm Chinese name', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('clears the name when the code is edited', async () => {
    const user = userEvent.setup()
    renderNamedForm()
    const nameInput = screen.getByPlaceholderText('中文名') as HTMLInputElement
    expect(nameInput.value).toBe('贵州茅台')

    await user.type(screen.getByPlaceholderText('代码'), '7') // edit code -> name should clear
    expect((screen.getByPlaceholderText('中文名') as HTMLInputElement).value).toBe('')
  })

  it('submits the holding name to the API', async () => {
    const user = userEvent.setup()
    renderNamedForm()
    await user.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(createPortfolio).toHaveBeenCalled())
    const arg = vi.mocked(createPortfolio).mock.calls[0][0]
    expect(arg.holdings[0]).toMatchObject({ code: '600519', name: '贵州茅台', amount: 1000 })
  })
})

// 30 holdings is ~120 boxes typed off a brokerage app. A stray click on the
// sidebar, or a trackpad swipe back, used to discard all of it silently.
describe('PortfolioFormPage unsaved changes', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('lets an untouched form navigate away freely', async () => {
    const user = userEvent.setup()
    renderNewForm()
    await user.click(screen.getByRole('link', { name: '去资讯' }))
    expect(await screen.findByText('财经资讯页')).toBeInTheDocument()
  })

  it('holds the navigation and offers to stay', async () => {
    const user = userEvent.setup()
    renderNewForm()
    await user.type(screen.getByPlaceholderText('代码'), '510300')

    await user.click(screen.getByRole('link', { name: '去资讯' }))
    expect(await screen.findByText(/尚未保存/)).toBeInTheDocument()
    expect(screen.queryByText('财经资讯页')).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '留在此页' }))
    expect(screen.queryByText(/尚未保存/)).not.toBeInTheDocument()
    expect((screen.getByPlaceholderText('代码') as HTMLInputElement).value).toBe('510300')
  })

  it('lets the edits go once that is what the user chose', async () => {
    const user = userEvent.setup()
    renderNewForm()
    await user.type(screen.getByPlaceholderText('代码'), '510300')
    await user.click(screen.getByRole('link', { name: '去资讯' }))
    await user.click(await screen.findByRole('button', { name: '放弃修改离开' }))
    expect(await screen.findByText('财经资讯页')).toBeInTheDocument()
  })

  // Saving is the one navigation that must not be challenged — the edits are
  // no longer unsaved by the time it runs.
  it('does not challenge the redirect after a successful save', async () => {
    const user = userEvent.setup()
    renderNewForm()
    await user.type(screen.getByLabelText('名称'), 'P')
    await user.type(screen.getByPlaceholderText('代码'), '510300')
    await user.type(screen.getByPlaceholderText('金额'), '1000')
    await user.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText('组合详情页')).toBeInTheDocument()
  })

  it('asks the browser to confirm a refresh or a close', async () => {
    const user = userEvent.setup()
    renderNewForm()
    await user.type(screen.getByPlaceholderText('代码'), '510300')
    const event = new Event('beforeunload', { cancelable: true })
    window.dispatchEvent(event)
    expect(event.defaultPrevented).toBe(true)
  })
})

describe('PortfolioFormPage CSV import', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  function csvFile(text: string) {
    return new File([text], 'holdings.csv', { type: 'text/csv' })
  }

  it('replaces the holdings with the rows in the file', async () => {
    renderNewForm()
    const input = screen.getByLabelText('导入 CSV')
    fireEvent.change(input, {
      target: { files: [csvFile('code,name,amount,cost_amount\n600519,贵州茅台,1000,900\nAAPL,苹果,500,\n')] },
    })
    await waitFor(() => expect(screen.getAllByPlaceholderText('代码')).toHaveLength(2))
    expect((screen.getAllByPlaceholderText('代码')[0] as HTMLInputElement).value).toBe('600519')
    expect((screen.getAllByPlaceholderText('中文名')[0] as HTMLInputElement).value).toBe('贵州茅台')
    expect((screen.getAllByPlaceholderText('成本')[0] as HTMLInputElement).value).toBe('900')
  })

  it('reports a malformed file and changes nothing', async () => {
    renderNewForm()
    const before = screen.getAllByPlaceholderText('代码').length
    fireEvent.change(screen.getByLabelText('导入 CSV'), {
      target: { files: [csvFile('name,amount\n贵州茅台,1000\n')] },
    })
    expect(await screen.findByText(/缺少 code 列/)).toBeInTheDocument()
    expect(screen.getAllByPlaceholderText('代码')).toHaveLength(before)
  })
})

describe('PortfolioFormPage input limits', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('caps the text fields at what the API will accept', () => {
    renderNewForm()
    expect(screen.getByLabelText('名称')).toHaveAttribute('maxLength', '100')
    expect(screen.getByLabelText('描述')).toHaveAttribute('maxLength', '1000')
    expect(screen.getByPlaceholderText('代码')).toHaveAttribute('maxLength', '32')
    expect(screen.getByPlaceholderText('中文名')).toHaveAttribute('maxLength', '100')
  })
})

describe('PortfolioFormPage screenshot append', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // A data router, because the form guards unsaved edits with useBlocker.
  function renderWithHoldings(holdings: HoldingRow[]) {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const router = createMemoryRouter([
      {
        path: '/',
        element: (
          <PortfolioForm
            portfolioId="p1"
            isEdit
            initial={{ name: '核心组合', description: '', cash_amount: '0', risk_profile: 'balanced', holdings }}
          />
        ),
      },
      { path: '/portfolios/:id', element: <p>组合详情页</p> },
    ])
    return render(
      <QueryClientProvider client={qc}>
        <RouterProvider router={router} />
      </QueryClientProvider>,
    )
  }

  it('keeps the hand-typed cost and gains on rows it appends to', async () => {
    const user = userEvent.setup()
    renderWithHoldings([{
      code: '005827', name: '易方达蓝筹精选', amount: '10000',
      cost_amount: '9000', yesterday_gain: '20', holding_gain: '1000',
    }])

    await user.click(screen.getByRole('button', { name: '模拟追加导入' }))

    const codes = screen.getAllByPlaceholderText('代码') as HTMLInputElement[]
    expect(codes.map((i) => i.value)).toEqual(['005827', '110022'])
    expect((screen.getAllByPlaceholderText('中文名')[0] as HTMLInputElement).value).toBe('易方达蓝筹精选')
    expect((screen.getAllByPlaceholderText('成本')[0] as HTMLInputElement).value).toBe('9000')
    expect((screen.getAllByPlaceholderText('昨日收益')[0] as HTMLInputElement).value).toBe('20')
    expect((screen.getAllByPlaceholderText('持有收益')[0] as HTMLInputElement).value).toBe('1000')
    expect((screen.getAllByPlaceholderText('金额')[1] as HTMLInputElement).value).toBe('2000')
  })

  it('adds the imported amount onto a row with the same code, keeping its cost', async () => {
    const user = userEvent.setup()
    renderWithHoldings([{
      code: '110022', name: '易方达消费行业', amount: '500',
      cost_amount: '400', yesterday_gain: '', holding_gain: '100',
    }])

    await user.click(screen.getByRole('button', { name: '模拟追加导入' }))

    expect(screen.getAllByPlaceholderText('代码')).toHaveLength(1)
    expect((screen.getByPlaceholderText('金额') as HTMLInputElement).value).toBe('2500')
    expect((screen.getByPlaceholderText('成本') as HTMLInputElement).value).toBe('400')
    expect((screen.getByPlaceholderText('中文名') as HTMLInputElement).value).toBe('易方达消费行业')
  })

  it('leaves a half-filled row alone instead of dropping it', async () => {
    const user = userEvent.setup()
    renderWithHoldings([{ code: '005827', name: '', amount: '', cost_amount: '', yesterday_gain: '', holding_gain: '' }])

    await user.click(screen.getByRole('button', { name: '模拟追加导入' }))

    const codes = screen.getAllByPlaceholderText('代码') as HTMLInputElement[]
    expect(codes.map((i) => i.value)).toEqual(['005827', '110022'])
  })
})

describe('PortfolioFormPage cost from gain', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('offers the implied cost once amount and holding gain are in', async () => {
    const user = userEvent.setup()
    renderNewForm()
    await user.type(screen.getByPlaceholderText('金额'), '1200')
    await user.type(screen.getByPlaceholderText('持有收益'), '200')

    const fill = screen.getByRole('button', { name: /成本 1,000/ })
    await user.click(fill)
    expect((screen.getByPlaceholderText('成本') as HTMLInputElement).value).toBe('1000')
    // Offer disappears once it has been taken.
    expect(screen.queryByRole('button', { name: /成本 1,000/ })).toBeNull()
  })

  it('handles a loss, where cost is above the current amount', async () => {
    const user = userEvent.setup()
    renderNewForm()
    await user.type(screen.getByPlaceholderText('金额'), '800')
    await user.type(screen.getByPlaceholderText('持有收益'), '-200')
    await user.click(screen.getByRole('button', { name: /成本 1,000/ }))
    expect((screen.getByPlaceholderText('成本') as HTMLInputElement).value).toBe('1000')
  })

  it('stays out of the way when cost is already filled in', async () => {
    const user = userEvent.setup()
    renderNewForm()
    await user.type(screen.getByPlaceholderText('金额'), '1200')
    await user.type(screen.getByPlaceholderText('成本'), '999')
    await user.type(screen.getByPlaceholderText('持有收益'), '200')
    expect(screen.queryByRole('button', { name: /成本/ })).toBeNull()
  })
})

// A position that is exactly flat is a recorded number, not a blank box. The
// three optional fields all run through the same branch, so one row carrying
// 0 in each covers them — 0 is a value the form's own validator accepts (it
// only turns away a negative cost).
describe('PortfolioFormPage editing a holding whose gains are 0', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  const flatHolding = {
    id: 'p1',
    name: '核心组合',
    description: '',
    cash_amount: 0,
    risk_profile: 'balanced' as const,
    holdings: [{ code: '005827', name: '易方达蓝筹精选', amount: 10000, cost_amount: 0, yesterday_gain: 0, holding_gain: 0 }],
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  }

  function renderEditForm() {
    vi.mocked(getPortfolio).mockResolvedValue(flatHolding)
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const router = createMemoryRouter(
      [
        { path: '/portfolios/:id/edit', element: <PortfolioFormPage /> },
        { path: '/portfolios/:id', element: <p>组合详情页</p> },
      ],
      { initialEntries: ['/portfolios/p1/edit'] },
    )
    return render(
      <QueryClientProvider client={qc}>
        <RouterProvider router={router} />
      </QueryClientProvider>,
    )
  }

  it('shows the 0 in the box rather than an empty field', async () => {
    renderEditForm()
    expect(((await screen.findByPlaceholderText('成本')) as HTMLInputElement).value).toBe('0')
    expect((screen.getByPlaceholderText('昨日收益') as HTMLInputElement).value).toBe('0')
    expect((screen.getByPlaceholderText('持有收益') as HTMLInputElement).value).toBe('0')
  })

  // The PUT replaces the whole book, so a field missing from the body is a
  // field erased — a 「+0」 in the detail page turns into 「—」 after a save
  // that only meant to change the name.
  it('keeps the 0 in the PUT body when nothing was edited', async () => {
    const user = userEvent.setup()
    renderEditForm()
    await user.click(await screen.findByRole('button', { name: '保存' }))

    await waitFor(() => expect(updatePortfolio).toHaveBeenCalledTimes(1))
    expect(vi.mocked(updatePortfolio).mock.calls[0][1].holdings[0]).toEqual({
      code: '005827',
      name: '易方达蓝筹精选',
      amount: 10000,
      cost_amount: 0,
      yesterday_gain: 0,
      holding_gain: 0,
    })
  })
})
