import { describe, expect, it, afterEach } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import { AssetTrendCard } from './AssetTrendCard'
import type { DashAssetPoint } from '@/lib/dashboard-api'

const points: DashAssetPoint[] = [
  { date: '2026-03-02', value: 100000, portfolio_count: 2 },
  { date: '2026-03-03', value: 104000, portfolio_count: 2 },
  { date: '2026-03-04', value: 102000, portfolio_count: 2 },
]

describe('AssetTrendCard', () => {
  afterEach(cleanup)

  it('renders nothing below two days, where there is no trend to show', () => {
    const { container } = render(<AssetTrendCard points={points.slice(0, 1)} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('renders nothing when the account has no snapshots yet', () => {
    const { container } = render(<AssetTrendCard points={undefined} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('shows the change over the window and the latest total', () => {
    render(<AssetTrendCard points={points} />)
    expect(screen.getByText('总资产走势')).toBeInTheDocument()
    // 100000 -> 102000 over the window.
    expect(screen.getByText('+2.00%')).toBeInTheDocument()
    expect(screen.getByText(/¥102,000/)).toBeInTheDocument()
    expect(screen.getByText(/最近 3 个交易日/)).toBeInTheDocument()
  })

  it('warns that the change includes money added, not just market moves', () => {
    render(<AssetTrendCard points={[
      { date: '2026-03-02', value: 100000, portfolio_count: 1 },
      { date: '2026-03-03', value: 200000, portfolio_count: 2 },
    ]} />)
    expect(screen.getByText(/含新增组合/)).toBeInTheDocument()
  })

  it('does not warn when the same portfolios were tracked throughout', () => {
    render(<AssetTrendCard points={points} />)
    expect(screen.queryByText(/含新增组合/)).not.toBeInTheDocument()
  })
})
