import { describe, expect, it, afterEach } from 'vitest'
import { render, screen, cleanup, fireEvent } from '@testing-library/react'
import { RebalancePanel } from './RebalancePanel'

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
