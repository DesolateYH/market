import { afterEach, describe, expect, it } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import { ListSection } from './ListSection'

afterEach(() => cleanup())

describe('ListSection', () => {
  it('渲染标题和行', () => {
    render(
      <ListSection title="持仓">
        {[<div key="a">易方达蓝筹</div>]}
      </ListSection>,
    )
    expect(screen.getByRole('heading', { name: '持仓' })).toBeInTheDocument()
    expect(screen.getByText('易方达蓝筹')).toBeInTheDocument()
  })

  /**
   * A list with nothing in it is not a list.
   *
   * The row container carries `border-y`, so an empty array still painted two
   * hairlines the width of the screen with nothing between them — and the phone
   * branch of six pages renders this next to, not instead of, the page's own
   * loading / error / empty state. On `/alerts` with no rules the reader got the
   * 「还没有告警规则」 card and then, under it, an empty 2px box.
   *
   * It only showed up on a phone: the desktop branch maps the same rows into a
   * grid, which is invisible when it has no children.
   */
  it('零行时什么都不渲染', () => {
    const { container } = render(<ListSection title="告警规则">{[]}</ListSection>)
    expect(container).toBeEmptyDOMElement()
  })

  // `{cond && <Row/>}` is the other way a caller arrives with nothing to show.
  it('条件行全部为假时也不渲染', () => {
    const show = false
    const { container } = render(<ListSection>{show && <div>行</div>}</ListSection>)
    expect(container).toBeEmptyDOMElement()
  })

  // A single node is a list of one, not "nothing".
  it('单个非数组子节点照常渲染', () => {
    render(<ListSection><div>一行</div></ListSection>)
    expect(screen.getByText('一行')).toBeInTheDocument()
  })
})
