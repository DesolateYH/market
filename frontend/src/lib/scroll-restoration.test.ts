import { describe, expect, it } from 'vitest'
import { scrollRestorationKey } from './scroll-restoration'

describe('scrollRestorationKey', () => {
  // The tab of the portfolio workbench and the filters of the news page are
  // search parameters on one pathname. Filing them apart is what makes changing
  // one jump to the top of a page the reader was already inside.
  it('does not treat a search-parameter change as a different page', () => {
    const overview = scrollRestorationKey({ pathname: '/portfolios/p1', search: '?tab=overview' })
    const trades = scrollRestorationKey({ pathname: '/portfolios/p1', search: '?tab=trades' })
    expect(trades).toBe(overview)
  })

  // Two portfolios are two pages, and the second must open at its own top rather
  // than wherever the reader had got to in the first.
  it('files different paths apart', () => {
    expect(scrollRestorationKey({ pathname: '/portfolios/p1' }))
      .not.toBe(scrollRestorationKey({ pathname: '/portfolios/p2' }))
  })

  // The hash is where an in-page anchor lives; sharing a key with the plain page
  // is what lets the browser keep the position it just jumped to.
  it('ignores the hash', () => {
    expect(scrollRestorationKey({ pathname: '/settings', hash: '#ai' }))
      .toBe(scrollRestorationKey({ pathname: '/settings' }))
  })
})
