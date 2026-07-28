import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'

import { ReportPanel } from './ReportPanel'

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }))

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

  it('renders a GFM pipe table as a real <table>, not raw markdown', () => {
    const md = ['| 代码 | 名称 |', '|------|------|', '| 111 | 测试 |'].join('\n')
    render(<ReportPanel report={md} isAnalyzing={false} />)
    expect(screen.getByRole('table')).toBeTruthy()
    expect(screen.getByRole('columnheader', { name: '代码' })).toBeTruthy()
    expect(screen.getByRole('cell', { name: '111' })).toBeTruthy()
  })

  it('copies the report markdown to the clipboard', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
    render(<ReportPanel report="# 报告内容" isAnalyzing={false} />)
    fireEvent.click(screen.getByRole('button', { name: /复制/ }))
    await waitFor(() => expect(writeText).toHaveBeenCalledWith('# 报告内容'))
  })

  it('hides copy/download while analyzing and when there is no report', () => {
    const { rerender } = render(<ReportPanel report="" isAnalyzing progress={null} />)
    expect(screen.queryByRole('button', { name: /复制/ })).toBeNull()
    rerender(<ReportPanel report="" isAnalyzing={false} />)
    expect(screen.queryByRole('button', { name: /复制/ })).toBeNull()
  })

  it('carries a disclaimer beneath a finished report', () => {
    render(<ReportPanel report={'# 分析\n\n建议增持贵州茅台。'} isAnalyzing={false} />)
    expect(screen.getByText(/仅供参考，不构成投资建议/)).toBeInTheDocument()
  })

  it('does not show the disclaimer while there is no report yet', () => {
    render(<ReportPanel report="" isAnalyzing={false} />)
    expect(screen.queryByText(/不构成投资建议/)).toBeNull()
  })
})
