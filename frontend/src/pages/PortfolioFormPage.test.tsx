import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { PortfolioFormPage, PortfolioForm } from './PortfolioFormPage'

vi.mock('@/components/PortfolioScreenshotImport', () => ({
  PortfolioScreenshotImport: () => <div data-testid="screenshot-import" />,
}))

vi.mock('@/lib/portfolio-api', () => ({
  createPortfolio: vi.fn().mockResolvedValue({ id: 'p1' }),
  getPortfolio: vi.fn(),
  updatePortfolio: vi.fn(),
}))

import { createPortfolio } from '@/lib/portfolio-api'

function renderNewForm() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={['/portfolios/new']}>
        <Routes>
          <Route path="/portfolios/new" element={<PortfolioFormPage />} />
        </Routes>
      </MemoryRouter>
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
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter>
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
      </MemoryRouter>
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
