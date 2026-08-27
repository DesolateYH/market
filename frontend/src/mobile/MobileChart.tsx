import type { ReactNode } from 'react'
import { ResponsiveContainer } from 'recharts'

export type ChartSeries = {
  label: string
  /** Must match the series' `stroke`, or the key lies about the line. */
  color: string
  dashed?: boolean
}

/**
 * A chart sized and framed for a phone.
 *
 * Three things go wrong when a desktop chart is simply narrowed:
 *
 * 1. It sits inside a `Card`, whose 24px of padding plus the shell's 16px leaves
 *    a 390px screen about 300px of plot. Full-bleed gives back the 80px, which
 *    on a 90-day series is a fortnight of resolution.
 * 2. recharts' `<Legend>` is a centred row under the plot that costs ~24px and
 *    repeats what the tooltip already says on tap. The key here is one line
 *    beside the title instead — same information, no vertical rent.
 * 3. The default height is chosen for a landscape card. 180px is about as short
 *    as a return curve stays readable, and it leaves room for the figure below
 *    it on the same screen.
 *
 * Tick crowding is not this component's problem: `chartAxisProps.minTickGap`
 * already thins the axis from the width recharts actually gets.
 */
export function MobileChart({ title, series = [], height = 180, children }: {
  title: string
  /** Rendered as a one-line key beside the title, in place of recharts' Legend. */
  series?: ChartSeries[]
  height?: number
  children: ReactNode
}) {
  return (
    <section className="-mx-4">
      <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 px-4 pb-1.5">
        <h2 className="text-xs font-medium text-muted-foreground">{title}</h2>
        {series.length > 0 && (
          <div className="flex items-center gap-3">
            {series.map((s) => (
              <span key={s.label} className="flex items-center gap-1 text-[11px] text-muted-foreground">
                <span
                  aria-hidden
                  className="inline-block h-0 w-4 border-t-2"
                  style={{ borderColor: s.color, borderTopStyle: s.dashed ? 'dashed' : 'solid' }}
                />
                {s.label}
              </span>
            ))}
          </div>
        )}
      </div>
      {/* pr-3 so the last x tick label is not clipped by the screen edge; the
          y axis supplies its own inset on the left. */}
      <div className="border-y border-border bg-card py-2 pr-3">
        <ResponsiveContainer width="100%" height={height}>
          {children as never}
        </ResponsiveContainer>
      </div>
    </section>
  )
}
