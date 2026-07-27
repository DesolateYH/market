import { describe, expect, it } from 'vitest'
import { diffHoldings } from './holdings-diff'

describe('diffHoldings', () => {
  it('reports added, removed and resized positions', () => {
    const rows = diffHoldings(
      [
        { code: 'KEEP', name: '不动', amount: 1000 },
        { code: 'GROW', name: '加仓', amount: 1000 },
        { code: 'GONE', name: '清仓', amount: 500 },
      ],
      [
        { code: 'KEEP', name: '不动', amount: 1000 },
        { code: 'GROW', name: '加仓', amount: 2500 },
        { code: 'NEW', name: '新建', amount: 800 },
      ],
    )
    expect(rows).toEqual([
      { code: 'GROW', name: '加仓', prev: 1000, curr: 2500, delta: 1500 },
      { code: 'NEW', name: '新建', prev: 0, curr: 800, delta: 800 },
      { code: 'GONE', name: '清仓', prev: 500, curr: 0, delta: -500 },
    ])
  })

  it('leaves out unchanged positions', () => {
    const rows = diffHoldings(
      [{ code: 'SAME', name: 'x', amount: 100 }],
      [{ code: 'SAME', name: 'x', amount: 100 }],
    )
    expect(rows).toEqual([])
  })

  it('sorts by the size of the move, biggest first', () => {
    const rows = diffHoldings(
      [{ code: 'A', amount: 100 }, { code: 'B', amount: 100 }],
      [{ code: 'A', amount: 150 }, { code: 'B', amount: 0 }],
    )
    expect(rows.map((r) => r.code)).toEqual(['B', 'A'])
  })

  it('prefers the current name and falls back to the previous one', () => {
    const rows = diffHoldings(
      [{ code: 'X', name: '旧名', amount: 100 }],
      [{ code: 'X', name: '', amount: 200 }],
    )
    expect(rows[0].name).toBe('旧名')
  })

  it('handles an empty previous run as all-new', () => {
    const rows = diffHoldings([], [{ code: 'A', name: 'A', amount: 100 }])
    expect(rows).toEqual([{ code: 'A', name: 'A', prev: 0, curr: 100, delta: 100 }])
  })
})
