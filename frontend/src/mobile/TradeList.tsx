import { Trash2 } from 'lucide-react'
import { Delta } from '@/components/Delta'
import {
  TRADE_SIDE_LABEL,
  type CodeBasis,
  type Trade,
  type TradeSide,
  type YearlyRealized,
} from '@/lib/trade-api'
import { formatAmount, formatMoney } from '@/lib/format-number'
import { cn } from '@/lib/utils'
import { ListRow } from './ListRow'
import { ListSection } from './ListSection'

/** Same three colours the desktop ledger uses for the side column. */
const SIDE_CLASS: Record<TradeSide, string> = {
  buy: 'border-(--up)/40 text-(--up)',
  sell: 'border-(--down)/40 text-(--down)',
  dividend: 'border-border text-muted-foreground',
}

/**
 * One ledger entry, on a phone.
 *
 * The desktop table is eight columns at `minWidth={720}`; on a 390px screen
 * 金额, 份额 and 费用 — the three the entry exists to record — were all off the
 * right edge. Two lines instead: what and how much, then when and the optional
 * figures. 备注 gets a third only when there is one.
 *
 * Tapping the entry loads it into the form above, which is what the pencil did
 * and what a phone expects of a row. Delete stays a separate control: it is the
 * one action here that cannot be undone, and it must not be reachable by
 * mis-tapping the row.
 */
function TradeRow({ trade, onEdit, onDelete, editing, deleteDisabled }: {
  trade: Trade
  onEdit: (trade: Trade) => void
  onDelete: (trade: Trade) => void
  editing: boolean
  deleteDisabled: boolean
}) {
  const label = `${trade.trade_date} ${TRADE_SIDE_LABEL[trade.side]} ${trade.code}`
  return (
    <div className={cn('flex items-start gap-1 pr-2', editing && 'bg-accent/60')}>
      <button
        type="button"
        onClick={() => onEdit(trade)}
        aria-label={`编辑 ${label}`}
        className="min-w-0 flex-1 py-3 pl-4 text-left active:bg-accent"
      >
        <div className="flex items-baseline gap-2">
          <span className={cn('shrink-0 rounded border px-1.5 py-0.5 text-[11px] leading-none', SIDE_CLASS[trade.side])}>
            {TRADE_SIDE_LABEL[trade.side] ?? trade.side}
          </span>
          <span className="min-w-0 flex-1 truncate text-sm font-medium">{trade.name?.trim() || trade.code}</span>
          <span className="shrink-0 text-sm tabular-nums">{formatMoney(trade.amount, 2)}</span>
        </div>
        <div className="mt-1 truncate text-xs tabular-nums text-muted-foreground">
          {trade.trade_date}
          {trade.name?.trim() ? ` · ${trade.code}` : ''}
          {/* Absent means "not recorded", which is not zero — and for a sell it
              is the difference between a cost basis and 「无法计算」. */}
          {trade.shares == null ? '' : ` · ${formatAmount(trade.shares, 2)} 份`}
          {trade.fee ? ` · 费 ${formatMoney(trade.fee, 2)}` : ''}
        </div>
        {trade.note ? (
          <div className="mt-1 truncate text-xs text-muted-foreground">{trade.note}</div>
        ) : null}
      </button>
      <button
        type="button"
        aria-label={`删除 ${label}`}
        disabled={deleteDisabled}
        onClick={() => onDelete(trade)}
        className="mt-2 inline-flex size-11 shrink-0 items-center justify-center rounded-md text-muted-foreground active:bg-accent disabled:opacity-50"
      >
        <Trash2 className="size-4" />
      </button>
    </div>
  )
}

export function TradeList({ trades, onEdit, onDelete, editingId, deleteDisabled = false }: {
  trades: Trade[]
  onEdit: (trade: Trade) => void
  onDelete: (trade: Trade) => void
  /** The entry currently loaded into the form, tinted so the two are connected. */
  editingId?: string | null
  deleteDisabled?: boolean
}) {
  return (
    <ListSection>
      {trades.map((trade) => (
        <TradeRow
          key={trade.id}
          trade={trade}
          onEdit={onEdit}
          onDelete={onDelete}
          editing={trade.id === editingId}
          deleteDisabled={deleteDisabled}
        />
      ))}
    </ListSection>
  )
}

/**
 * 按标的, as rows.
 *
 * The desktop is seven columns at `minWidth={720}`: on a phone 剩余成本,
 * 剩余份额 and 已实现 were all off the right edge, and 已实现 is the reason the
 * table exists. It takes the value slot; 买/卖/分红 move under the code.
 *
 * A code whose cost could not be amortized keeps a dash and gets the reason on
 * its own line. The desktop puts that reason in a cell spanning the three
 * derived columns for the same purpose — a dash in each would read as "zero
 * cost, zero shares, no gain", which is a different claim from "cannot say".
 */
export function CodeBasisList({ rows }: { rows: CodeBasis[] }) {
  return (
    <ListSection>
      {rows.map((row) => (
        <div key={row.code}>
          <ListRow
            title={`${row.name?.trim() || row.code}${row.closed ? '（已清仓）' : ''}`}
            subtitle={
              <>
                {row.code} · 买 {formatMoney(row.buy_amount, 2)}
                {row.sell_amount ? ` / 卖 ${formatMoney(row.sell_amount, 2)}` : ''}
                {row.dividend_amount ? ` · 分红 ${formatMoney(row.dividend_amount, 2)}` : ''}
              </>
            }
            value={
              row.unknown || row.realized_pnl == null
                ? <span className="text-muted-foreground">—</span>
                : <Delta value={row.realized_pnl} digits={2} />
            }
            meta={
              row.unknown ? undefined : (
                <span className="text-muted-foreground">
                  剩 {formatMoney(row.remaining_cost ?? 0, 2)}
                  {row.remaining_shares == null ? '' : ` · ${formatAmount(row.remaining_shares, 2)} 份`}
                </span>
              )
            }
          />
          {row.unknown ? (
            <p className="px-4 pb-2 text-xs text-muted-foreground">{row.unknown}</p>
          ) : null}
        </div>
      ))}
    </ListSection>
  )
}

/**
 * 按年份, as rows.
 *
 * Attribution is by the year the money landed, not the year the cost was paid,
 * which is why the years add up to the total above rather than to something
 * else. The skipped codes stay on the row that excluded them.
 */
export function YearlyRealizedList({ years }: { years: YearlyRealized[] }) {
  return (
    <ListSection>
      {years.map((year) => (
        <div key={year.year}>
          <ListRow
            title={`${year.year} 年`}
            subtitle={`${year.realizing_count} 笔卖出/分红`}
            value={<Delta value={year.realized_pnl} digits={2} />}
          />
          {year.skipped_codes?.length ? (
            <p className="px-4 pb-2 text-xs text-muted-foreground">
              不含 {year.skipped_codes.join('、')}（无法摊销成本）
            </p>
          ) : null}
        </div>
      ))}
    </ListSection>
  )
}
