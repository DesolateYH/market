import { afterEach, describe, expect, it } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import { Delta } from './Delta'
import { gainLossClass } from '@/lib/gain-loss'

afterEach(() => cleanup())

describe('gainLossClass (红涨绿跌)', () => {
  it('positive → up (red) token class', () => { expect(gainLossClass(1.2)).toBe('text-up') })
  it('negative → down (green) token class', () => { expect(gainLossClass(-0.5)).toBe('text-down') })
  it('zero → muted', () => { expect(gainLossClass(0)).toBe('text-muted-foreground') })
})

describe('Delta', () => {
  it('formats a positive percent with + sign and up color', () => {
    render(<Delta value={2.3} percent />)
    const el = screen.getByText('+2.30%')
    expect(el.className).toContain('text-up')
  })
  it('formats a negative percent with down color', () => {
    render(<Delta value={-4.1} percent />)
    expect(screen.getByText('-4.10%').className).toContain('text-down')
  })
  it('renders plain numbers when not percent', () => {
    render(<Delta value={131350} />)
    expect(screen.getByText('+131,350')).toBeInTheDocument()
  })
})
