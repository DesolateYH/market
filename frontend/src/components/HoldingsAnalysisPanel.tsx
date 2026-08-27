import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Delta } from '@/components/Delta'
import { toQuoteDisplay } from '@/lib/quote-display'
import type { AnalyzedHolding, FundNetValuePoint, FundPerformance, FundProfile } from '@/types'
import { formatAmount } from '@/lib/format-number'

type Props = {
  holdings: AnalyzedHolding[]
}

/** Renders each analyzed holding with its quote, trailing returns and fund profile. */
export function HoldingsAnalysisPanel({ holdings }: Props) {
  if (!holdings.length) return null
  return (
    <Card>
      <CardHeader>
        <CardTitle>持仓详情 ({holdings.length})</CardTitle>
      </CardHeader>
      <CardContent className="space-y-4">
        {holdings.map((holding) => (
          <HoldingRow key={holding.code} holding={holding} />
        ))}
      </CardContent>
    </Card>
  )
}

function HoldingRow({ holding }: { holding: AnalyzedHolding }) {
  const { quote } = holding
  const display = toQuoteDisplay(quote)
  return (
    <div className="rounded-lg border border-border p-4">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <span className="truncate font-semibold text-foreground">{display.label}</span>
            <span className="shrink-0 rounded bg-muted px-1.5 py-0.5 font-mono text-xs text-muted-foreground">
              {holding.code}
            </span>
          </div>
          <p className="mt-0.5 text-xs text-muted-foreground">
            占比 {(holding.allocation * 100).toFixed(1)}% · 金额 {formatAmount(holding.amount)}
          </p>
        </div>
        <div className="shrink-0 text-right">
          {display.value && <p className="font-semibold tabular-nums text-foreground">{display.value}</p>}
          {display.changePct != null && <Delta value={display.changePct} percent arrow className="text-sm" />}
        </div>
      </div>

      {quote.error && <p className="mt-2 text-xs text-destructive">行情获取失败：{quote.error}</p>}

      {quote.performance && <PerformanceGrid performance={quote.performance} />}
      {quote.profile && <ProfileBlock profile={quote.profile} />}
    </div>
  )
}

const PERIOD_LABELS: Array<{ key: keyof FundPerformance; label: string }> = [
  { key: 'return_1m', label: '近1月' },
  { key: 'return_3m', label: '近3月' },
  { key: 'return_6m', label: '近6月' },
  { key: 'return_1y', label: '近1年' },
]

function PerformanceGrid({ performance }: { performance: FundPerformance }) {
  return (
    // Two across below `sm`: four tiles on a 390px screen is about 70px each,
    // and a tile has to hold 「近1月」 above something like -12.34%, which does
    // not fit — the figure wrapped onto the label. 2×2 costs one row of height
    // and keeps all four readable.
    <div className="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-4">
      {PERIOD_LABELS.map(({ key, label }) => (
        <div key={key} className="rounded bg-muted/50 px-2 py-1.5 text-center">
          <p className="text-[11px] text-muted-foreground">{label}</p>
          <Delta value={performance[key]} percent className="text-sm" />
        </div>
      ))}
    </div>
  )
}

function ProfileBlock({ profile }: { profile: FundProfile }) {
  const items: Array<{ label: string; value: string }> = []
  if (profile.manager) {
    const star = profile.manager_star ? ` ${'★'.repeat(profile.manager_star)}` : ''
    const tenure = profile.manager_tenure ? ` · ${profile.manager_tenure}` : ''
    items.push({ label: '基金经理', value: `${profile.manager}${star}${tenure}` })
  }
  if (profile.rank_in_category && profile.category_total) {
    items.push({ label: '同类排名', value: `${profile.rank_in_category} / ${profile.category_total}` })
  }
  if (profile.scale_yi) {
    const date = profile.scale_date ? `（${profile.scale_date}）` : ''
    items.push({ label: '最新规模', value: `${formatAmount(profile.scale_yi, 2)} 亿${date}` })
  }
  if (profile.asset_allocation) {
    const a = profile.asset_allocation
    items.push({
      label: '资产配置',
      value: `股 ${a.stock_pct}% · 债 ${a.bond_pct}% · 现 ${a.cash_pct}%`,
    })
  }

  if (!items.length && !profile.net_value_trend?.length) return null

  return (
    <div className="mt-3 space-y-2 border-t border-border pt-3">
      {items.length > 0 && (
        <dl className="grid grid-cols-1 gap-x-4 gap-y-1 text-xs sm:grid-cols-2">
          {items.map((item) => (
            <div key={item.label} className="flex justify-between gap-2">
              <dt className="text-muted-foreground">{item.label}</dt>
              <dd className="text-right font-medium text-foreground">{item.value}</dd>
            </div>
          ))}
        </dl>
      )}
      {profile.net_value_trend && profile.net_value_trend.length > 1 && (
        <NetValueTrend points={profile.net_value_trend} />
      )}
    </div>
  )
}

function NetValueTrend({ points }: { points: FundNetValuePoint[] }) {
  const values = points.map((p) => p.net_value)
  const first = values[0]
  const last = values[values.length - 1]
  const changePct = first !== 0 ? ((last - first) / first) * 100 : 0

  return (
    <div className="space-y-1">
      <div className="flex items-center justify-between text-[11px] text-muted-foreground">
        <span>
          净值走势（{points[0].date} → {points[points.length - 1].date}）
        </span>
        <Delta value={changePct} percent />
      </div>
      <Sparkline values={values} positive={last >= first} />
    </div>
  )
}

function Sparkline({ values, positive }: { values: number[]; positive: boolean }) {
  const width = 280
  const height = 36
  const min = Math.min(...values)
  const max = Math.max(...values)
  const range = max - min || 1
  const step = values.length > 1 ? width / (values.length - 1) : 0
  const points = values
    .map((v, i) => `${(i * step).toFixed(2)},${(height - ((v - min) / range) * height).toFixed(2)}`)
    .join(' ')
  // 红涨绿跌: rising net value → --up (red), falling → --down (green).
  const stroke = positive ? 'hsl(var(--up))' : 'hsl(var(--down))'

  return (
    <svg viewBox={`0 0 ${width} ${height}`} className="h-9 w-full" preserveAspectRatio="none" role="img" aria-label="净值走势图">
      <polyline points={points} fill="none" stroke={stroke} strokeWidth={1.5} strokeLinejoin="round" strokeLinecap="round" />
    </svg>
  )
}
