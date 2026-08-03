import { Area, AreaChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { Wallet } from 'lucide-react'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Delta } from '@/components/Delta'
import { formatMoney } from '@/lib/format-number'
import { chartAxisProps, chartTooltipProps } from '@/lib/chart-theme'
import type { DashAssetPoint } from '@/lib/dashboard-api'

export function AssetTrendCard({ points }: { points?: DashAssetPoint[] }) {
  const series = points ?? []
  // One point is a number, not a trend.
  if (series.length < 2) return null

  const first = series[0]
  const last = series[series.length - 1]
  const changePct = first.value > 0 ? (last.value / first.value - 1) * 100 : NaN
  // The total moves when a portfolio starts being tracked, which is money
  // arriving rather than the market moving. Say so instead of letting the jump
  // read as a gain.
  const portfoliosJoined = series.some((p) => p.portfolio_count !== first.portfolio_count)

  const chartData = series.map((p) => ({
    // The date is already a Shanghai trading day; parsing it as a Date would
    // re-apply the browser's zone and shift it.
    t: p.date.slice(5).replace('-', '/'),
    value: Number(p.value.toFixed(2)),
  }))

  return (
    <Card>
      <CardHeader className="pb-2 flex-row items-center gap-2">
        <Wallet className="h-4 w-4 text-primary" />
        <CardTitle className="text-base">总资产走势</CardTitle>
      </CardHeader>
      <CardContent className="space-y-2">
        <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
          <span className="text-2xl font-bold tabular-nums text-foreground">{formatMoney(last.value)}</span>
          <Delta value={changePct} percent />
          <span className="text-xs text-muted-foreground">
            最近 {series.length} 个交易日{portfoliosJoined ? '（含新增组合，涨跌幅不等于投资收益）' : ''}
          </span>
        </div>
        <ResponsiveContainer width="100%" height={140}>
          <AreaChart data={chartData}>
            <XAxis dataKey="t" {...chartAxisProps} />
            <YAxis {...chartAxisProps} domain={['auto', 'auto']} width={64} tickFormatter={(v: number) => formatMoney(v)} />
            <Tooltip {...chartTooltipProps} formatter={(v) => formatMoney(Number(v))} />
            <Area type="monotone" dataKey="value" name="总资产" stroke="hsl(var(--primary))" fill="hsl(var(--primary))" fillOpacity={0.2} />
          </AreaChart>
        </ResponsiveContainer>
      </CardContent>
    </Card>
  )
}
