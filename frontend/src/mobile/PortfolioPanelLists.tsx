import { Delta } from '@/components/Delta'
import type { PositionChange } from '@/lib/portfolio-api'
import type { RebalanceRow } from '@/lib/rebalance'
import type { MarkSuggestion } from '@/lib/trade-api'
import { formatAmount, formatMoney } from '@/lib/format-number'
import { ListRow } from './ListRow'
import { ListSection } from './ListSection'

/**
 * 再平衡测算, as rows.
 *
 * The target input keeps the value slot: it is the only editable cell in the
 * table and the reason the panel is open. 当前 → 目标金额 moves under the code,
 * where the arrow says which direction the money goes, and the adjustment stays
 * on the right beside the field that produced it.
 */
export function RebalanceList({ rows, targets, unset, onTarget }: {
  rows: RebalanceRow[]
  targets: Record<string, string>
  /** Codes the plan has no target for yet — a new holding the saved plan predates. */
  unset: string[]
  onTarget: (code: string, value: string) => void
}) {
  return (
    <ListSection>
      {rows.map((row) => (
        <ListRow
          key={row.code}
          title={row.code}
          subtitle={
            <>
              当前 {formatAmount(row.current)} → {formatAmount(row.targetAmount)}
              {unset.includes(row.code) ? (
                <span className="ml-1 text-amber-600 dark:text-amber-400">新持仓尚未设定目标</span>
              ) : null}
            </>
          }
          value={
            <span className="flex items-center gap-1">
              <input
                type="number"
                step="0.01"
                min="0"
                // 16px so focusing it does not zoom the page, and the decimal pad
                // rather than the full keyboard: this is a phone-only component
                // whose whole job is typing a percentage.
                inputMode="decimal"
                value={targets[row.code] ?? ''}
                aria-label={`${row.code} 目标权重 %`}
                onChange={(e) => onTarget(row.code, e.target.value)}
                className="h-11 w-20 rounded-md border border-border bg-background px-2 py-1 text-right text-sm max-md:text-base"
              />
              <span className="text-xs text-muted-foreground">%</span>
            </span>
          }
          meta={<Delta value={row.delta} digits={0} />}
        />
      ))}
    </ListSection>
  )
}

/**
 * 持仓变动, as rows.
 *
 * The desktop prints `before → after` in one cell, which is two money figures
 * side by side and the widest thing on the row. On a phone the new amount is the
 * value and the old one is context under it — 「现在这么多，之前那么多」 is the
 * order the question is asked in.
 */
export function PositionChangeList({ changes, kindLabel, kindClass }: {
  changes: PositionChange[]
  /** Labels differ for an unattributed move: it must not be called a trade. */
  kindLabel: (change: PositionChange) => string
  kindClass: (kind: PositionChange['kind']) => string
}) {
  return (
    <ListSection>
      {changes.map((change) => (
        <ListRow
          key={change.code}
          to={`/assets/${change.code}`}
          title={change.name?.trim() || change.code}
          subtitle={
            <>
              <span className={kindClass(change.kind)}>{kindLabel(change)}</span>
              {change.shares_delta == null
                // The desktop's explanation lived in a title attribute, which a
                // phone cannot show — and 「份额 —」 alone reads as zero shares.
                ? ' · 当时没有价格，无法从份额判断'
                : ` · 份额 ${change.shares_delta > 0 ? '+' : ''}${change.shares_delta}`}
            </>
          }
          value={formatMoney(change.after_amount)}
          meta={<span className="text-muted-foreground">原 {formatMoney(change.before_amount)}</span>}
        />
      ))}
    </ListSection>
  )
}

/**
 * 按行情更新金额's preview, as rows.
 *
 * The reader is about to overwrite their own figures, so the price behind each
 * new number has to be on the row: shares, price and which price it is (a fund's
 * published NAV, or an intraday estimate that will be revised). 差得比较多 is
 * written out rather than left as a `!` with a tooltip no phone can open.
 */
export function MarkToMarketList({ suggestions }: { suggestions: MarkSuggestion[] }) {
  return (
    <ListSection>
      {suggestions.map((s) => (
        <div key={s.code}>
          <ListRow
            title={s.name || s.code}
            subtitle={`${s.code} · ${s.shares} 份 · ${s.basis.price} ${s.basis.label}${s.basis.estimated ? '(估)' : ''}`}
            value={formatAmount(s.amount)}
            meta={
              <span className="flex items-center justify-end gap-1.5">
                <span className="text-muted-foreground">现记 {formatAmount(s.current_amount)}</span>
                <Delta value={s.delta} digits={0} />
              </span>
            }
          />
          {s.large_move ? (
            <p className="px-4 pb-2 text-xs text-amber-700 dark:text-amber-400">
              和你记的差得比较多，先核对一下
            </p>
          ) : null}
        </div>
      ))}
    </ListSection>
  )
}
