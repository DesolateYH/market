/**
 * Shared recharts styling, so charts follow the theme like everything else.
 *
 * recharts renders its own chrome with fixed colours: DefaultTooltipContent
 * hardcodes a `#fff` background, gives the label row no colour at all (so it
 * inherits the card's foreground and turns white-on-white in dark mode), and
 * CartesianAxis paints ticks `#666`. The grid stroke was already tokenised in
 * PerformancePage — these are the pieces that got missed.
 */
export const chartTooltipProps = {
  contentStyle: {
    background: 'hsl(var(--popover))',
    border: '1px solid hsl(var(--border))',
    borderRadius: 'var(--radius)',
  },
  labelStyle: { color: 'hsl(var(--popover-foreground))' },
  itemStyle: { color: 'hsl(var(--popover-foreground))' },
} as const

export const chartAxisProps = {
  tick: { fontSize: 11, fill: 'hsl(var(--muted-foreground))' },
  stroke: 'hsl(var(--border))',
} as const

export const chartGridStroke = 'hsl(var(--border))'
