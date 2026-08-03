import { Cell, Pie, PieChart, ResponsiveContainer, Tooltip } from 'recharts'

import type { PortfolioAnalysis } from '../types'
import { chartTooltipProps } from '@/lib/chart-theme'
import { formatMoney } from '@/lib/format-number'

const COLORS = ['#2563eb', '#059669', '#d97706', '#dc2626', '#7c3aed', '#0891b2']

type SummaryCardProps = {
  analysis: PortfolioAnalysis
}

export function SummaryCard({ analysis }: SummaryCardProps) {
  const chartData = analysis.holdings.map((holding) => ({
    name: holding.code,
    value: holding.amount,
  }))

  return (
    <section className="rounded-lg border border-border bg-card p-5 shadow-sm">
      <div className="grid gap-5 md:grid-cols-[220px_minmax(0,1fr)]">
        <div>
          <p className="text-sm text-muted-foreground">总持仓金额</p>
          <p className="mt-1 text-3xl font-bold text-foreground">{formatMoney(analysis.summary.total_amount)}</p>
          <p className="mt-2 text-sm text-muted-foreground">共 {analysis.summary.holdings_count} 支资产</p>
          {analysis.data_sources.length > 0 ? (
            <p className="mt-2 text-xs text-muted-foreground">数据源：{analysis.data_sources.join(', ')}</p>
          ) : null}
        </div>
        <div className="h-40">
          <ResponsiveContainer width="100%" height="100%">
            <PieChart>
              <Pie data={chartData} cx="50%" cy="50%" innerRadius={42} outerRadius={66} paddingAngle={4} dataKey="value">
                {chartData.map((entry, index) => (
                  <Cell key={entry.name} fill={COLORS[index % COLORS.length]} />
                ))}
              </Pie>
              <Tooltip {...chartTooltipProps} formatter={(v) => formatMoney(Number(v))} />
            </PieChart>
          </ResponsiveContainer>
        </div>
      </div>

      {analysis.warnings.length > 0 ? (
        <div className="mt-4 rounded-md border border-amber-200 bg-amber-50 p-3 text-sm text-amber-800 dark:border-amber-500/40 dark:bg-amber-950/40 dark:text-amber-200">
          {analysis.warnings.map((warning) => (
            <p key={warning}>{warning}</p>
          ))}
        </div>
      ) : null}
    </section>
  )
}
