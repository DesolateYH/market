import { describe, expect, it } from 'vitest'
import config from './tailwind.config.js'

describe('tailwind config', () => {
  it('exposes finance up/down semantic colors', () => {
    const colors = (config.theme?.extend?.colors ?? {}) as Record<string, unknown>
    expect(colors.up).toBe('hsl(var(--up))')
    expect(colors.down).toBe('hsl(var(--down))')
  })
})
