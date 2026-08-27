import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { Delta } from '@/components/Delta'
import type { CompareRow } from '@/lib/portfolio-compare'
import { RISK_LABELS, type RiskProfile } from '@/lib/portfolio-api'
import { formatAmount } from '@/lib/format-number'

type Metric = {
  label: string
  /** Undefined for a book the figure is unknown for; rendered as a dash. */
  of: (row: CompareRow) => ReactNode
}

/**
 * The side-by-side comparison, transposed for a phone.
 *
 * The desktop lays it out a book per row and a metric per column, which is eight
 * columns at `minWidth={640}` — on a 390px screen 今日, 已实现 and 合计盈亏 are
 * all off the right edge, and those are the columns anyone opens a comparison
 * for.
 *
 * Turning it on its side keeps the thing that makes it a comparison rather than
 * two lists: the figures being compared sit next to each other on one line. A
 * book per row would put 总资产 of the first book a screenful above 总资产 of the
 * second, which is exactly what the reader is trying not to do in their head.
 *
 * Two or three books fit; beyond that the columns get too narrow to read, so the
 * caller is told to drop one rather than shown something illegible.
 */
export function PortfolioCompare({ rows, sharedCodes, dayPnLBy, realizedBy, totalBy }: {
  rows: CompareRow[]
  sharedCodes: string[]
  dayPnLBy: (id: string) => { pnl: number | null; pct: number | null }
  /** Withheld by the server where a book has no ledger — never 0. */
  realizedBy: (id: string) => number | null | undefined
  totalBy: (id: string) => number | null | undefined
}) {
  const dash = <span className="text-muted-foreground">—</span>
  const metrics: Metric[] = [
    { label: '总资产', of: (r) => formatAmount(r.totalAssets) },
    { label: '持仓', of: (r) => <span className="text-muted-foreground">{r.holdingsCount}</span> },
    { label: '现金占比', of: (r) => (r.cashPct == null ? dash : <span className="text-muted-foreground">{r.cashPct.toFixed(1)}%</span>) },
    {
      label: '最大持仓',
      of: (r) => (r.topWeight == null ? dash : (
        <span className="text-muted-foreground">{r.topCode} {r.topWeight.toFixed(1)}%</span>
      )),
    },
    {
      label: '今日',
      of: (r) => {
        const day = dayPnLBy(r.id)
        if (day.pnl == null) return dash
        return (
          <span className="flex flex-col items-end">
            <Delta value={day.pnl} digits={0} />
            {day.pct != null ? <Delta value={day.pct} percent digits={1} className="text-[11px] font-normal" /> : null}
          </span>
        )
      },
    },
    {
      label: '已实现',
      of: (r) => {
        const value = realizedBy(r.id)
        return value == null ? dash : <Delta value={value} digits={0} />
      },
    },
    {
      label: '合计盈亏',
      of: (r) => {
        const value = totalBy(r.id)
        return value == null ? dash : <Delta value={value} digits={0} />
      },
    },
  ]

  return (
    <section className="-mx-4">
      <div className="border-y border-border bg-card">
        {/* The header row is the books, so the reader knows which column is which
            before reading a single figure. */}
        <div className="flex items-start gap-2 border-b border-border px-4 py-2">
          <span className="w-16 shrink-0 text-xs text-muted-foreground">组合</span>
          {rows.map((row) => (
            <span key={row.id} className="min-w-0 flex-1 text-right">
              <Link to={`/portfolios/${row.id}`} className="block truncate text-sm font-medium underline underline-offset-2">
                {row.name}
              </Link>
              <span className="block truncate text-[11px] text-muted-foreground">
                {RISK_LABELS[row.riskProfile as RiskProfile]}
              </span>
            </span>
          ))}
        </div>
        {metrics.map((metric) => (
          <div key={metric.label} className="flex items-baseline gap-2 border-b border-border px-4 py-2 last:border-b-0">
            <span className="w-16 shrink-0 text-xs text-muted-foreground">{metric.label}</span>
            {rows.map((row) => (
              <span key={row.id} className="min-w-0 flex-1 text-right text-sm tabular-nums">
                {metric.of(row)}
              </span>
            ))}
          </div>
        ))}
      </div>
      <p className="px-4 pt-2 text-xs text-muted-foreground">
        共同持仓：{sharedCodes.length ? sharedCodes.join('、') : '无'}
      </p>
    </section>
  )
}
