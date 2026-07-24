import { describe, expect, it } from 'vitest'
import { gainLossClass } from './gain-loss'

// 红涨绿跌: positive gains are red (up), losses are green (down).
describe('gainLossClass', () => {
  it('maps a positive value to the up (red) token', () => {
    expect(gainLossClass(1.2)).toBe('text-up')
  })
  it('maps a negative value to the down (green) token', () => {
    expect(gainLossClass(-0.5)).toBe('text-down')
  })
  it('maps zero to the muted token', () => {
    expect(gainLossClass(0)).toBe('text-muted-foreground')
  })
})
