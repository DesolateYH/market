import { describe, expect, it } from 'vitest'
import { chartAxisProps, chartTooltipProps, chartGridStroke } from './chart-theme'

// recharts' DefaultTooltipContent hardcodes backgroundColor '#fff' and gives
// the label row no colour, so it inherits the card's foreground — white on
// white in dark mode, with the date line simply invisible. Axis ticks default
// to '#666'. Nothing here may be a fixed colour.
const isToken = (v: unknown) => typeof v === 'string' && v.includes('hsl(var(--')

describe('chart theme', () => {
  it('paints the tooltip from theme tokens, not fixed colours', () => {
    expect(isToken(chartTooltipProps.contentStyle.background)).toBe(true)
    expect(isToken(chartTooltipProps.contentStyle.border)).toBe(true)
    expect(isToken(chartTooltipProps.labelStyle.color)).toBe(true)
    expect(isToken(chartTooltipProps.itemStyle.color)).toBe(true)
  })

  it('gives axis ticks a themed fill so they are not stuck at #666', () => {
    expect(isToken(chartAxisProps.tick.fill)).toBe(true)
    expect(isToken(chartAxisProps.stroke)).toBe(true)
    expect(chartAxisProps.tick.fontSize).toBe(11)
  })

  it('shares the grid stroke the charts were already using', () => {
    expect(isToken(chartGridStroke)).toBe(true)
  })

  // recharts defaults this to 5px, which on a 350px phone chart prints every
  // date in a 90-day series on top of the next. It decides per render from the
  // width it has, so one number thins a phone axis and leaves a desktop one
  // alone — the reason this is not behind a breakpoint.
  it('leaves enough room between date ticks to read one', () => {
    expect(chartAxisProps.minTickGap).toBeGreaterThanOrEqual(24)
  })
})
