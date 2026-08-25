import { describe, expect, it, vi, afterEach } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { ListRow } from './ListRow'

afterEach(cleanup)

describe('ListRow', () => {
  it('reads as name, identifier, figure, change', () => {
    render(
      <MemoryRouter>
        <ListRow title="沪深300ETF" subtitle="510300 · 12,000份" value="¥42,300" meta="+3.2%" />
      </MemoryRouter>,
    )
    expect(screen.getByText('沪深300ETF')).toBeInTheDocument()
    expect(screen.getByText('510300 · 12,000份')).toBeInTheDocument()
    expect(screen.getByText('¥42,300')).toBeInTheDocument()
    expect(screen.getByText('+3.2%')).toBeInTheDocument()
  })

  // A row is where the reader taps to see the fields it had no room for, so the
  // whole row is the target — not a link buried in the name.
  it('makes the whole row the link when given a destination', () => {
    render(
      <MemoryRouter>
        <ListRow title="沪深300ETF" to="/portfolios/p1" />
      </MemoryRouter>,
    )
    expect(screen.getByRole('link', { name: /沪深300ETF/ })).toHaveAttribute('href', '/portfolios/p1')
  })

  it('is a button when given a handler instead', async () => {
    const onClick = vi.fn()
    const user = userEvent.setup()
    render(
      <MemoryRouter>
        <ListRow title="中概互联" onClick={onClick} />
      </MemoryRouter>,
    )
    await user.click(screen.getByRole('button', { name: /中概互联/ }))
    expect(onClick).toHaveBeenCalled()
  })

  // Rows that only display are not interactive, so they must not announce
  // themselves as something to press.
  it('stays inert with neither', () => {
    render(
      <MemoryRouter>
        <ListRow title="现金" value="¥8,000" />
      </MemoryRouter>,
    )
    expect(screen.queryByRole('link')).toBeNull()
    expect(screen.queryByRole('button')).toBeNull()
  })

  // Two lines of one fund's name read as two funds.
  it('truncates the name rather than wrapping it', () => {
    render(
      <MemoryRouter>
        <ListRow title="一个非常非常长的基金名称需要被截断处理" />
      </MemoryRouter>,
    )
    expect(screen.getByText('一个非常非常长的基金名称需要被截断处理').className).toContain('truncate')
  })
})
