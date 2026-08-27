import { Delta } from '@/components/Delta'
import type { AccountPosition } from '@/lib/account-holdings'
import { formatAmount } from '@/lib/format-number'
import { ListRow } from './ListRow'
import { ListSection } from './ListSection'

/**
 * 全部持仓 on a phone: one row per code, summed across every live book.
 *
 * The desktop table's fifth column links each code's books by name, and a row
 * cannot: it is itself a link, and a link inside a link is not a thing the DOM
 * has. So the books become text under the code — which is what the column was
 * for anyway, since the answer 「这 1 万块散在三本账里」 is the point and the
 * names are how you recognise them. Tapping through to a book is one more tap,
 * from the code's own page.
 *
 * The list stays folded at the same eight rows the card has always folded at;
 * the caller owns the 展开 control because it owns the count.
 */
export function AccountHoldingList({ positions }: { positions: AccountPosition[] }) {
  return (
    <ListSection>
      {positions.map((position) => (
        <ListRow
          key={position.code}
          to={`/assets/${position.code}`}
          title={position.name || position.code}
          subtitle={
            <>
              {position.code} · {position.weightPct.toFixed(1)}%
              {/* Only when it is more than one: 「在 核心组合」 for a single book
                  is a word of chrome per row telling you nothing you did not
                  already know from being in one book. */}
              {position.books.length > 1 ? ` · ${position.books.map((b) => b.name).join('、')}` : ''}
            </>
          }
          value={formatAmount(position.amount)}
          meta={
            // A dash is "no usable quote", not a flat day.
            position.dayPnL == null
              ? <span className="text-muted-foreground">—</span>
              : <Delta value={position.dayPnL} digits={0} />
          }
        />
      ))}
    </ListSection>
  )
}
