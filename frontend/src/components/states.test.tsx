import { describe, expect, it, vi, afterEach } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { EmptyState, ErrorState, PageHeader } from './states'

afterEach(() => cleanup())

describe('states', () => {
  it('EmptyState shows title and hint', () => {
    render(<EmptyState title="暂无组合" hint="点击右上角新建" />)
    expect(screen.getByText('暂无组合')).toBeInTheDocument()
    expect(screen.getByText('点击右上角新建')).toBeInTheDocument()
  })

  it('ErrorState calls onRetry', async () => {
    const user = userEvent.setup()
    const onRetry = vi.fn()
    render(<ErrorState onRetry={onRetry} />)
    await user.click(screen.getByRole('button', { name: '重试' }))
    expect(onRetry).toHaveBeenCalledOnce()
  })

  it('PageHeader renders title and actions', () => {
    render(<PageHeader title="仪表盘" actions={<button>act</button>} />)
    expect(screen.getByText('仪表盘')).toBeInTheDocument()
    expect(screen.getByText('act')).toBeInTheDocument()
  })
})
