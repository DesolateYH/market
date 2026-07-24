import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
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
