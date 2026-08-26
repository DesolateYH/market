import { describe, expect, it, afterEach, vi } from 'vitest'
import { render, screen, cleanup, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { OPEN_ASSISTANT } from '@/lib/assistant-open'
import { BottomNav } from './BottomNav'

afterEach(cleanup)

function renderAt(path: string) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <BottomNav />
    </MemoryRouter>,
  )
}

/** The tinted shape behind an active tab's glyph. */
function indicatorOf(label: string): HTMLElement {
  return within(screen.getByRole('link', { name: label })).getByTestId('tab-indicator')
}

describe('BottomNav', () => {
  it('marks the open route, and only it, as the current page', () => {
    renderAt('/portfolios')
    expect(screen.getByRole('link', { name: '组合' })).toHaveAttribute('aria-current', 'page')
    for (const other of ['仪表盘', '告警', '更多']) {
      expect(screen.getByRole('link', { name: other })).not.toHaveAttribute('aria-current')
    }
  })

  // `end` on '/' is what keeps this true: a prefix match lights the dashboard up
  // on every route in the app, and then the bar never tells you where you are.
  it('leaves the dashboard tab off while another route is open', () => {
    renderAt('/alerts')
    expect(screen.getByRole('link', { name: '仪表盘' })).not.toHaveAttribute('aria-current')
    expect(screen.getByRole('link', { name: '告警' })).toHaveAttribute('aria-current', 'page')
  })

  /**
   * The active tab is marked by a filled shape behind the glyph, not by the
   * glyph's colour alone.
   *
   * A 20px icon recoloured from grey to indigo is a few hundred tinted pixels at
   * the bottom edge of a screen whose subject is a column of numbers — at a
   * glance, and especially in sunlight, the bar reads as four identical icons.
   * The pill is the shape the eye finds first, and it is what makes the bar
   * legible without reading the labels.
   */
  it('puts a filled indicator behind the active glyph and none behind the others', () => {
    renderAt('/portfolios')
    // Class strings rather than geometry: jsdom applies no stylesheet, so there
    // is no computed background to measure. What can regress is the fill being
    // dropped back to a colour swap, and that is what this catches.
    expect(indicatorOf('组合').className).toMatch(/bg-primary/)
    expect(indicatorOf('告警').className).not.toMatch(/bg-primary/)
  })

  /**
   * The bar spans the whole width, so in landscape it spans the cutout too.
   *
   * Nothing locks the orientation, and a bar pinned to `inset-x-0` puts its first
   * tab under the camera and its last under the gesture bar the moment the phone
   * turns sideways. It already clears the bottom inset; the other two were being
   * computed and thrown away.
   */
  it('keeps its tabs clear of a landscape cutout', () => {
    renderAt('/')
    const bar = screen.getByRole('navigation', { name: '主导航' })
    expect(bar.className).toContain('var(--sa-left)')
    expect(bar.className).toContain('var(--sa-right)')
    expect(bar.className).toContain('var(--sa-bottom)')
  })

  it('opens the assistant from the raised button', async () => {
    const opened = vi.fn()
    window.addEventListener(OPEN_ASSISTANT, opened)
    renderAt('/')
    await userEvent.click(screen.getByRole('button', { name: 'AI 助手' }))
    window.removeEventListener(OPEN_ASSISTANT, opened)
    expect(opened).toHaveBeenCalledTimes(1)
  })
})
