import { describe, expect, it, afterEach } from 'vitest'
import { render, screen, cleanup, fireEvent } from '@testing-library/react'
import { RebalancePanel } from './RebalancePanel'
import { withMobileViewport } from '@/test/viewport'

const holdings = [
  { code: 'A', name: '甲基金', amount: 6000 },
  { code: 'B', name: '乙基金', amount: 4000 },
]

function open(props: Parameters<typeof RebalancePanel>[0] = { holdings }) {
  render(<RebalancePanel {...props} />)
  fireEvent.click(screen.getByRole('button', { name: /再平衡测算/ }))
}

describe('RebalancePanel', () => {
  afterEach(() => cleanup())

  it('starts collapsed and expands on click', () => {
    render(<RebalancePanel holdings={holdings} />)
    expect(screen.queryByLabelText('A 目标权重 %')).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /再平衡测算/ }))
    expect(screen.getByLabelText('A 目标权重 %')).toBeInTheDocument()
  })

  it('defaults targets to the current weights so every trade is zero', () => {
    open()
    expect(screen.getByLabelText('A 目标权重 %')).toHaveValue(60)
    expect(screen.getAllByText('0').length).toBe(2)
  })

  it('fills equal weights and shows the resulting buy and sell', () => {
    open()
    fireEvent.click(screen.getByRole('button', { name: '等权' }))
    expect(screen.getByLabelText('A 目标权重 %')).toHaveValue(50)
    expect(screen.getByText('-1,000')).toBeInTheDocument()
    expect(screen.getByText('+1,000')).toBeInTheDocument()
  })

  it('warns when the target weights do not add up to 100%', () => {
    open()
    fireEvent.change(screen.getByLabelText('A 目标权重 %'), { target: { value: '30' } })
    expect(screen.getByText(/合计 70.0%/)).toBeInTheDocument()
    expect(screen.getByText(/需为 100%/)).toBeInTheDocument()
  })

  it('deploys idle cash into the target amounts when asked', () => {
    render(<RebalancePanel holdings={holdings} cash={2000} />)
    fireEvent.click(screen.getByRole('button', { name: /再平衡测算/ }))
    fireEvent.click(screen.getByRole('button', { name: '等权' }))
    fireEvent.click(screen.getByLabelText('纳入现金 ¥2,000'))
    // 12,000 × 50% = 6,000 per leg
    expect(screen.getByText('+2,000')).toBeInTheDocument()
    expect(screen.getAllByText('0').length).toBe(1)
  })

  it('restores the current weights when reset', () => {
    open()
    fireEvent.click(screen.getByRole('button', { name: '等权' }))
    fireEvent.click(screen.getByRole('button', { name: '重置' }))
    expect(screen.getByLabelText('A 目标权重 %')).toHaveValue(60)
  })

  it('renders nothing for a book with fewer than two holdings', () => {
    const { container } = render(<RebalancePanel holdings={[{ code: 'A', amount: 100 }]} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('right-aligns the numeric columns so digits line up', () => {
    open({ holdings: [{ code: '600519', amount: 1000 }, { code: '110011', amount: 300000 }] })
    for (const text of ['1,000', '300,000']) {
      expect(screen.getByText(text).className, text).toMatch(/text-right/)
      expect(screen.getByText(text).className, text).toMatch(/tabular-nums/)
    }
    expect(screen.getByText('目标金额').closest('th')?.className).toMatch(/text-right/)
  })
})

describe('RebalancePanel remembered targets', () => {
  afterEach(() => {
    cleanup()
    window.localStorage.clear()
  })

  it('brings back the targets set for this portfolio', () => {
    const props = { holdings, portfolioId: 'p1' }
    const first = render(<RebalancePanel {...props} />)
    fireEvent.click(screen.getByRole('button', { name: /再平衡测算/ }))
    fireEvent.change(screen.getByLabelText('A 目标权重 %'), { target: { value: '70' } })
    fireEvent.change(screen.getByLabelText('B 目标权重 %'), { target: { value: '30' } })
    first.unmount()

    render(<RebalancePanel {...props} />)
    fireEvent.click(screen.getByRole('button', { name: /再平衡测算/ }))
    expect((screen.getByLabelText('A 目标权重 %') as HTMLInputElement).value).toBe('70')
    expect((screen.getByLabelText('B 目标权重 %') as HTMLInputElement).value).toBe('30')
  })

  it('keeps each portfolio separate', () => {
    const first = render(<RebalancePanel holdings={holdings} portfolioId="p1" />)
    fireEvent.click(screen.getByRole('button', { name: /再平衡测算/ }))
    fireEvent.change(screen.getByLabelText('A 目标权重 %'), { target: { value: '70' } })
    first.unmount()

    render(<RebalancePanel holdings={holdings} portfolioId="p2" />)
    fireEvent.click(screen.getByRole('button', { name: /再平衡测算/ }))
    // p2 falls back to its own current weights (6000/10000 = 60), not p1's 70.
    expect((screen.getByLabelText('A 目标权重 %') as HTMLInputElement).value).toBe('60')
  })

  it('still works without a portfolio id (quick analysis has no id)', () => {
    render(<RebalancePanel holdings={holdings} />)
    fireEvent.click(screen.getByRole('button', { name: /再平衡测算/ }))
    expect(screen.getByLabelText('A 目标权重 %')).toBeInTheDocument()
  })
})

describe('RebalancePanel targets vs a changed book', () => {
  const four = ['A', 'B', 'C', 'D'].map((code) => ({ code, amount: 2500 }))

  afterEach(() => {
    cleanup()
    window.localStorage.clear()
  })

  it('seeds a holding bought after the plan was saved instead of advising to dump it', () => {
    window.localStorage.setItem(
      'rebalance-targets:p1',
      JSON.stringify({ A: '33.33', B: '33.33', C: '33.34' }),
    )
    render(<RebalancePanel holdings={four} portfolioId="p1" />)
    fireEvent.click(screen.getByRole('button', { name: /再平衡测算/ }))

    expect(screen.getByLabelText('D 目标权重 %')).toHaveValue(25)
    expect(screen.getByText('新持仓尚未设定目标')).toBeInTheDocument()
    expect(screen.getByText(/合计 125.0%/)).toBeInTheDocument()
    expect(screen.getByText(/需为 100%/)).toBeInTheDocument()
  })

  it('realigns when the book changes while the panel is open', () => {
    const { rerender } = render(<RebalancePanel holdings={four.slice(0, 3)} portfolioId="p1" />)
    fireEvent.click(screen.getByRole('button', { name: /再平衡测算/ }))
    fireEvent.click(screen.getByRole('button', { name: '等权' }))
    expect(screen.queryByText('新持仓尚未设定目标')).not.toBeInTheDocument()

    rerender(<RebalancePanel holdings={four} portfolioId="p1" />)
    expect(screen.getByLabelText('D 目标权重 %')).toHaveValue(25)
    expect(screen.getByText(/需为 100%/)).toBeInTheDocument()
  })

  it('forgets the target of a holding that has been sold off', () => {
    window.localStorage.setItem(
      'rebalance-targets:p1',
      JSON.stringify({ A: '25', B: '25', C: '25', D: '25' }),
    )
    render(<RebalancePanel holdings={four.slice(0, 2).map((h) => ({ ...h, amount: 5000 }))} portfolioId="p1" />)
    fireEvent.click(screen.getByRole('button', { name: /再平衡测算/ }))

    expect(screen.queryByLabelText('C 目标权重 %')).not.toBeInTheDocument()
    expect(screen.getByText(/合计 50.0%/)).toBeInTheDocument()
  })

  describe('在手机上', () => {
    // Five columns at minWidth={480} put 目标金额 and 调整 — the two figures the
    // calculator exists to produce — off a 390px screen.
    it('换成列表行，目标输入框和调整额都在一屏里', async () => {
      await withMobileViewport(() => {
        open()
        expect(screen.queryByRole('table')).toBeNull()
        const input = screen.getByLabelText('A 目标权重 %')
        expect(input).toHaveValue(60)
        // The row still says where the money goes: 当前 → 目标金额.
        expect(screen.getByText(/当前 6,000 → 6,000/)).toBeInTheDocument()
      })
    })

    it('改一个目标权重，调整额跟着动', async () => {
      await withMobileViewport(() => {
        open()
        fireEvent.change(screen.getByLabelText('A 目标权重 %'), { target: { value: '50' } })
        // 10,000 × 50% = 5,000, i.e. sell 1,000 of A.
        expect(screen.getByText(/当前 6,000 → 5,000/)).toBeInTheDocument()
        expect(screen.getByText('-1,000')).toBeInTheDocument()
      })
    })
  })
})
