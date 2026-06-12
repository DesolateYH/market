import { afterEach, describe, expect, it } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'

import { ReportPanel } from './ReportPanel'

describe('ReportPanel', () => {
  afterEach(() => cleanup())

  it('shows the placeholder when idle without a report', () => {
    render(<ReportPanel report="" isAnalyzing={false} />)
    expect(screen.getByText(/分析报告会显示在这里/)).toBeTruthy()
  })

  it('shows a generic spinner before the first progress event', () => {
    render(<ReportPanel report="" isAnalyzing progress={null} />)
    expect(screen.getByText(/正在准备分析/)).toBeTruthy()
  })

  it('renders the stage checklist with done, active and pending states', () => {
    render(
      <ReportPanel
        report=""
        isAnalyzing
        progress={{ stage: 'sources', message: '收集资讯源' }}
      />,
    )
    expect(screen.getByTestId('stage-quotes').dataset.state).toBe('done')
    expect(screen.getByTestId('stage-sources').dataset.state).toBe('active')
    expect(screen.getByTestId('stage-ai').dataset.state).toBe('pending')
  })

  it('shows the per-holding counter while fetching quotes', () => {
    render(
      <ReportPanel
        report=""
        isAnalyzing
        progress={{ stage: 'quotes', message: '获取行情 AAPL (2/5)', current: 2, total: 5 }}
      />,
    )
    expect(screen.getByTestId('stage-quotes').dataset.state).toBe('active')
    expect(screen.getByText(/获取行情 AAPL \(2\/5\)/)).toBeTruthy()
  })

  it('renders the report when done', () => {
    render(<ReportPanel report="# 标题" isAnalyzing={false} />)
    expect(screen.getByText('标题')).toBeTruthy()
  })
})
