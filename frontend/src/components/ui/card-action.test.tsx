import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { CardAction } from './card-action'

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('CardAction', () => {
  /**
   * On the dashboard there are ten of these and each one is the only exit from
   * the card it closes, so the least reachable control on the phone screen was
   * also the only one.
   */
  it('手机上整行 44px，桌面上还是 12px 的行内链接', () => {
    render(<MemoryRouter><CardAction to="/reports">报表中心 →</CardAction></MemoryRouter>)
    const link = screen.getByRole('link', { name: '报表中心 →' })
    expect(link.className).toContain('max-md:min-h-11')
    expect(link.className).toContain('max-md:w-full')
    // The text size only grows on a phone; a desktop card keeps its 12px.
    expect(link.className).toContain('text-xs')
    expect(link.className).toContain('max-md:text-sm')
  })

  it('给 onClick 时是按钮，给 href 时是外链', () => {
    const onClick = vi.fn()
    render(<CardAction onClick={onClick}>下载</CardAction>)
    fireEvent.click(screen.getByRole('button', { name: '下载' }))
    expect(onClick).toHaveBeenCalled()

    cleanup()
    render(<CardAction href="https://example.com">原文</CardAction>)
    const external = screen.getByRole('link', { name: '原文' })
    expect(external).toHaveAttribute('target', '_blank')
    expect(external).toHaveAttribute('rel', 'noreferrer')
  })

  // 下载 sits inside a justify-between row, where a full-width target would push
  // the timestamp beside it out of the row.
  it('调用方可以收回整宽', () => {
    render(<CardAction className="max-md:w-auto" onClick={() => {}}>下载</CardAction>)
    expect(screen.getByRole('button', { name: '下载' }).className).toContain('max-md:w-auto')
  })
})
