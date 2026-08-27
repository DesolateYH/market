import { Delta } from '@/components/Delta'
import { ListRow } from './ListRow'
import { ListSection } from './ListSection'

type Outcome = {
  code: string
  name?: string
  entry_trade_date: string
  entry_nav: number
  eval_trade_date: string
  eval_nav: number
  return_pct: number
}

/**
 * 推荐效果回测's per-pick outcomes, as rows.
 *
 * Six columns at `minWidth={640}`, and 收益 — the whole answer — was the last of
 * them. It takes the value slot. The two NAVs and the two dates stay on the
 * second line because they are the working: a return quoted without the window
 * it was measured over is a claim, not a measurement, and this card exists to
 * hold the recommendation to account.
 */
export function BacktestOutcomeList({ outcomes }: { outcomes: Outcome[] }) {
  return (
    <ListSection>
      {outcomes.map((row) => (
        <ListRow
          key={row.code}
          to={`/assets/${row.code}`}
          title={row.name || row.code}
          subtitle={
            <>
              {row.code} · {row.entry_trade_date} {row.entry_nav.toFixed(4)}
              {' → '}
              {row.eval_trade_date} {row.eval_nav.toFixed(4)}
            </>
          }
          value={<Delta value={row.return_pct} percent />}
        />
      ))}
    </ListSection>
  )
}

type IndustrySlice = {
  industry_key: string
  industry_label?: string
  run_count: number
  summary: {
    picks_total: number
    evaluated_count: number
    avg_return_pct: number | null
    rising_rate_pct: number | null
  }
}

/**
 * The cross-round industry rollup, as rows.
 *
 * Each row keeps its own base. An industry with two measured picks and one with
 * thirty look identical without it, and that is the difference between a result
 * and an anecdote — which is why 已评估/推荐 sits under the label rather than
 * being dropped for width.
 */
export function BacktestIndustryList({ slices }: { slices: IndustrySlice[] }) {
  return (
    <ListSection>
      {slices.map((slice) => (
        <ListRow
          key={slice.industry_key}
          title={slice.industry_label || slice.industry_key}
          subtitle={`已评估 ${slice.summary.evaluated_count}/${slice.summary.picks_total} · ${slice.run_count} 轮推荐`}
          value={
            slice.summary.avg_return_pct == null
              ? <span className="text-muted-foreground">—</span>
              : <Delta value={slice.summary.avg_return_pct} percent />
          }
          meta={
            slice.summary.rising_rate_pct == null
              ? <span className="text-muted-foreground">上涨 —</span>
              : <span className="text-muted-foreground">上涨 {slice.summary.rising_rate_pct}%</span>
          }
        />
      ))}
    </ListSection>
  )
}
