import { describe, expect, it, afterEach } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import { ListSkeleton } from './ListSkeleton'

afterEach(cleanup)

describe('ListSkeleton', () => {
  /**
   * The wait has the shape of what arrives.
   *
   * A single grey slab that becomes eight rows moves everything below it the
   * moment the request lands, and on a phone "everything below it" is the rest
   * of the screen. Four placeholder rows in the row's own proportions — name and
   * identifier left, figure and change right — land where the real rows land.
   */
  it('lays out one placeholder per row, in the proportions of a real row', () => {
    const { container } = render(<ListSkeleton rows={4} />)
    // Four fields per row: title, subtitle, value, meta.
    expect(container.querySelectorAll('.animate-pulse')).toHaveLength(16)
  })

  /**
   * One announcement, not one per box.
   *
   * The repo's convention (see ui/skeleton) is that a group carries its own
   * `role="status"` and the boxes inside it are decorative — otherwise a screen
   * reader hears 「加载中」 sixteen times for one list.
   */
  it('announces the wait once for the whole list', () => {
    render(<ListSkeleton rows={4} label="正在加载组合" />)
    const statuses = screen.getAllByRole('status')
    expect(statuses).toHaveLength(1)
    expect(statuses[0]).toHaveTextContent('正在加载组合')
  })
})
