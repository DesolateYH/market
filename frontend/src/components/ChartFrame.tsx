import type { ReactNode } from 'react'
import { ResponsiveContainer } from 'recharts'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { useIsMobile } from '@/hooks/use-mobile'
import { MobileChart, type ChartSeries } from '@/mobile/MobileChart'

/**
 * A chart in a Card on a desktop, and full-bleed with a one-line key on a phone.
 *
 * The phone half is `mobile/MobileChart`, which explains what it does
 * differently and why. This only chooses between the two, so a page writes its
 * recharts children once.
 */
export function ChartFrame({ title, series = [], height = 200, note, children }: {
  title: string
  /** Rendered as a compact key on a phone, in place of recharts' `<Legend>`. */
  series?: ChartSeries[]
  height?: number
  /** Caveat under the plot. Kept on both: every one of them is why the curve misleads. */
  note?: ReactNode
  children: ReactNode
}) {
  const isMobile = useIsMobile()

  if (isMobile) {
    return (
      <div className="space-y-1.5">
        <MobileChart title={title} series={series} height={height}>{children}</MobileChart>
        {note && <p className="text-xs text-muted-foreground">{note}</p>}
      </div>
    )
  }

  return (
    <Card>
      <CardHeader><CardTitle className="text-base">{title}</CardTitle></CardHeader>
      <CardContent>
        <ResponsiveContainer width="100%" height={height}>{children as never}</ResponsiveContainer>
        {note && <p className="mt-2 text-xs text-muted-foreground">{note}</p>}
      </CardContent>
    </Card>
  )
}
