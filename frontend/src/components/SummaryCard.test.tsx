import { describe, expect, it, afterEach } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import { SummaryCard } from './SummaryCard'
import type { PortfolioAnalysis } from '../types'

const analysis: PortfolioAnalysis = {
  report: '# 报告',
  summary: { total_amount: 3000, holdings_count: 1 },
  holdings: [],
  warnings: ['行情数据可能延迟'],
  data_sources: ['eastmoney'],
  source_results: [],
  generated_at: '2026-07-01T00:00:00Z',
}

describe('SummaryCard', () => {
  afterEach(() => cleanup())

  it('renders total amount and warnings', () => {
    render(<SummaryCard analysis={analysis} />)
    expect(screen.getByText('总持仓金额')).toBeInTheDocument()
    expect(screen.getByText('行情数据可能延迟')).toBeInTheDocument()
  })

  it('warning banner carries a dark-mode variant so it stays readable in dark theme', () => {
    render(<SummaryCard analysis={analysis} />)
    const banner = screen.getByText('行情数据可能延迟').parentElement!
    expect(banner.className).toMatch(/dark:/)
  })
})
