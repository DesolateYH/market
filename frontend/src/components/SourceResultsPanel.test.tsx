import { afterEach, describe, expect, it } from 'vitest'
import { cleanup, render, screen, within } from '@testing-library/react'
import { SourceResultsPanel } from './SourceResultsPanel'
import type { SourceResult } from '../types'

const result = (over: Partial<SourceResult> = {}): SourceResult =>
  ({ id: 's1', name: '新浪财经', type: 'rss', status: 'success', ...over }) as SourceResult

describe('SourceResultsPanel', () => {
  afterEach(cleanup)

  it('renders nothing when the analysis used no sources', () => {
    const { container } = render(<SourceResultsPanel sourceResults={[]} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('labels each status in Chinese', () => {
    render(
      <SourceResultsPanel
        sourceResults={[
          result({ id: 'a', name: 'A', status: 'success' }),
          result({ id: 'b', name: 'B', status: 'skipped' }),
          result({ id: 'c', name: 'C', status: 'failed' }),
        ]}
      />,
    )
    expect(screen.getByText('成功')).toBeInTheDocument()
    expect(screen.getByText('跳过')).toBeInTheDocument()
    expect(screen.getByText('失败')).toBeInTheDocument()
  })

  it('shows why a source failed — the reason is the point of the panel', () => {
    render(<SourceResultsPanel sourceResults={[result({ status: 'failed', error: '连接超时' })]} />)
    expect(screen.getByText('连接超时')).toBeInTheDocument()
  })

  it('links out to the source and opens it safely in a new tab', () => {
    render(<SourceResultsPanel sourceResults={[result({ url: 'https://example.com/feed' })]} />)
    const link = screen.getByRole('link', { name: 'https://example.com/feed' })
    expect(link).toHaveAttribute('target', '_blank')
    expect(link).toHaveAttribute('rel', expect.stringContaining('noreferrer'))
  })

  it('omits the summary, error and link rows when there is nothing to say', () => {
    render(<SourceResultsPanel sourceResults={[result()]} />)
    expect(screen.queryByRole('link')).toBeNull()
    const card = screen.getByText('新浪财经').closest<HTMLElement>('div.rounded-md')!
    expect(within(card).queryByText(/连接|超时/)).toBeNull()
  })

  it('keeps the same source listed once per status it reported', () => {
    render(
      <SourceResultsPanel
        sourceResults={[
          result({ id: 'dup', name: '同一源', status: 'success' }),
          result({ id: 'dup', name: '同一源', status: 'failed' }),
        ]}
      />,
    )
    expect(screen.getAllByText('同一源')).toHaveLength(2)
  })
})
