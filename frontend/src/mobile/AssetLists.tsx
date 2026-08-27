import { Delta } from '@/components/Delta'
import type { AssetDetail, AssetLedgerBook, AssetLedgerTrade } from '@/lib/ask-api'
import { formatMoney } from '@/lib/format-number'
import { TRADE_SIDE_LABEL } from '@/lib/trade-api'
import { ListRow } from './ListRow'
import { ListSection } from './ListSection'

type Held = AssetDetail['held_in'][number]

/** 我在哪里持有它, as rows. Each row goes to the book it names. */
export function HeldInList({ held }: { held: Held[] }) {
  return (
    <ListSection>
      {held.map((row) => (
        <ListRow
          key={row.portfolio_id}
          to={`/portfolios/${row.portfolio_id}`}
          title={row.portfolio_name}
          subtitle={`占该组合 ${row.weight_pct.toFixed(1)}%`}
          value={formatMoney(row.amount)}
        />
      ))}
    </ListSection>
  )
}

/**
 * 我在它上面赚到了多少, per book.
 *
 * A book whose cost could not be amortized keeps a dash and gets the reason on
 * its own line — the desktop put that reason in a `title` attribute, which a
 * phone has no way to show, and separately as a paragraph below the table. Here
 * it belongs to the row it explains.
 */
export function LedgerBookList({ books }: { books: AssetLedgerBook[] }) {
  return (
    <ListSection>
      {books.map((book) => (
        <div key={book.portfolio_id}>
          <ListRow
            to={`/portfolios/${book.portfolio_id}`}
            title={book.portfolio_name}
            subtitle={`${book.trade_count} 笔 · 买 ${formatMoney(book.buy_amount)} / 卖 ${formatMoney(book.sell_amount)}`}
            value={
              book.realized_pnl == null
                ? <span className="text-muted-foreground">—</span>
                : <Delta value={book.realized_pnl} />
            }
          />
          {book.unknown ? (
            <p className="px-4 pb-2 text-xs text-muted-foreground">{book.unknown}</p>
          ) : null}
        </div>
      ))}
    </ListSection>
  )
}

/** 最近的流水 for this code, across books. */
export function AssetTradeList({ trades }: { trades: AssetLedgerTrade[] }) {
  return (
    <ListSection>
      {trades.map((row, index) => (
        <ListRow
          key={`${row.trade_date}-${row.portfolio_id}-${index}`}
          // Straight to the ledger this row came out of — the desktop table
          // named the book and offered no way to reach it.
          to={`/portfolios/${row.portfolio_id}?tab=trades`}
          title={`${TRADE_SIDE_LABEL[row.side]} · ${row.trade_date}`}
          subtitle={row.portfolio_name}
          value={formatMoney(row.amount)}
          meta={
            // An em dash, not 0: a share count of 0 would drive the cost
            // amortization the figures above come from.
            row.shares == null
              ? <span className="text-muted-foreground">份额未记</span>
              : <span className="text-muted-foreground">{row.shares} 份</span>
          }
        />
      ))}
    </ListSection>
  )
}

/** 它自己重仓了什么 — the fund's disclosed top holdings, as rows. */
export function DisclosureList({ holdings }: { holdings: { stock_code: string; stock_name: string; weight_pct: number }[] }) {
  return (
    <ListSection>
      {holdings.map((line) => (
        <ListRow
          key={line.stock_code}
          // The underlying is a listed share, so it has a page of its own.
          to={`/assets/${line.stock_code}`}
          title={line.stock_name}
          subtitle={line.stock_code}
          value={`${line.weight_pct.toFixed(2)}%`}
        />
      ))}
    </ListSection>
  )
}
