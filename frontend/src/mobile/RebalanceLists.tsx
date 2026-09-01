import { Link } from 'react-router-dom'
import { Delta } from '@/components/Delta'
import {
  REBALANCE_DIRECTION_LABELS,
  type RebalanceDirectionBreakdown,
  type RebalanceTargetOutcome,
} from '@/lib/rebalance-score-api'
import { ListRow } from './ListRow'
import { ListSection } from './ListSection'

const pct = (value: number | null, digits = 1) => (value == null ? '—' : `${value.toFixed(digits)}%`)

/** 按调仓方向拆分, as rows. Same shape as the verdict page's action split. */
export function DirectionList({ rows }: { rows: RebalanceDirectionBreakdown[] }) {
  return (
    <ListSection title="按调仓方向拆分">
      {rows.map((row) => (
        <ListRow
          key={row.direction}
          title={row.label || REBALANCE_DIRECTION_LABELS[row.direction]}
          subtitle={`共 ${row.total} · 已结算 ${row.scored}`}
          value={
            row.accuracy_pct == null
              ? <span className="text-muted-foreground">不计方向</span>
              : pct(row.accuracy_pct)
          }
          meta={
            row.avg_return_pct == null
              ? <span className="text-muted-foreground">—</span>
              : <Delta value={row.avg_return_pct} percent />
          }
        />
      ))}
    </ListSection>
  )
}

/**
 * 已结算的目标, one row each.
 *
 * Three lines rather than a `ListRow`'s two: the evaluation window is where the
 * number came from, and shortening it to MM-DD to fit beside the code would make
 * a 365-day window ambiguous across a year boundary.
 */
export function SettledTargetList({ outcomes }: { outcomes: RebalanceTargetOutcome[] }) {
  return (
    <ListSection title="已结算的目标">
      {outcomes.map((outcome) => (
        <div key={`${outcome.run_id}-${outcome.code}`} className="px-4 py-2.5">
          <div className="flex items-baseline justify-between gap-3">
            <Link className="min-w-0 truncate text-sm font-medium underline underline-offset-2" to={`/assets/${outcome.code}`}>
              {outcome.name || outcome.code}
            </Link>
            <span className="shrink-0 text-sm tabular-nums">
              <Delta value={outcome.return_pct} percent />
            </span>
          </div>
          <div className="mt-0.5 flex items-baseline justify-between gap-3 text-xs text-muted-foreground">
            <span className="truncate">
              {outcome.code} · {REBALANCE_DIRECTION_LABELS[outcome.direction]}
              {outcome.confidence != null ? ` · 置信度 ${outcome.confidence}` : ' · 未评级'}
            </span>
            <span className="shrink-0">
              {outcome.correct == null ? (
                <span className="text-muted-foreground">持平</span>
              ) : outcome.correct ? (
                <span className="text-(--up)">判对</span>
              ) : (
                <span className="text-(--down)">判错</span>
              )}
            </span>
          </div>
          <div className="mt-0.5 text-xs tabular-nums text-muted-foreground">
            {outcome.entry_trade_date} → {outcome.eval_trade_date}
            {/* The market's own move over the same two days, on the same line as
                the window it belongs to. A row that says +2% without saying the
                index did +6% is the headline's problem one level down. */}
            {outcome.excess_return_pct != null && (
              <> · 大盘 {outcome.market_return_pct?.toFixed(2)}% · 超额 {outcome.excess_return_pct.toFixed(2)}%</>
            )}
          </div>
        </div>
      ))}
    </ListSection>
  )
}
