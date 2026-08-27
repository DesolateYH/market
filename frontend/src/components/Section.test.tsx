import { afterEach, describe, expect, it } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import { Section } from './Section'
import { withMobileViewport } from '@/test/viewport'

afterEach(cleanup)

/**
 * Class strings rather than geometry: jsdom applies no stylesheet, so there is
 * nothing to measure. What can regress is the desktop half quietly changing on
 * the way through a phone refactor — this component replaced hand-written Cards
 * that had tuned their own headers, and reproducing them exactly is the whole
 * reason it takes `headerClassName` and `titleClassName`.
 */
describe('Section', () => {
  it('is a Card with a heading on a desktop', () => {
    render(<Section title="按年份（3）">内容</Section>)
    const heading = screen.getByRole('heading', { name: '按年份（3）' })
    // CardTitle is an h2, so the page keeps an outline a screen reader can list.
    expect(heading.tagName).toBe('H2')
    expect(screen.getByText('内容')).toBeInTheDocument()
  })

  it('reproduces the header a hand-written Card had tuned', () => {
    render(
      <Section title="按标的（5）" titleClassName="text-base" headerClassName="pb-2 flex-wrap" action={<button type="button">回填</button>}>
        内容
      </Section>,
    )
    const header = screen.getByRole('heading', { name: '按标的（5）' }).parentElement!
    expect(header.className).toContain('pb-2')
    expect(header.className).toContain('flex-wrap')
    // The action row is only turned on when there is an action to put in it.
    expect(header.className).toContain('flex-row')
    expect(screen.getByRole('heading', { name: '按标的（5）' }).className).toContain('text-base')
  })

  it('leaves the header alone when there is no action', () => {
    render(<Section title="行情">内容</Section>)
    expect(screen.getByRole('heading', { name: '行情' }).parentElement!.className).not.toContain('flex-row')
  })

  // On a phone the box goes away so the lists inside can go full bleed — a
  // ListSection's `-mx-4` is measured against the shell's padding, not a card's.
  it('drops the box on a phone and keeps the title as a label', async () => {
    await withMobileViewport(() => {
      const { container } = render(<Section title="持仓">内容</Section>)
      expect(container.querySelector('section')).not.toBeNull()
      expect(screen.getByRole('heading', { name: '持仓' }).tagName).toBe('H2')
      // No Card: nothing carries the card's border/shadow pair.
      expect(container.querySelector('.shadow-xs')).toBeNull()
    })
  })

  it('still shows the action on a phone', async () => {
    await withMobileViewport(() => {
      render(<Section title="持仓" action={<button type="button">回填</button>}>内容</Section>)
      expect(screen.getByRole('button', { name: '回填' })).toBeInTheDocument()
    })
  })
})
