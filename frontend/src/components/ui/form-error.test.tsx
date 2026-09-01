import { afterEach, describe, expect, it } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import { FormError } from './form-error'

afterEach(() => cleanup())

describe('FormError', () => {
  /**
   * The region exists before it has anything to say. This is the whole point of
   * the primitive: assistive technology watches regions that are already in the
   * document, so one that appears together with its text is announced by
   * nothing — which is what twelve hand-written error lines were doing.
   */
  it('is already in the document while there is nothing wrong', () => {
    const { container } = render(<FormError />)
    const region = container.querySelector('[role="alert"]')
    expect(region).not.toBeNull()
    expect(region?.textContent).toBe('')
  })

  it('says what went wrong when there is something to say', () => {
    render(<FormError error="至少添加一个持仓" />)
    expect(screen.getByRole('alert').textContent).toBe('至少添加一个持仓')
  })

  /**
   * Assertive rather than the polite live region FormStatus uses: this answers a
   * button the reader has just pressed, and by the time a polite queue drains
   * they have moved on believing it saved.
   */
  it('interrupts, because it is the answer to something the reader just did', () => {
    render(<FormError error="保存失败" />)
    expect(screen.getByRole('alert').getAttribute('aria-live')).toBeNull()
  })

  // An empty placeholder must not take a line's worth of space in the layout.
  it('collapses when empty', () => {
    const { container } = render(<FormError error="" />)
    expect(container.querySelector('[role="alert"]')?.className).toContain('empty:hidden')
  })

  // Size and spacing stay the caller's: the proposal card runs at text-xs, the
  // holdings editor needs its own top margin.
  it('lets the caller restyle the line without skipping the region', () => {
    const { container } = render(<FormError error="x" className="mt-3 text-xs" />)
    const className = container.querySelector('[role="alert"]')?.className ?? ''
    expect(className).toContain('mt-3')
    expect(className).toContain('text-xs')
  })
})
