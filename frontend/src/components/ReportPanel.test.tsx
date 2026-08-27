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

  // A run takes tens of seconds; without a live region a screen reader user
  // hears nothing at all between pressing the button and the report landing.
  it('announces the stage checklist and each stage state to screen readers', () => {
    render(
      <ReportPanel
        report=""
        isAnalyzing
        progress={{ stage: 'sources', message: '收集资讯源' }}
      />,
    )
    const live = screen.getByRole('status')
    expect(live).toHaveAttribute('aria-live', 'polite')
    expect(live).toHaveAttribute('aria-atomic', 'true')
    expect(screen.getByTestId('stage-quotes')).toHaveTextContent('已完成：获取行情')
    expect(screen.getByTestId('stage-sources')).toHaveTextContent('进行中：收集资讯')
    expect(screen.getByTestId('stage-ai')).toHaveTextContent('等待中：AI 生成报告')
  })

  it('marks the panel busy only while the analysis is running', () => {
    const { rerender } = render(<ReportPanel report="" isAnalyzing progress={null} />)
    expect(screen.getByRole('region', { name: 'AI 分析报告' })).toHaveAttribute('aria-busy', 'true')
    rerender(<ReportPanel report="# 标题" isAnalyzing={false} />)
    expect(screen.getByRole('region', { name: 'AI 分析报告' })).toHaveAttribute('aria-busy', 'false')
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

  // The reader wants the call and the numbers behind it; the four sections
  // under the headings are for when they want to dig.
  it('shows the lead-in and folds every section', () => {
    const md = ['科技链占 42%，是最大的单一风险。', '', '- 阀值 30%', '', '## 主要风险', '', '回撤风险很大。'].join('\n')
    render(<ReportPanel report={md} isAnalyzing={false} />)
    expect(screen.getByText(/最大的单一风险/)).toBeVisible()
    expect(screen.getByText('阀值 30%')).toBeVisible()
    expect(screen.getByText('主要风险')).toBeVisible()
    expect(screen.getByText('回撤风险很大。')).not.toBeVisible()
  })

  it('reveals a section body once its heading is opened', () => {
    const md = ['结论。', '', '## 主要风险', '', '回撤风险很大。'].join('\n')
    render(<ReportPanel report={md} isAnalyzing={false} />)
    const details = screen.getByText('主要风险').closest('details')!
    details.open = true
    expect(screen.getByText('回撤风险很大。')).toBeVisible()
  })

  // Reports generated before the lead-in was asked for open straight into a
  // heading. They get no conclusion line — there isn't one — and fold as usual.
  it('folds an older report that has no lead-in', () => {
    const md = ['## 当前持仓结构与集中度', '', '持仓集中在科技。', '', '## 主要风险', '', '回撤风险。'].join('\n')
    render(<ReportPanel report={md} isAnalyzing={false} />)
    expect(screen.getByText('当前持仓结构与集中度')).toBeVisible()
    expect(screen.getByText('主要风险')).toBeVisible()
    expect(screen.getByText('持仓集中在科技。')).not.toBeVisible()
  })

  // The fallback: a model that ignored the format must not have its report
  // hidden behind folds that were never created.
  it('shows a report with no headings in full', () => {
    render(<ReportPanel report="一段没有任何标题的报告。" isAnalyzing={false} />)
    expect(screen.getByText('一段没有任何标题的报告。')).toBeVisible()
  })

  it('copies the whole report, disclaimer included, whatever is folded', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
    const md = ['结论。', '', '## 主要风险', '', '回撤风险很大。'].join('\n')
    render(<ReportPanel report={md} isAnalyzing={false} />)
    fireEvent.click(screen.getByRole('button', { name: /复制/ }))
    await waitFor(() => {
      const copied = writeText.mock.calls[0][0] as string
      expect(copied).toContain('## 主要风险')
      expect(copied).toContain('回撤风险很大。')
      expect(copied).toContain('不构成投资建议')
    })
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
