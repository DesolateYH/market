import { Fragment } from 'react'
import { Link } from 'react-router-dom'
import { Delta } from '@/components/Delta'
import type { IndustryMix } from '@/lib/look-through-api'
import type { CodeRealized } from '@/lib/trade-api'
import { formatMoney } from '@/lib/format-number'
import { ListRow } from './ListRow'
import { ListSection } from './ListSection'

const pct = (value: number) => `${value.toFixed(1)}%`

/**
 * 行业分布, as rows.
 *
 * The weight bar survives the move and moves to the full width of the row: an
 * industry's share is only legible against the same width every other row is
 * measured on, which is why the desktop puts it in the 行业 cell rather than
 * printing the percentage twice.
 *
 * 主要来自 keeps its per-code links — 「白酒 47%」 invites exactly one follow-up
 * and every code has a page — which is why the row is not itself a link.
 */
export function IndustryMixList({ mix }: { mix: IndustryMix }) {
  const uncategorizedTotal = mix.uncategorized.reduce((sum, item) => sum + item.amount, 0)
  return (
    <ListSection>
      {mix.slices.map((slice) => (
        <div key={slice.industry} className="px-4 py-3">
          <div className="flex items-baseline gap-3">
            <span className="min-w-0 flex-1 truncate text-sm font-medium">{slice.industry}</span>
            <span className="shrink-0 text-sm tabular-nums">{pct(slice.weight_pct)}</span>
            <span className="shrink-0 text-xs tabular-nums text-muted-foreground">{formatMoney(slice.amount)}</span>
          </div>
          <div className="mt-1.5 h-1.5 w-full rounded-full bg-muted" aria-hidden>
            <div
              className="h-1.5 rounded-full bg-primary"
              style={{ width: `${Math.min(100, Math.max(0, slice.weight_pct))}%` }}
            />
          </div>
          <p className="mt-1 truncate text-xs text-muted-foreground">
            主要来自{' '}
            {slice.via_codes.map((code, index) => (
              <Fragment key={code}>
                {index > 0 ? '、' : null}
                <Link to={`/assets/${encodeURIComponent(code)}`} className="underline underline-offset-2">{code}</Link>
              </Fragment>
            ))}
          </p>
        </div>
      ))}
      {/* Same list, same denominator: money with no industry is a row here rather
          than a footnote, because for most books it is the biggest row. */}
      {uncategorizedTotal > 0 ? (
        <ListRow
          title="无法归类"
          subtitle="见下方原因"
          value={mix.total_amount > 0 ? pct((uncategorizedTotal / mix.total_amount) * 100) : '—'}
          meta={<span className="text-muted-foreground">{formatMoney(uncategorizedTotal)}</span>}
        />
      ) : null}
    </ListSection>
  )
}

/**
 * 各标的落袋盈亏, as rows.
 *
 * 买入/卖出 move under the name because the ranking is by 已实现 — that is the
 * figure the card sorts on and the one that keeps the value slot. The
 * 不含 N 本账 note is written out rather than left in a `title` attribute, which
 * is a tooltip no phone can open, and it is the difference between a number that
 * covers this code and one that covers part of it.
 */
export function CodePnLList({ rows, foldAfter }: {
  rows: CodeRealized[]
  /** Index the elision note goes before; absent when the list is not folded. */
  foldAfter?: { index: number; hidden: number }
}) {
  return (
    <ListSection>
      {rows.map((row, index) => (
        <Fragment key={row.code}>
          {foldAfter && index === foldAfter.index ? (
            <p className="px-4 py-2 text-xs text-muted-foreground">省略中间 {foldAfter.hidden} 个标的</p>
          ) : null}
          <ListRow
            to={`/assets/${row.code}`}
            title={row.name?.trim() || row.code}
            subtitle={
              <>
                买 {formatMoney(row.buy_amount)} / 卖 {formatMoney(row.sell_amount)} · {row.trade_count} 笔
                {row.book_count > 1 ? ` · ${row.book_count} 本账` : ''}
              </>
            }
            value={<Delta value={row.realized_pnl} digits={0} />}
            meta={row.unamortized_books ? (
              <span className="text-muted-foreground">不含 {row.unamortized_books} 本账</span>
            ) : undefined}
          />
        </Fragment>
      ))}
    </ListSection>
  )
}
