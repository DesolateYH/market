import { afterEach, describe, expect, it } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import { FilterRow } from './filter-row'
import { FilterChip } from './toggle'

afterEach(() => cleanup())

describe('FilterRow', () => {
  /**
   * 范围 / 来源 / 分类 stacked, each wrapping to two or three lines of 44px pills,
   * put 300px of filters above the first article on a 390px screen.
   */
  it('手机上不换行、横向滚动，并且通栏', () => {
    render(
      <FilterRow label="来源">
        <FilterChip active onClick={() => {}}>全部</FilterChip>
      </FilterRow>,
    )
    const row = screen.getByText('来源').parentElement!
    expect(row.className).toContain('max-md:overflow-x-auto')
    // -mx-4 cancels exactly the shell's own px-4, so the swipe starts at the
    // screen edge; px-4 puts the first chip back where the text column is.
    expect(row.className).toContain('max-md:-mx-4')
    expect(row.className).toContain('max-md:px-4')
    // Wrapping is still right on a desktop, where a row of pills costs a line.
    expect(row.className).toContain('md:flex-wrap')
  })

  it('没有标签时不留一个空的 span', () => {
    render(<FilterRow><FilterChip active onClick={() => {}}>全部</FilterChip></FilterRow>)
    const row = screen.getByRole('button', { name: '全部' }).parentElement!
    expect(row.children).toHaveLength(1)
  })
})
