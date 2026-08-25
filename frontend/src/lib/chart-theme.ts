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
  /**
   * The minimum gap recharts will leave between two tick labels before it drops
   * one of them. The default is 5px, which on a 350px phone chart is every date
   * in a 90-day series printed on top of the next — a grey smear along the axis
   * that reads as neither dates nor decoration.
   *
   * 32 is roughly one `MM-DD` at 11px plus air. Because recharts decides per
   * render from the width it actually has, the same number thins the axis on a
   * phone and leaves a desktop chart untouched — which is why this is here
   * rather than behind a breakpoint.
   */
  minTickGap: 32,
} as const

export const chartGridStroke = 'hsl(var(--border))'
