import { Link } from 'react-router-dom'
import type { FundOverlap, LookThroughStock, UncoveredFund } from '@/lib/look-through-api'
import { formatMoney } from '@/lib/format-number'
import { ListRow } from './ListRow'
import { ListSection } from './ListSection'

const pct = (value: number, digits = 1) => `${value.toFixed(digits)}%`

/**
 * 穿透后的个股暴露, as rows.
 *
 * The colour dot is the point: on a desktop the donut sits beside the table and
 * the eye pairs slice with row by position. Stacked on a phone they are a screen
 * apart, and a fifteen-slice donut with nothing tying it to a name is decoration.
 * The dot uses the same palette index the slice does.
 *
 * 经由 stays, because a 9% position reached through one fund and through four are
 * different risks wearing the same number.
 */
export function StockExposureList({ stocks, colorOf }: {
  stocks: LookThroughStock[]
  colorOf: (index: number) => string
}) {
  return (
    <ListSection>
      {stocks.map((stock, index) => (
        <ListRow
          key={stock.stock_code}
          to={`/assets/${stock.stock_code}`}
          title={stock.stock_name || stock.stock_code}
          subtitle={
            <>
              <span
                aria-hidden
                className="mr-1.5 inline-block size-2 shrink-0 rounded-full align-middle"
                style={{ background: colorOf(index) }}
              />
              {stock.stock_code} · 经由 {stock.via_funds.join('、')}
            </>
          }
          value={pct(stock.weight_pct, 2)}
          meta={<span className="text-muted-foreground">{formatMoney(stock.amount)}</span>}
        />
      ))}
    </ListSection>
  )
}

/**
 * 基金之间的重叠, as rows.
 *
 * Not a whole-row link: the row names two funds and both have pages, so making
 * the row itself a link would have to pick one and silently drop the other. The
 * two codes are the links instead.
 */
export function OverlapList({ overlaps }: { overlaps: FundOverlap[] }) {
  return (
    <ListSection>
      {overlaps.map((overlap) => (
        <div key={`${overlap.fund_a}-${overlap.fund_b}`} className="px-4 py-3">
          <div className="flex items-baseline gap-3">
            <span className="min-w-0 flex-1 truncate text-sm font-medium tabular-nums">
              <Link className="underline underline-offset-2" to={`/assets/${overlap.fund_a}`}>{overlap.fund_a}</Link>
              <span className="mx-1 text-muted-foreground">×</span>
              <Link className="underline underline-offset-2" to={`/assets/${overlap.fund_b}`}>{overlap.fund_b}</Link>
            </span>
            <span className="shrink-0 text-sm tabular-nums">{pct(overlap.overlap_pct)}</span>
          </div>
          <p className="mt-0.5 text-xs text-muted-foreground">
            共同重仓 {overlap.shared_stocks.join('、')}
          </p>
        </div>
      ))}
    </ListSection>
  )
}

/**
 * 未能穿透的持仓, as rows.
 *
 * The reason gets its own line rather than a truncated subtitle: these holdings
 * are the ones every figure above leaves out, and 「为什么看不到」 is the whole
 * content of the section.
 */
export function UncoveredList({ funds }: { funds: UncoveredFund[] }) {
  return (
    <ListSection>
      {funds.map((fund) => (
        <div key={fund.code} className="px-4 py-3">
          <div className="flex items-baseline gap-3">
            <span className="min-w-0 flex-1 truncate text-sm font-medium">
              {fund.name?.trim() || fund.code}
            </span>
            <span className="shrink-0 text-sm tabular-nums">{formatMoney(fund.amount)}</span>
          </div>
          <p className="mt-0.5 text-xs tabular-nums text-muted-foreground">{fund.code}</p>
          <p className="mt-0.5 text-xs text-muted-foreground">{fund.reason}</p>
        </div>
      ))}
    </ListSection>
  )
}
