import { Link } from 'react-router-dom'
import { Delta } from '@/components/Delta'
import {
  VERDICT_ACTION_LABELS,
  type ActionBreakdown,
  type ConfidenceBucket,
  type VerdictOutcome,
} from '@/lib/verdict-api'
import { ListRow } from './ListRow'
import { ListSection } from './ListSection'

const pct = (value: number | null, digits = 1) => (value == null ? '—' : `${value.toFixed(digits)}%`)

/**
 * 按置信度拆分, as rows.
 *
 * The bucket breakdown is the reason confidence is recorded at all — if the high
 * band is less accurate than the low one, the analysis is confidently wrong —
 * so on a phone it has to be readable without a sideways swipe. Accuracy is the
 * figure the split exists to compare, so it takes the value slot; the counts
 * that qualify it go under the label, where 「样本不足」 is next to the sample
 * size that caused it.
 */
export function ConfidenceList({ buckets }: { buckets: ConfidenceBucket[] }) {
  return (
    <ListSection title="按置信度拆分">
      {buckets.map((bucket) => (
        <ListRow
          key={bucket.label}
          title={bucket.label}
          subtitle={`已结算 ${bucket.scored} · 对 ${bucket.correct_count} / 错 ${bucket.wrong_count}`}
          value={
            bucket.accuracy_pct == null
              ? <span className="text-muted-foreground">样本不足</span>
              : pct(bucket.accuracy_pct)
          }
          meta={
            bucket.avg_return_pct == null
              ? <span className="text-muted-foreground">—</span>
              : <Delta value={bucket.avg_return_pct} percent />
          }
        />
      ))}
    </ListSection>
  )
}

/** 按判断类型拆分, as rows. Same shape as the confidence split. */
export function ActionList({ rows }: { rows: ActionBreakdown[] }) {
  return (
    <ListSection title="按判断类型拆分">
      {rows.map((row) => (
        <ListRow
          key={row.action}
          title={row.label || VERDICT_ACTION_LABELS[row.action]}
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
 * 已结算的判断, one row each.
 *
 * Three lines rather than a `ListRow`'s two, because the evaluation window is
 * the provenance of the verdict — 「这条判断从哪天算到哪天」 — and shortening it
 * to MM-DD to fit beside the code would make a 365-day window ambiguous across a
 * year boundary. It gets its own line at full precision instead.
 */
export function SettledList({ outcomes }: { outcomes: VerdictOutcome[] }) {
  return (
    <ListSection title="已结算的判断">
      {outcomes.map((outcome) => (
        <Link
          key={outcome.verdict_id}
          to={`/assets/${outcome.code}`}
          className="block px-4 py-3 active:bg-accent"
        >
          <div className="flex items-baseline gap-3">
            <span className="min-w-0 flex-1 truncate text-sm font-medium">{outcome.name || outcome.code}</span>
            <Delta value={outcome.return_pct} percent className="shrink-0 text-sm" />
          </div>
          <div className="mt-0.5 flex items-baseline gap-3">
            <span className="min-w-0 flex-1 truncate text-xs text-muted-foreground">
              {outcome.code} · {VERDICT_ACTION_LABELS[outcome.action] ?? outcome.action} · 置信 {outcome.confidence}
            </span>
            <span className="shrink-0 text-xs">
              {/* Flat is neither right nor wrong, and saying 判错 for it would
                  count a verdict against the model that it did not lose. */}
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
        </Link>
      ))}
    </ListSection>
  )
}
